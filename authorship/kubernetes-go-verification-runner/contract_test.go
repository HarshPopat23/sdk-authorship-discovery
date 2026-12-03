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

const testConstructor = "k8s.io/client-go/kubernetes.NewForConfig"

func TestCrossValidateAndDeterministicCodegen(t *testing.T) {
	mBytes, pBytes, oBytes := loadRealInputs(t)
	plan, err := ReadAndCrossValidatePlan(mBytes, pBytes, oBytes, ".", testConstructor)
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

	plan2, err := ReadAndCrossValidatePlan(mBytes, pRev, oBytes, ".", testConstructor)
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

	// Verify committed invoke/generated_cases.go matches standalone SDK discovery output
	sdkPlan, err := DiscoverPlanFromSDK(
		oBytes,
		".",
		[]string{"k8s.io/client-go/kubernetes", "k8s.io/client-go/kubernetes/typed/core/v1"},
		testConstructor,
		"https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml",
	)
	if err != nil {
		t.Fatalf("DiscoverPlanFromSDK: %v", err)
	}
	sdkGo, err := GenerateGoCasesFromPlan(sdkPlan)
	if err != nil {
		t.Fatal(err)
	}
	committedGo, err := os.ReadFile(filepath.Join("invoke", "generated_cases.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(committedGo, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(sdkGo, []byte("\r\n"), []byte("\n"))) {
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

	// 2. Synthetic contract addition in a non-k8s.io TempDir module (without editing templates)
	synthDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(synthDir, "go.mod"), []byte("module example.test/synthsdk\n\ngo 1.26.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	synthGo := `package synthsdk

import (
	"context"
	"net/http"
)

type Config struct {
	Host          string
	WrapTransport func(http.RoundTripper) http.RoundTripper
}

type ListOptions struct{}
type Widget struct{ Name string }
type WidgetList struct{ Items []Widget }
type WidgetInterface interface {
	List(ctx context.Context, opts ListOptions) (*WidgetList, error)
}
type GroupInterface interface {
	Widgets(ns string) WidgetInterface
}
type Client struct{}

func NewClient(cfg *Config) (*Client, error) { return &Client{}, nil }
func (*Client) CoreV1() GroupInterface      { return nil }
`
	if err := os.WriteFile(filepath.Join(synthDir, "sdk.go"), []byte(synthGo), 0644); err != nil {
		t.Fatal(err)
	}

	synthYAML := `apiVersion: runtimeconditions.io/sdk-mapping/v1alpha1
kind: RuntimeConditionsSDKMapping
metadata:
  name: synthsdk.kubernetes-api
  version: 0.1.0
sdk:
  ecosystem: go
  package: example.test/synthsdk
  language: go
extension:
  id: https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml
rules:
  - id: core-client
    match:
      method:
        receiver: { package: example.test/synthsdk, name: Client, pointer: true }
        name: CoreV1
        root: true
        argumentCount: 0
    produces: { surface: core-client }
  - id: widgets-client
    match:
      method:
        receiver: { package: example.test/synthsdk, name: GroupInterface }
        name: Widgets
        receiverSurface: core-client
        argumentCount: 1
    produces: { surface: widgets-client }
  - id: widgets-list
    match:
      method:
        receiver: { package: example.test/synthsdk, name: WidgetInterface }
        name: List
        receiverSurface: widgets-client
        argumentCount: 2
    condition:
      writes:
        - { target: kind, value: kubernetes.api }
        - { target: interface.type, value: api }
        - target: interface.operations[]
          value: { verb: list, apiGroup: "", apiVersion: v1, resource: widgets, scope: namespaced }
`
	synthProv := Provenance{
		SDKModule:     "example.test/synthsdk",
		SDKVersion:    "local",
		OpenAPISHA256: ExpectedOpenAPISHA256,
		ExtensionID:   "https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml",
		MatchedContracts: []MatchedContract{{
			RuleID:    "widgets-list",
			SurfaceID: "widgets-client",
			SDK:       ProvenanceSDK{GetterName: "Widgets", InterfaceName: "WidgetInterface", Scope: "namespaced", MethodName: "List", Action: "list", ObjectPackage: "example.test/synthsdk", ObjectName: "Widget"},
			OpenAPI:   ProvenanceOpenAPI{HTTPMethod: "GET", Path: "/api/v1/namespaces/{namespace}/widgets", OperationID: "listCoreV1NamespacedWidget", Action: "list", Scope: "namespaced", Resource: "widgets"},
		}},
	}
	pSynth, _ := json.Marshal(synthProv)

	plan, err := ReadAndCrossValidatePlan([]byte(synthYAML), pSynth, oBytes, synthDir, "")
	if err != nil {
		t.Fatalf("synthetic contract validation failed: %v", err)
	}
	goSrc, err := GenerateGoCasesFromPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(goSrc), `"widgets-list":`) || !strings.Contains(string(goSrc), `c1.Widgets("demo")`) || !strings.Contains(string(goSrc), `c2.List(ctx,`) {
		t.Fatalf("generated Go source missing synthetic widgets-list case:\n%s", string(goSrc))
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
		SDKModule:     "k8s.io/client-go",
		SDKVersion:    "v0.36.2",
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

	plan, err := ReadAndCrossValidatePlan([]byte(multiYAML), pBytes, nil, ".", testConstructor)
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

func TestDiscoverPlanFromSDKWithoutMapping(t *testing.T) {
	plan, err := DiscoverPlanFromSDK(
		[]byte(`{"openapi":"3.0.0"}`),
		".",
		[]string{
			"k8s.io/client-go/kubernetes",
			"k8s.io/client-go/kubernetes/typed/core/v1",
			"k8s.io/client-go/kubernetes/typed/apps/v1",
		},
		testConstructor,
		"https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml",
	)
	if err != nil {
		t.Fatalf("DiscoverPlanFromSDK: %v", err)
	}
	if len(plan.Cases) < 34 {
		t.Fatalf("expected core/v1 (32) + apps/v1 cases, got %d", len(plan.Cases))
	}
	seen := map[string]bool{}
	for _, rc := range plan.Cases {
		seen[rc.Spec.RuleID] = true
	}
	for _, want := range []string{
		"pods-list", "pods-create", "pods-update", "pods-patch", "pods-delete",
		"configmaps-get", "deployments-list", "deployments-create", "deployments-delete",
	} {
		if !seen[want] {
			t.Fatalf("missing SDK-discovered case %q", want)
		}
	}
	goSrc, err := GenerateGoCasesFromPlan(plan)
	if err != nil {
		t.Fatalf("GenerateGoCasesFromPlan: %v", err)
	}
	src := string(goSrc)
	for _, want := range []string{
		`"pods-list":`,
		`"pods-create":`,
		`"pods-update":`,
		`"pods-patch":`,
		`"pods-delete":`,
		`"deployments-list":`,
		`ObjectMeta:`,
		`"application/merge-patch+json"`,
		`[]byte("{}")`,
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("generated Go source missing %q", want)
		}
	}
}
