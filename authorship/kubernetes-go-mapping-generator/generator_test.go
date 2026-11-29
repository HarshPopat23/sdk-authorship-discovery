package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testCoreV1OpenAPI(t *testing.T) ([]byte, *OpenAPIIndex) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(".cache", "core-v1.json"))
	if err != nil {
		t.Fatalf("read .cache/core-v1.json (run python prepare.py first): %v", err)
	}
	idx, err := ParseAndIndexOpenAPI(raw, ExpectedOpenAPISHA256)
	if err != nil {
		t.Fatalf("ParseAndIndexOpenAPI: %v", err)
	}
	return raw, idx
}

func TestRealSDKAndOpenAPIGeneration(t *testing.T) {
	_, idx := testCoreV1OpenAPI(t)
	surface, err := LoadSDK(".")
	if err != nil {
		t.Fatalf("LoadSDK: %v", err)
	}
	joined := JoinSurfaceAndOpenAPI(surface, idx)
	m, prov, cov, err := BuildArtifacts(surface, idx, joined)
	if err != nil {
		t.Fatalf("BuildArtifacts: %v", err)
	}

	if len(cov.InvalidOpenAPIRoutes) != 0 {
		t.Fatalf("unexpected invalid OpenAPI routes: %+v", cov.InvalidOpenAPIRoutes)
	}
	if cov.GeneratedGetterRules == 0 || cov.GeneratedMethodRules == 0 {
		t.Fatalf("expected non-zero generated rules, got %+v", cov)
	}

	byID := map[string]Rule{}
	for _, r := range m.Rules {
		byID[r.ID] = r
	}

	// Irregular resource name: Endpoints -> endpoints (not endpointss)
	epGetter, ok := byID["endpoints-client"]
	if !ok || epGetter.Match.Method.Name != "Endpoints" || epGetter.Match.Method.ArgumentCount != 1 {
		t.Fatalf("unexpected endpoints getter rule: %+v", epGetter)
	}
	epList, ok := byID["endpoints-list"]
	if !ok || epList.Condition.Writes[2].Value.(map[string]any)["resource"] != "endpoints" {
		t.Fatalf("unexpected endpoints-list rule: %+v", epList)
	}

	// Cluster-scoped Namespace: zero getter args, scope=cluster
	nsGetter, ok := byID["namespaces-client"]
	if !ok || nsGetter.Match.Method.Name != "Namespaces" || nsGetter.Match.Method.ArgumentCount != 0 || len(nsGetter.Match.Method.Arguments) != 0 {
		t.Fatalf("unexpected namespaces getter rule: %+v", nsGetter)
	}
	nsGet, ok := byID["namespaces-get"]
	if !ok || nsGet.Condition.Writes[2].Value.(map[string]any)["scope"] != "cluster" {
		t.Fatalf("unexpected namespaces-get rule: %+v", nsGet)
	}

	// Pod List and ConfigMap Get
	if _, ok := byID["pods-list"]; !ok {
		t.Fatal("missing pods-list")
	}
	if _, ok := byID["configmaps-get"]; !ok {
		t.Fatal("missing configmaps-get")
	}

	// Determinism across two temp dirs and reversed OpenAPI order
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	if err := WriteArtifactsAtomic(dir1, m, prov, cov); err != nil {
		t.Fatalf("WriteArtifactsAtomic dir1: %v", err)
	}

	// Reverse index.Supported to expose any map-iteration or input-order dependence.
	revIdx := *idx
	revIdx.Supported = append([]OpenAPIOperation(nil), idx.Supported...)
	for i, j := 0, len(revIdx.Supported)-1; i < j; i, j = i+1, j-1 {
		revIdx.Supported[i], revIdx.Supported[j] = revIdx.Supported[j], revIdx.Supported[i]
	}
	revJoined := JoinSurfaceAndOpenAPI(surface, &revIdx)
	m2, prov2, cov2, err := BuildArtifacts(surface, &revIdx, revJoined)
	if err != nil {
		t.Fatalf("BuildArtifacts reversed: %v", err)
	}
	if err := WriteArtifactsAtomic(dir2, m2, prov2, cov2); err != nil {
		t.Fatalf("WriteArtifactsAtomic dir2: %v", err)
	}

	for _, name := range []string{"runtimeconditions.sdk-mapping.yaml", "provenance.json", "coverage.json"} {
		b1, err := os.ReadFile(filepath.Join(dir1, name))
		if err != nil {
			t.Fatal(err)
		}
		b2, err := os.ReadFile(filepath.Join(dir2, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("%s is not deterministic", name)
		}
	}
}

func TestOpenAPINegativeControls(t *testing.T) {
	raw, _ := testCoreV1OpenAPI(t)

	// 1. Checksum mismatch rejected
	corrupted := append([]byte(nil), raw...)
	corrupted[0] = ' '
	if _, err := ParseAndIndexOpenAPI(corrupted, ExpectedOpenAPISHA256); err == nil {
		t.Fatal("expected checksum mismatch error")
	}

	// 2. Subresource paths excluded, all-namespace /api/v1/pods is cluster-scoped list
	doc := map[string]any{
		"openapi": "3.0.0",
		"paths": map[string]any{
			"/api/v1/pods": map[string]any{
				"get": map[string]any{
					"operationId":                     "listCoreV1PodForAllNamespaces",
					"x-kubernetes-action":             "list",
					"x-kubernetes-group-version-kind": map[string]any{"group": "", "version": "v1", "kind": "Pod"},
				},
			},
			"/api/v1/namespaces/{namespace}/pods": map[string]any{
				"get": map[string]any{
					"operationId":                     "listCoreV1NamespacedPod",
					"x-kubernetes-action":             "list",
					"x-kubernetes-group-version-kind": map[string]any{"group": "", "version": "v1", "kind": "Pod"},
				},
			},
			"/api/v1/namespaces/{namespace}/pods/{name}/status": map[string]any{
				"get": map[string]any{
					"operationId":                     "readCoreV1NamespacedPodStatus",
					"x-kubernetes-action":             "get",
					"x-kubernetes-group-version-kind": map[string]any{"group": "", "version": "v1", "kind": "Pod"},
				},
			},
			"/api/v1/namespaces/{name}/status": map[string]any{
				"get": map[string]any{
					"operationId":                     "readCoreV1NamespaceStatus",
					"x-kubernetes-action":             "get",
					"x-kubernetes-group-version-kind": map[string]any{"group": "", "version": "v1", "kind": "Namespace"},
				},
			},
			"/api/v1/nodes": map[string]any{
				"get": map[string]any{
					"operationId":                     "listCoreV1Node",
					"x-kubernetes-action":             "list",
					"x-kubernetes-group-version-kind": map[string]any{"group": "apps", "version": "v1", "kind": "Node"},
				},
			},
			"/api/v1/secrets": map[string]any{
				"get": map[string]any{
					"x-kubernetes-action":             "list",
					"x-kubernetes-group-version-kind": map[string]any{"group": "", "version": "v1", "kind": "Secret"},
				},
			},
		},
	}
	b, _ := json.Marshal(doc)
	idx, err := ParseAndIndexOpenAPI(b, fmt.Sprintf("%x", sha256.Sum256(b)))
	if err != nil {
		t.Fatalf("ParseAndIndexOpenAPI synthetic: %v", err)
	}
	if len(idx.Supported) != 2 {
		t.Fatalf("expected only 2 supported paths (/api/v1/pods and /api/v1/namespaces/{namespace}/pods), got %+v", idx.Supported)
	}
	if len(idx.InvalidMetadata) != 2 {
		t.Fatalf("expected 2 invalid metadata routes (wrong group, missing operationId), got %+v", idx.InvalidMetadata)
	}
}

func TestJoinAmbiguityAndUnmatched(t *testing.T) {
	surface := &SDKSurface{
		Methods: []DiscoveredMethod{
			{GetterName: "Pods", InterfaceName: "PodInterface", Scope: "namespaced", MethodName: "List", Action: "list", ObjectPkg: CoreV1APIPkg, ObjectName: "Pod"},
			{GetterName: "Widgets", InterfaceName: "WidgetInterface", Scope: "namespaced", MethodName: "Get", Action: "get", ObjectPkg: CoreV1APIPkg, ObjectName: "Widget"},
			{GetterName: "Foreign", InterfaceName: "ForeignInterface", Scope: "namespaced", MethodName: "Get", Action: "get", ObjectPkg: "example.test/other", ObjectName: "Pod"},
		},
	}
	idx := &OpenAPIIndex{
		Supported: []OpenAPIOperation{
			{HTTPMethod: "GET", Path: "/api/v1/namespaces/{namespace}/pods", OperationID: "op1", Action: "list", GVK: GVK{Group: "", Version: "v1", Kind: "Pod"}, Scope: "namespaced", Resource: "pods"},
			{HTTPMethod: "GET", Path: "/api/v1/namespaces/{namespace}/pods-dup", OperationID: "op2", Action: "list", GVK: GVK{Group: "", Version: "v1", Kind: "Pod"}, Scope: "namespaced", Resource: "pods-dup"},
		},
	}
	joined := JoinSurfaceAndOpenAPI(surface, idx)
	if len(joined.Matched) != 0 {
		t.Fatalf("expected 0 matched operations, got %+v", joined.Matched)
	}
	if len(joined.ExcludedMethods) != 3 {
		t.Fatalf("expected 3 excluded methods (ambiguous, unmatched, wrong package), got %+v", joined.ExcludedMethods)
	}
	reasons := joined.ExcludedMethods[0].Reason + " | " + joined.ExcludedMethods[1].Reason + " | " + joined.ExcludedMethods[2].Reason
	if !strings.Contains(reasons, "ambiguous") || !strings.Contains(reasons, "no OpenAPI") || !strings.Contains(reasons, "outside core/v1") {
		t.Fatalf("unexpected exclusion reasons: %s", reasons)
	}
}

func TestSyntheticTypeSignatureRejections(t *testing.T) {
	ctxPkg := types.NewPackage("context", "context")
	ctxNamed := types.NewNamed(types.NewTypeName(0, ctxPkg, "Context", nil), types.NewInterfaceType(nil, nil), nil)

	metaPkg := types.NewPackage(MetaV1Pkg, "v1")
	listOpts := types.NewNamed(types.NewTypeName(0, metaPkg, "ListOptions", nil), types.NewStruct(nil, nil), nil)
	getOpts := types.NewNamed(types.NewTypeName(0, metaPkg, "GetOptions", nil), types.NewStruct(nil, nil), nil)

	apiPkg := types.NewPackage(CoreV1APIPkg, "v1")
	podObj := types.NewNamed(types.NewTypeName(0, apiPkg, "Pod", nil), types.NewStruct(nil, nil), nil)
	cmObj := types.NewNamed(types.NewTypeName(0, apiPkg, "ConfigMap", nil), types.NewStruct(nil, nil), nil)
	itemsField := types.NewField(0, apiPkg, "Items", types.NewSlice(podObj), false)
	podList := types.NewNamed(types.NewTypeName(0, apiPkg, "PodList", nil), types.NewStruct([]*types.Var{itemsField}, nil), nil)

	errType := types.Universe.Lookup("error").Type()

	// Positive List & Get signatures
	goodList := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewVar(0, nil, "", ctxNamed), types.NewVar(0, nil, "", listOpts)),
		types.NewTuple(types.NewVar(0, nil, "", types.NewPointer(podList)), types.NewVar(0, nil, "", errType)),
		false,
	)
	if m, reason := inspectListMethod("Pods", "PodInterface", "namespaced", goodList); reason != "" || m.ObjectName != "Pod" {
		t.Fatalf("expected valid List, got reason=%q m=%+v", reason, m)
	}

	// Negative: wrong context, wrong options, wrong error, variadic
	badCtx := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewVar(0, nil, "", types.Typ[types.String]), types.NewVar(0, nil, "", listOpts)),
		types.NewTuple(types.NewVar(0, nil, "", types.NewPointer(podList)), types.NewVar(0, nil, "", errType)),
		false,
	)
	if _, reason := inspectListMethod("Pods", "PodInterface", "namespaced", badCtx); reason == "" {
		t.Fatal("expected rejection for non-context.Context")
	}

	badOpts := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewVar(0, nil, "", ctxNamed), types.NewVar(0, nil, "", getOpts)),
		types.NewTuple(types.NewVar(0, nil, "", types.NewPointer(podList)), types.NewVar(0, nil, "", errType)),
		false,
	)
	if _, reason := inspectListMethod("Pods", "PodInterface", "namespaced", badOpts); reason == "" {
		t.Fatal("expected rejection for wrong ListOptions type")
	}

	badErr := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewVar(0, nil, "", ctxNamed), types.NewVar(0, nil, "", listOpts)),
		types.NewTuple(types.NewVar(0, nil, "", types.NewPointer(podList)), types.NewVar(0, nil, "", types.Typ[types.String])),
		false,
	)
	if _, reason := inspectListMethod("Pods", "PodInterface", "namespaced", badErr); reason == "" {
		t.Fatal("expected rejection for non-error return type")
	}

	// Negative: List Items element disagrees with Get result type
	typedPkg := types.NewPackage(CoreV1TypedPkg, "v1")
	mismatchIfaceObj := types.NewTypeName(0, typedPkg, "MismatchInterface", nil)
	listFn := types.NewFunc(0, typedPkg, "List", goodList)
	badGetSig := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewVar(0, nil, "", ctxNamed), types.NewVar(0, nil, "", types.Typ[types.String]), types.NewVar(0, nil, "", getOpts)),
		types.NewTuple(types.NewVar(0, nil, "", types.NewPointer(cmObj)), types.NewVar(0, nil, "", errType)),
		false,
	)
	getFn := types.NewFunc(0, typedPkg, "Get", badGetSig)
	mismatchIface := types.NewInterfaceType([]*types.Func{listFn, getFn}, nil)
	mismatchIface.Complete()
	mismatchNamed := types.NewNamed(mismatchIfaceObj, mismatchIface, nil)

	s := &SDKSurface{}
	inspectResourceInterface(s, CoreV1TypedPkg, "Mismatch", "namespaced", mismatchNamed)
	if len(s.Methods) != 0 || len(s.ExcludedMethods) != 2 {
		t.Fatalf("expected List/Get mismatch to exclude both, got methods=%+v excluded=%+v", s.Methods, s.ExcludedMethods)
	}
}

