package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func wrapWorkload(body string) string {
	return `package fixture

import (
	"context"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	corev1 "k8s.io/client-go/kubernetes/typed/core/v1"
)

func init() { panic("this workload must never execute") }
var _ = func() int { panic("sentinel side effect must not execute") }()

func Inspect(ctx context.Context, clientset *kubernetes.Clientset, dynStr string, dynBool bool, cond bool, unknownPods corev1.PodInterface) {
	_ = ctx
	_ = clientset
	_ = dynStr
	_ = dynBool
	_ = cond
	_ = unknownPods
` + body + `
}
`
}

func TestLocalValuesPositiveAndShadowing(t *testing.T) {
	m, _, err := readMapping(discoveredCompactMappingPath)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		src  string
		want int
	}{
		{
			name: "straight_line_receivers_and_locals",
			src: wrapWorkload(`
	const namespace = "team-a"
	core := clientset.CoreV1()
	pods := core.Pods(namespace)
	opts := metav1.ListOptions{}
	_, _ = pods.List(ctx, opts)

	name := "settings"
	_, _ = clientset.CoreV1().ConfigMaps(namespace).Get(ctx, name, metav1.GetOptions{})
`),
			want: 2,
		},
		{
			name: "receiver_copy_string_reassign_and_opts_copy",
			src: wrapWorkload(`
	var ns = ""
	ns = "team-b"
	core := clientset.CoreV1()
	pods := core.Pods(ns)
	pods2 := pods
	opts := metav1.ListOptions{}
	opts2 := opts
	_, _ = pods2.List(ctx, opts2)
`),
			want: 1,
		},
		{
			name: "explicit_watch_false_accepted_by_emptyOrFalseBoolFields",
			src: wrapWorkload(`
	opts := metav1.ListOptions{Watch: false}
	_, _ = clientset.CoreV1().Pods("team-a").List(ctx, opts)
`),
			want: 1,
		},
		{
			name: "shadowed_var_preserves_outer_object_identity",
			src: wrapWorkload(`
	ns := "outer-ns"
	{
		ns := ""
		_ = ns
	}
	_, _ = clientset.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
`),
			want: 1,
		},
		{
			name: "struct_copy_retains_value_after_original_mutated",
			src: wrapWorkload(`
	opts := metav1.ListOptions{}
	opts2 := opts
	opts.Watch = true
	pods := clientset.CoreV1().Pods("team-a")
	_, _ = pods.List(ctx, opts2)
	_, _ = pods.List(ctx, opts)
`),
			want: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, diags, err := analyzeWithDiagnostics(workload(t, tc.src), m)
			if err != nil {
				t.Fatal(err)
			}
			if len(calls) != tc.want {
				t.Fatalf("got %d calls, want %d (diags=%+v)", len(calls), tc.want, diags)
			}
		})
	}
}

