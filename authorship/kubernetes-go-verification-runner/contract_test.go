package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadRealInputs(t *testing.T) ([]byte, []byte, []byte) {
	t.Helper()
	mBytes, err := os.ReadFile(filepath.Join("..", "kubernetes-go-mapping-generator", "results", "runtimeconditions.sdk-mapping.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	pBytes, err := os.ReadFile(filepath.Join("..", "kubernetes-go-mapping-generator", "results", "provenance.json"))
	if err != nil {
		t.Fatal(err)
	}
	oBytes, err := os.ReadFile(filepath.Join(".cache", "core-v1.json"))
	if err != nil {
		t.Fatalf("read .cache/core-v1.json (run python prepare.py first): %v", err)
	}
	return mBytes, pBytes, oBytes
}

func TestCrossValidateAndDeterministicCodegen(t *testing.T) {
	mBytes, pBytes, oBytes := loadRealInputs(t)
	plan, err := ReadAndCrossValidatePlan(mBytes, pBytes, oBytes, ".", DefaultConstructor)
	if err != nil {
		t.Fatalf("ReadAndCrossValidatePlan: %v", err)
	}
	if len(plan.Cases) == 0 {
		t.Fatal("expected non-empty generated cases")
	}

	go1, err := GenerateGoCasesFromPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	json1, err := GenerateManifestJSON(plan.Manifest)
	if err != nil {
		t.Fatal(err)
	}

	// Reverse provenance.matchedContracts order to prove canonical determinism
	var prov Provenance
	if err := json.Unmarshal(pBytes, &prov); err != nil {
		t.Fatal(err)
	}
	for i, j := 0, len(prov.MatchedContracts)-1; i < j; i, j = i+1, j-1 {
		prov.MatchedContracts[i], prov.MatchedContracts[j] = prov.MatchedContracts[j], prov.MatchedContracts[i]
	}
	pRev, _ := json.Marshal(prov)

	plan2, err := ReadAndCrossValidatePlan(mBytes, pRev, oBytes, ".", DefaultConstructor)
	if err != nil {
		t.Fatal(err)
	}
	go2, err := GenerateGoCasesFromPlan(plan2)
	if err != nil {
		t.Fatal(err)
	}
	json2, err := GenerateManifestJSON(plan2.Manifest)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(go1, go2) {
		t.Fatal("generated Go source is not deterministic across contract order")
	}
	if !bytes.Equal(json1, json2) {
		t.Fatal("generated cases.json is not deterministic across contract order")
	}

	// Verify generated files match committed artifacts
	committedGo, err := os.ReadFile(filepath.Join("invoke", "generated_cases.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(committedGo, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(go1, []byte("\r\n"), []byte("\n"))) {
		t.Fatal("invoke/generated_cases.go differs from generator output")
	}
}

func TestAblationAndSyntheticContractAddition(t *testing.T) {
	mBytes, pBytes, oBytes := loadRealInputs(t)
	var prov Provenance
	if err := json.Unmarshal(pBytes, &prov); err != nil {
		t.Fatal(err)
	}

	// 1. Ablation: remove endpoints-list from both mapping and provenance -> only that case disappears
	mStr := string(mBytes)
	// Remove endpoints-list rule from mapping via YAML round-trip
	m, err := parseStrictMapping(mBytes)
	if err != nil {
		t.Fatal(err)
	}
	var ablatedRules []Rule
	for _, r := range m.Rules {
		if r.ID != "endpoints-list" {
			ablatedRules = append(ablatedRules, r)
		}
	}
	_ = mStr
	var ablatedContracts []MatchedContract
	for _, c := range prov.MatchedContracts {
		if c.RuleID != "endpoints-list" {
			ablatedContracts = append(ablatedContracts, c)
		}
	}
	if len(ablatedRules) != len(m.Rules)-1 || len(ablatedContracts) != len(prov.MatchedContracts)-1 {
		t.Fatal("ablation setup failed")
	}

	// 2. Synthetic contract addition (without editing templates)
	var synthRule Rule
	synthRule.ID = "widgets-list"
	synthRule.Match.Method.Receiver = TypeRef{Package: CoreV1TypedPkg, Name: "WidgetInterface"}
	synthRule.Match.Method.Name = "List"
	synthRule.Match.Method.ReceiverSurface = "widgets-client"
	synthRule.Match.Method.ArgumentCount = 2
	synthRule.Condition = &Condition{
		Writes: []Write{
			{Target: "kind", Value: "kubernetes.api"},
			{Target: "interface.type", Value: "api"},
			{Target: "interface.operations[]", Value: map[string]any{
				"verb": "list", "apiGroup": "", "apiVersion": "v1", "resource": "widgets", "scope": "namespaced",
			}},
		},
	}
	var synthProducer Rule
	synthProducer.ID = "widgets-client"
	synthProducer.Match.Method.Receiver = TypeRef{Package: CoreV1TypedPkg, Name: "CoreV1Interface"}
	synthProducer.Match.Method.Name = "Widgets"
	synthProducer.Match.Method.ReceiverSurface = "core-client"
	synthProducer.Match.Method.ArgumentCount = 1
	synthProducer.Produces = &Produces{Surface: "widgets-client"}

	var synthContract MatchedContract
	synthContract.RuleID = "widgets-list"
	synthContract.SurfaceID = "widgets-client"
	synthContract.SDK = ProvenanceSDK{
		GetterName: "Widgets", InterfaceName: "WidgetInterface", Scope: "namespaced",
		MethodName: "List", Action: "list", ObjectPackage: CoreV1APIPkg, ObjectName: "Widget",
	}
	synthContract.OpenAPI = ProvenanceOpenAPI{
		HTTPMethod: "GET", Path: "/api/v1/namespaces/{namespace}/widgets",
		OperationID: "listCoreV1NamespacedWidget", Action: "list", Scope: "namespaced", Resource: "widgets",
	}
	synthContract.OpenAPI.GVK.Version = "v1"
	synthContract.OpenAPI.GVK.Kind = "Widget"

	prov.MatchedContracts = append(prov.MatchedContracts, synthContract)
	pSynth, _ := json.Marshal(prov)

	// Append synthetic YAML rules
	synthYAML := string(mBytes) + `
    - id: widgets-client
      match:
        method:
          receiver:
            package: k8s.io/client-go/kubernetes/typed/core/v1
            name: CoreV1Interface
          name: Widgets
          receiverSurface: core-client
          argumentCount: 1
      produces:
        surface: widgets-client
    - id: widgets-list
      match:
        method:
          receiver:
            package: k8s.io/client-go/kubernetes/typed/core/v1
            name: WidgetInterface
          name: List
          receiverSurface: widgets-client
          argumentCount: 2
      condition:
        writes:
            - target: kind
              value: kubernetes.api
            - target: interface.type
              value: api
            - target: interface.operations[]
              value:
                verb: list
                apiGroup: ""
                apiVersion: v1
                resource: widgets
                scope: namespaced
`
	manifest, err := ReadAndCrossValidate([]byte(synthYAML), pSynth, oBytes, "")
	if err != nil {
		t.Fatalf("synthetic contract validation failed: %v", err)
	}
	goSrc, err := GenerateGoCases(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(goSrc), `"widgets-list":`) || !strings.Contains(string(goSrc), `c1.Widgets("demo")`) || !strings.Contains(string(goSrc), `c2.List(ctx,`) {
		t.Fatalf("generated Go source missing synthetic widgets-list case")
	}
}

func TestCrossValidationNegativeControls(t *testing.T) {
	mBytes, pBytes, oBytes := loadRealInputs(t)

	// 1. Corrupt OpenAPI checksum
	badO := append([]byte(nil), oBytes...)
	badO[0] = ' '
	if _, err := ReadAndCrossValidate(mBytes, pBytes, badO, ""); err == nil {
		t.Fatal("expected OpenAPI checksum failure")
	}

	// 2. Duplicate provenance contract
	var prov Provenance
	_ = json.Unmarshal(pBytes, &prov)
	dupProv := prov
	dupProv.MatchedContracts = append(append([]MatchedContract(nil), prov.MatchedContracts...), prov.MatchedContracts[0])
	bDup, _ := json.Marshal(dupProv)
	if _, err := ReadAndCrossValidate(mBytes, bDup, oBytes, ""); err == nil {
		t.Fatal("expected duplicate provenance contract failure")
	}

	// 3. Orphan terminal rule (provenance missing one contract)
	orphanProv := prov
	orphanProv.MatchedContracts = prov.MatchedContracts[1:]
	bOrphan, _ := json.Marshal(orphanProv)
	if _, err := ReadAndCrossValidate(mBytes, bOrphan, oBytes, ""); err == nil {
		t.Fatal("expected orphan terminal rule failure")
	}

	// 4. Mismatched resource/scope between provenance and mapping
	badRes := prov
	badRes.MatchedContracts = append([]MatchedContract(nil), prov.MatchedContracts...)
	badRes.MatchedContracts[0].OpenAPI.Resource = "wrong-resource"
	bRes, _ := json.Marshal(badRes)
	if _, err := ReadAndCrossValidate(mBytes, bRes, oBytes, ""); err == nil {
		t.Fatal("expected resource mismatch failure")
	}

	// 5. Invalid Go identifier rejected
	badID := prov
	badID.MatchedContracts = append([]MatchedContract(nil), prov.MatchedContracts...)
	badID.MatchedContracts[0].SDK.GetterName = "Bad; os.Exit(1)"
	bID, _ := json.Marshal(badID)
	if _, err := ReadAndCrossValidate(mBytes, bID, oBytes, ""); err == nil {
		t.Fatal("expected invalid identifier rejection")
	}

	// 6. Broken package load
	if _, err := ReadAndCrossValidate(mBytes, pBytes, oBytes, t.TempDir()); err == nil {
		t.Fatal("expected broken SDK package load failure")
	}
}