func TestStrictMappingValidationRejections(t *testing.T) {
	_, idx := testCoreV1OpenAPI(t)
	surface, err := LoadSDK(".")
	if err != nil {
		t.Fatal(err)
	}
	joined := JoinSurfaceAndOpenAPI(surface, idx)
	m, _, _, err := BuildArtifacts(surface, idx, joined)
	if err != nil {
		t.Fatal(err)
	}

	// Duplicate rule ID
	dupID := *m
	dupID.Rules = append([]Rule(nil), m.Rules...)
	dupID.Rules = append(dupID.Rules, dupID.Rules[1])
	if err := ValidateMappingStrict(&dupID); err == nil {
		t.Fatal("expected duplicate rule ID rejection")
	}

	// Missing receiver producer
	missingProd := *m
	missingProd.Rules = append([]Rule(nil), m.Rules[0], m.Rules[2])
	if err := ValidateMappingStrict(&missingProd); err == nil {
		t.Fatal("expected missing receiver producer rejection")
	}
}

func TestBrokenPackageLoadAndModuleReplaceRejected(t *testing.T) {
	// Broken package loading
	if _, err := LoadSDK(t.TempDir()); err == nil {
		t.Fatal("expected LoadSDK failure on empty temp dir")
	}

	// Module replacement rejected
	modDir := t.TempDir()
	goMod := `module example.test/replaced

go 1.26.0

require k8s.io/client-go v0.36.2

replace k8s.io/client-go => example.test/nonexistent v0.0.0
`
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSDK(modDir); err == nil {
		t.Fatal("expected LoadSDK rejection for replaced module")
	}
}

func TestFailedOutputGenerationLeavesNoStaleArtifacts(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	if err := run(".", filepath.Join(t.TempDir(), "missing.json"), outDir); err == nil {
		t.Fatal("expected run to fail on missing OpenAPI file")
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("expected no output directory after failed run, got err=%v", err)
	}

	// If outDir is actually a regular file, WriteArtifactsAtomic must fail cleanly.
	blockingFile := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blockingFile, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	_, idx := testCoreV1OpenAPI(t)
	surface, err := LoadSDK(".")
	if err != nil {
		t.Fatal(err)
	}
	joined := JoinSurfaceAndOpenAPI(surface, idx)
	m, prov, cov, err := BuildArtifacts(surface, idx, joined)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteArtifactsAtomic(blockingFile, m, prov, cov); err == nil {
		t.Fatal("expected WriteArtifactsAtomic to fail when outDir is a file")
	}
}