func TestLocalValuesNegativeAndInvalidation(t *testing.T) {
	m, _, err := readMapping(discoveredCompactMappingPath)
	if err != nil {
		t.Fatal(err)
	}
	manual, _, err := readMapping("runtimeconditions.sdk-mapping.yaml")
	if err != nil {
		t.Fatal(err)
	}

	// emptyComposite on manual mapping must STILL reject explicit Watch:false
	watchFalseSrc := wrapWorkload(`
	_, _ = clientset.CoreV1().Pods("team-a").List(ctx, metav1.ListOptions{Watch: false})
`)
	manualCalls, err := analyze(workload(t, watchFalseSrc), manual)
	if err != nil {
		t.Fatal(err)
	}
	if len(manualCalls) != 0 {
		t.Fatalf("manual emptyComposite unexpectedly accepted Watch:false")
	}

	negCases := []struct {
		name     string
		src      string
		wantDiag bool
	}{
		{
			name:     "watch_true_local",
			src:      wrapWorkload(`opts := metav1.ListOptions{Watch: true}; _, _ = clientset.CoreV1().Pods("team-a").List(ctx, opts)`),
			wantDiag: true,
		},
		{
			name:     "unknown_watch_expr",
			src:      wrapWorkload(`opts := metav1.ListOptions{Watch: dynBool}; _, _ = clientset.CoreV1().Pods("team-a").List(ctx, opts)`),
			wantDiag: true,
		},
		{
			name:     "nonempty_unsupported_option_field",
			src:      wrapWorkload(`opts := metav1.ListOptions{LabelSelector: "a=b"}; _, _ = clientset.CoreV1().Pods("team-a").List(ctx, opts)`),
			wantDiag: true,
		},
		{
			name:     "known_string_reassigned_from_runtime",
			src:      wrapWorkload(`ns := "team-a"; ns = dynStr; _, _ = clientset.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})`),
			wantDiag: true,
		},
		{
			name:     "receiver_reassigned_from_unknown",
			src:      wrapWorkload(`pods := clientset.CoreV1().Pods("team-a"); pods = unknownPods; _, _ = pods.List(ctx, metav1.ListOptions{})`),
			wantDiag: true,
		},
		{
			name:     "options_mutated_to_watch_true",
			src:      wrapWorkload(`opts := metav1.ListOptions{}; opts.Watch = true; _, _ = clientset.CoreV1().Pods("team-a").List(ctx, opts)`),
			wantDiag: true,
		},
		{
			name:     "address_escape_invalidates_options",
			src:      wrapWorkload(`opts := metav1.ListOptions{}; p := &opts; _ = p; _, _ = clientset.CoreV1().Pods("team-a").List(ctx, opts)`),
			wantDiag: true,
		},
		{
			name:     "unknown_helper_invalidates_receiver",
			src:      wrapWorkload(`pods := clientset.CoreV1().Pods("team-a"); func(any){}(pods); _, _ = pods.List(ctx, metav1.ListOptions{})`),
			wantDiag: true,
		},
		{
			name:     "if_branch_mutation_invalidates_namespace",
			src:      wrapWorkload(`ns := "team-a"; if cond { ns = "" }; _, _ = clientset.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})`),
			wantDiag: true,
		},
		{
			name:     "loop_mutation_invalidates_options",
			src:      wrapWorkload(`opts := metav1.ListOptions{}; for i := 0; i < 1; i++ { opts.Watch = true }; _, _ = clientset.CoreV1().Pods("team-a").List(ctx, opts)`),
			wantDiag: true,
		},
		{
			name:     "closure_capture_mutation_invalidates_options",
			src:      wrapWorkload(`opts := metav1.ListOptions{}; fn := func() { opts.Watch = true }; _ = fn; _, _ = clientset.CoreV1().Pods("team-a").List(ctx, opts)`),
			wantDiag: true,
		},
		{
			name: "separate_functions_do_not_share_variable_names",
			src: wrapWorkload(`_ = dynStr`) + `
func HelperOne(clientset *kubernetes.Clientset) {
	pods := clientset.CoreV1().Pods("team-a")
	_ = pods
}
func HelperTwo(ctx context.Context, pods corev1.PodInterface) {
	_, _ = pods.List(ctx, metav1.ListOptions{})
}
`,
			wantDiag: true,
		},
	}

	for _, tc := range negCases {
		t.Run(tc.name, func(t *testing.T) {
			calls, diags, err := analyzeWithDiagnostics(workload(t, tc.src), m)
			if err != nil {
				t.Fatal(err)
			}
			if len(calls) != 0 {
				t.Fatalf("expected 0 emitted calls for %s, got %d (%+v)", tc.name, len(calls), calls)
			}
			if tc.wantDiag && len(diags) == 0 {
				t.Fatalf("expected guard rejection diagnostic for %s", tc.name)
			}
		})
	}
}

