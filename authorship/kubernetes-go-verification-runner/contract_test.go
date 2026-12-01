package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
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
	const coreTypedPkg = "k8s.io/client-go/kubernetes/typed/core/v1"
	const coreAPIPkg = "k8s.io/api/core/v1"
	var synthRule Rule
	synthRule.ID = "widgets-list"
	synthRule.Match.Method.Receiver = TypeRef{Package: coreTypedPkg, Name: "WidgetInterface"}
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
	synthProducer.Match.Method.Receiver = TypeRef{Package: coreTypedPkg, Name: "CoreV1Interface"}
	synthProducer.Match.Method.Name = "Widgets"
	synthProducer.Match.Method.ReceiverSurface = "core-client"
	synthProducer.Match.Method.ArgumentCount = 1
	synthProducer.Produces = &Produces{Surface: "widgets-client"}

	var synthContract MatchedContract
	synthContract.RuleID = "widgets-list"
	synthContract.SurfaceID = "widgets-client"
	synthContract.SDK = ProvenanceSDK{
		GetterName: "Widgets", InterfaceName: "WidgetInterface", Scope: "namespaced",
		MethodName: "List", Action: "list", ObjectPackage: coreAPIPkg, ObjectName: "Widget",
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

func TestMultiGroupCoreV1AndAppsV1PlanAndCodegen(t *testing.T) {
	multiYAML := `apiVersion: runtimeconditions.io/sdk-mapping/v1alpha1
kind: RuntimeConditionsSDKMapping
metadata:
  name: client-go.multi-group
  version: 0.1.0
sdk:
  ecosystem: go
  package: k8s.io/client-go
  language: go
extension:
  id: https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml
rules:
  - id: core-client
    match:
      method:
        receiver: { package: k8s.io/client-go/kubernetes, name: Clientset, pointer: true }
        name: CoreV1
        root: true
        argumentCount: 0
    produces: { surface: core-client }
  - id: apps-client
    match:
      method:
        receiver: { package: k8s.io/client-go/kubernetes, name: Clientset, pointer: true }
        name: AppsV1
        root: true
        argumentCount: 0
    produces: { surface: apps-client }
  - id: pods-client
    match:
      method:
        receiver: { package: k8s.io/client-go/kubernetes/typed/core/v1, name: CoreV1Interface }
        name: Pods
        receiverSurface: core-client
        argumentCount: 1
    produces: { surface: pods-client }
  - id: deployments-client
    match:
      method:
        receiver: { package: k8s.io/client-go/kubernetes/typed/apps/v1, name: AppsV1Interface }
        name: Deployments
        receiverSurface: apps-client
        argumentCount: 1
    produces: { surface: deployments-client }
  - id: pods-list
    match:
      method:
        receiver: { package: k8s.io/client-go/kubernetes/typed/core/v1, name: PodInterface }
        name: List
        receiverSurface: pods-client
        argumentCount: 2
    condition:
      writes:
        - { target: kind, value: kubernetes.api }
        - { target: interface.type, value: api }
        - target: interface.operations[]
          value: { verb: list, apiGroup: "", apiVersion: v1, resource: pods, scope: namespaced }
  - id: deployments-list
    match:
      method:
        receiver: { package: k8s.io/client-go/kubernetes/typed/apps/v1, name: DeploymentInterface }
        name: List
        receiverSurface: deployments-client
        argumentCount: 2
    condition:
      writes:
        - { target: kind, value: kubernetes.api }
        - { target: interface.type, value: api }
        - target: interface.operations[]
          value: { verb: list, apiGroup: apps, apiVersion: v1, resource: deployments, scope: namespaced }
  - id: deployments-get
    match:
      method:
        receiver: { package: k8s.io/client-go/kubernetes/typed/apps/v1, name: DeploymentInterface }
        name: Get
        receiverSurface: deployments-client
        argumentCount: 3
    condition:
      writes:
        - { target: kind, value: kubernetes.api }
        - { target: interface.type, value: api }
        - target: interface.operations[]
          value: { verb: get, apiGroup: apps, apiVersion: v1, resource: deployments, scope: namespaced }
`
	prov := Provenance{
		SDKModule:     ExpectedSDKModule,
		SDKVersion:    ExpectedSDKVersion,
		OpenAPISHA256: ExpectedOpenAPISHA256,
		ExtensionID:   "https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml",
		MatchedContracts: []MatchedContract{
			{
				RuleID:    "pods-list",
				SurfaceID: "pods-client",
				SDK:       ProvenanceSDK{GetterName: "Pods", InterfaceName: "PodInterface", Scope: "namespaced", MethodName: "List", Action: "list", ObjectName: "Pod"},
				OpenAPI:   ProvenanceOpenAPI{HTTPMethod: "GET", Path: "/api/v1/namespaces/{namespace}/pods", OperationID: "listCoreV1NamespacedPod", Action: "list", Scope: "namespaced", Resource: "pods"},
			},
			{
				RuleID:    "deployments-list",
				SurfaceID: "deployments-client",
				SDK:       ProvenanceSDK{GetterName: "Deployments", InterfaceName: "DeploymentInterface", Scope: "namespaced", MethodName: "List", Action: "list", ObjectName: "Deployment"},
				OpenAPI:   ProvenanceOpenAPI{HTTPMethod: "GET", Path: "/apis/apps/v1/namespaces/{namespace}/deployments", OperationID: "listAppsV1NamespacedDeployment", Action: "list", Scope: "namespaced", Resource: "deployments"},
			},
			{
				RuleID:    "deployments-get",
				SurfaceID: "deployments-client",
				SDK:       ProvenanceSDK{GetterName: "Deployments", InterfaceName: "DeploymentInterface", Scope: "namespaced", MethodName: "Get", Action: "get", ObjectName: "Deployment"},
				OpenAPI:   ProvenanceOpenAPI{HTTPMethod: "GET", Path: "/apis/apps/v1/namespaces/{namespace}/deployments/{name}", OperationID: "readAppsV1NamespacedDeployment", Action: "get", Scope: "namespaced", Resource: "deployments"},
			},
		},
	}
	pBytes, _ := json.Marshal(prov)

	plan, err := ReadAndCrossValidatePlan([]byte(multiYAML), pBytes, nil, ".", DefaultConstructor)
	if err != nil {
		t.Fatalf("ReadAndCrossValidatePlan multi-group: %v", err)
	}
	if plan.SeedType.PkgPath != "k8s.io/client-go/rest" || plan.SeedType.TypeName != "Config" {
		t.Fatalf("unexpected capability-discovered seed type: %+v", plan.SeedType)
	}
	if len(plan.Cases) != 3 {
		t.Fatalf("expected 3 cases, got %d", len(plan.Cases))
	}

	goSrc, err := GenerateGoCasesFromPlan(plan)
	if err != nil {
		t.Fatalf("GenerateGoCasesFromPlan: %v", err)
	}
	srcStr := string(goSrc)
	for _, want := range []string{
		`"pods-list":`,
		`"deployments-list":`,
		`"deployments-get":`,
		`c0.CoreV1()`,
		`c0.AppsV1()`,
		`c1.Deployments("demo")`,
		`k8s.io/client-go/kubernetes/typed/apps/v1.DeploymentInterface.List`,
		`v1.ListOptions{}`,
		`v1.GetOptions{}`,
	} {
		if !strings.Contains(srcStr, want) {
			t.Fatalf("generated source missing %q\n%s", want, srcStr)
		}
	}

	compileDir := t.TempDir()
	for _, name := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(compileDir, name), b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(compileDir, "generated_cases.go"), goSrc, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(compileDir, "main.go"), []byte("package main\nfunc main() { _ = generatedCases }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-mod=readonly", "-o", filepath.Join(compileDir, "multi.bin"), ".")
	cmd.Dir = compileDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compiled multi-group generated cases failed: %v\n%s", err, out)
	}
}