func TestInvalidEmptyOrFalseBoolFieldsMappingRejected(t *testing.T) {
	cases := []struct {
		name string
		arg  Argument
	}{
		{"missing_fields", Argument{Position: 1, Kind: "emptyOrFalseBoolFields", Type: &TypeRef{Package: "p", Name: "T"}}},
		{"unexported_field", Argument{Position: 1, Kind: "emptyOrFalseBoolFields", Type: &TypeRef{Package: "p", Name: "T"}, Fields: []string{"watch"}}},
		{"duplicate_field", Argument{Position: 1, Kind: "emptyOrFalseBoolFields", Type: &TypeRef{Package: "p", Name: "T"}, Fields: []string{"Watch", "Watch"}}},
		{"fields_on_emptyComposite", Argument{Position: 1, Kind: "emptyComposite", Type: &TypeRef{Package: "p", Name: "T"}, Fields: []string{"Watch"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := mapping(t)
			m.Rules[2].Match.Method.Arguments[0] = tc.arg
			if validateMapping(m) == nil {
				t.Fatalf("expected validateMapping error for %s", tc.name)
			}
		})
	}
}

func TestGenericEvaluatorUnrelatedTenantSDK(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/acme/tenant\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sdkSrc := `package sdk

type Client struct{}
type TenantHandle struct{}
type ProjectOpts struct {
	DryRun bool
	Tag    string
}

func (c *Client) Tenant(name string) *TenantHandle { return &TenantHandle{} }
func (t *TenantHandle) Run(project string, opts ProjectOpts) error { return nil }
`
	appSrc := `package app

import "example.com/acme/tenant/sdk"

func Execute(c *sdk.Client) {
	t := c.Tenant("acme")
	opts := sdk.ProjectOpts{DryRun: false}
	_ = t.Run("proj-1", opts)

	bad := opts
	bad.DryRun = true
	_ = t.Run("proj-1", bad)
}
`
	if err := os.MkdirAll(filepath.Join(dir, "sdk"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sdk", "sdk.go"), []byte(sdkSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app", "app.go"), []byte(appSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &packages.Config{
		Dir:  dir,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps | packages.NeedModule,
	}
	ps, err := packages.Load(cfg, "./app")
	if err != nil {
		t.Fatal(err)
	}
	if packages.PrintErrors(ps) > 0 {
		t.Fatal("failed loading synthetic tenant module")
	}

	m := Mapping{
		APIVersion: "runtimeconditions.io/sdk-mapping/v1alpha1",
		Kind:       "RuntimeConditionsSDKMapping",
	}
	m.Metadata.Name = "acme.tenant"
	m.Metadata.Version = "0.1.0"
	m.SDK.Ecosystem = "go"
	m.SDK.Package = "example.com/acme/tenant"
	m.SDK.Language = "go"
	m.Extension.ID = "https://example.test/ext"
	m.Rules = []Rule{
		{
			ID: "tenant-handle",
			Match: Match{Method: Method{
				Receiver:      TypeRef{Package: "example.com/acme/tenant/sdk", Name: "Client", Pointer: true},
				Name:          "Tenant",
				Root:          true,
				ArgumentCount: 1,
				Arguments:     []Argument{{Position: 0, Kind: "nonEmptyString"}},
			}},
			Produces: &Produces{Surface: "tenant-handle"},
		},
		{
			ID: "tenant-run",
			Match: Match{Method: Method{
				Receiver:        TypeRef{Package: "example.com/acme/tenant/sdk", Name: "TenantHandle", Pointer: true},
				Name:            "Run",
				ReceiverSurface: "tenant-handle",
				ArgumentCount:   2,
				Arguments: []Argument{
					{Position: 0, Kind: "nonEmptyString"},
					{Position: 1, Kind: "emptyOrFalseBoolFields", Type: &TypeRef{Package: "example.com/acme/tenant/sdk", Name: "ProjectOpts"}, Fields: []string{"DryRun"}},
				},
			}},
			Condition: &Condition{Writes: []Write{
				{Target: "kind", Value: "acme.api"},
				{Target: "interface.type", Value: "api"},
				{Target: "interface.operations[]", Value: map[string]any{"action": "run"}},
			}},
		},
	}
	if err := validateMapping(m); err != nil {
		t.Fatal(err)
	}
	calls, diags := analyzePackages(ps, m)
	if len(calls) != 1 || calls[0].Rule != "tenant-run" || len(diags) != 1 || !strings.Contains(diags[0].Reason, "DryRun") {
		t.Fatalf("unexpected generic tenant result: calls=%+v diags=%+v", calls, diags)
	}
}

func TestLocalValuesDeterminism(t *testing.T) {
	src := wrapWorkload(`
	const ns = "team-a"
	core := clientset.CoreV1()
	pods := core.Pods(ns)
	opts := metav1.ListOptions{Watch: false}
	_, _ = pods.List(ctx, opts)
`)
	d := workload(t, src)
	out1 := filepath.Join(t.TempDir(), "r1")
	out2 := filepath.Join(t.TempDir(), "r2")
	if err := run(d, discoveredCompactMappingPath, out1); err != nil {
		t.Fatal(err)
	}
	if err := run(d, discoveredCompactMappingPath, out2); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"profile.json", "trace.json"} {
		b1, _ := os.ReadFile(filepath.Join(out1, name))
		b2, _ := os.ReadFile(filepath.Join(out2, name))
		if !bytes.Equal(b1, b2) {
			t.Fatalf("%s not deterministic", name)
		}
	}
}
