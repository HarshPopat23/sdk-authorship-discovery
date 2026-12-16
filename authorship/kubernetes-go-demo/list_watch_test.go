package main

import (
	"bytes"
	"encoding/json"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

const discoveredListWatchMappingPath = "../kubernetes-go-verification-runner/results/discovered-list-watch-compact-sdk-mapping.yaml"

func extractVerbs(calls []Call) []string {
	var out []string
	for _, c := range calls {
		iface := c.Condition["interface"].(map[string]any)
		ops := iface["operations"].([]any)
		op := ops[0].(map[string]any)
		out = append(out, op["verb"].(string))
	}
	return out
}

func TestListWatchStaticMatrix(t *testing.T) {
	m, _, err := readMapping(discoveredListWatchMappingPath)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name      string
		src       string
		wantVerbs []string
		wantDiag  bool
	}{
		{
			name:      "list_empty_options",
			src:       wrapWorkload(`_, _ = clientset.CoreV1().Pods("team-a").List(ctx, metav1.ListOptions{})`),
			wantVerbs: []string{"list"},
		},
		{
			name:      "list_explicit_watch_false",
			src:       wrapWorkload(`_, _ = clientset.CoreV1().Pods("team-a").List(ctx, metav1.ListOptions{Watch: false})`),
			wantVerbs: []string{"list"},
		},
		{
			name:      "list_explicit_watch_true_never_emits_list",
			src:       wrapWorkload(`_, _ = clientset.CoreV1().Pods("team-a").List(ctx, metav1.ListOptions{Watch: true})`),
			wantVerbs: nil,
			wantDiag:  true,
		},
		{
			name:      "list_unknown_watch_rejected",
			src:       wrapWorkload(`_, _ = clientset.CoreV1().Pods("team-a").List(ctx, metav1.ListOptions{Watch: dynBool})`),
			wantVerbs: nil,
			wantDiag:  true,
		},
		{
			name:      "watch_empty_options",
			src:       wrapWorkload(`_, _ = clientset.CoreV1().Pods("team-a").Watch(ctx, metav1.ListOptions{})`),
			wantVerbs: []string{"watch"},
		},
		{
			name:      "watch_explicit_false_overridden_by_sdk",
			src:       wrapWorkload(`_, _ = clientset.CoreV1().Pods("team-a").Watch(ctx, metav1.ListOptions{Watch: false})`),
			wantVerbs: []string{"watch"},
		},
		{
			name:      "watch_explicit_true",
			src:       wrapWorkload(`_, _ = clientset.CoreV1().Pods("team-a").Watch(ctx, metav1.ListOptions{Watch: true})`),
			wantVerbs: []string{"watch"},
		},
		{
			name:      "watch_unknown_watch_field_only_still_forced_true",
			src:       wrapWorkload(`_, _ = clientset.CoreV1().Pods("team-a").Watch(ctx, metav1.ListOptions{Watch: dynBool})`),
			wantVerbs: []string{"watch"},
		},
		{
			name:      "watch_unknown_struct_var_rejected",
			src:       wrapWorkload(`var opts metav1.ListOptions; _, _ = clientset.CoreV1().Pods("team-a").Watch(ctx, opts)`),
			wantVerbs: nil,
			wantDiag:  true,
		},
		{
			name:      "watch_nonempty_unsupported_field_rejected",
			src:       wrapWorkload(`_, _ = clientset.CoreV1().Pods("team-a").Watch(ctx, metav1.ListOptions{LabelSelector: "a=b"})`),
			wantVerbs: nil,
			wantDiag:  true,
		},
		{
			name: "local_receiver_and_snapshot_copy_distinction",
			src: wrapWorkload(`
	const ns = "team-a"
	core := clientset.CoreV1()
	pods := core.Pods(ns)
	opts := metav1.ListOptions{Watch: false}
	optsCopy := opts
	opts.LabelSelector = "x=y"
	_, _ = pods.List(ctx, optsCopy)
	_, _ = pods.Watch(ctx, optsCopy)
	_, _ = pods.Watch(ctx, opts)
`),
			wantVerbs: []string{"list", "watch"},
			wantDiag:  true,
		},
		{
			name:      "watch_address_escape_and_unknown_ns_no_fixture_fallback",
			src:       wrapWorkload(`opts := metav1.ListOptions{}; p := &opts; _ = p; _, _ = clientset.CoreV1().Pods("team-a").Watch(ctx, opts); _, _ = clientset.CoreV1().Pods(dynStr).Watch(ctx, metav1.ListOptions{})`),
			wantVerbs: nil,
			wantDiag:  true,
		},
		{
			name: "unrelated_local_watch_does_not_match",
			src: wrapWorkload(`_ = dynStr`) + `
type LocalWatcher struct{}
func (*LocalWatcher) CoreV1() *LocalWatcher { return nil }
func (*LocalWatcher) Pods(string) *LocalWatcher { return nil }
func (*LocalWatcher) Watch(context.Context, metav1.ListOptions) (int, error) { return 0, nil }
func UseLocal(ctx context.Context, lw *LocalWatcher) {
	_, _ = lw.CoreV1().Pods("team-a").Watch(ctx, metav1.ListOptions{})
}
`,
			wantVerbs: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, diags, err := analyzeWithDiagnostics(workload(t, tc.src), m)
			if err != nil {
				t.Fatal(err)
			}
			gotVerbs := extractVerbs(calls)
			if !reflect.DeepEqual(gotVerbs, tc.wantVerbs) {
				t.Fatalf("got verbs %v, want %v (diags=%+v)", gotVerbs, tc.wantVerbs, diags)
			}
			if tc.wantDiag && len(diags) == 0 {
				t.Fatalf("expected diagnostic for %s", tc.name)
			}
		})
	}
}

func TestListWatchMappingValidationAndDeterminism(t *testing.T) {
	m, _, err := readMapping(discoveredListWatchMappingPath)
	if err != nil {
		t.Fatal(err)
	}
	// Duplicate/ambiguous selector on Watch rejected
	dup := m
	dup.Rules = append([]Rule(nil), m.Rules...)
	last := dup.Rules[len(dup.Rules)-1]
	last.ID = "pods-watch-dup"
	dup.Rules = append(dup.Rules, last)
	if validateMapping(dup) == nil {
		t.Fatal("expected ambiguous selector rejection")
	}

	src := wrapWorkload(`
	const ns = "team-a"
	pods := clientset.CoreV1().Pods(ns)
	_, _ = pods.List(ctx, metav1.ListOptions{})
	_, _ = pods.Watch(ctx, metav1.ListOptions{Watch: false})
`)
	d := workload(t, src)
	out1 := filepath.Join(t.TempDir(), "lw1")
	out2 := filepath.Join(t.TempDir(), "lw2")
	if err := run(d, discoveredListWatchMappingPath, out1); err != nil {
		t.Fatal(err)
	}
	if err := run(d, discoveredListWatchMappingPath, out2); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"profile.json", "trace.json"} {
		b1, _ := os.ReadFile(filepath.Join(out1, name))
		b2, _ := os.ReadFile(filepath.Join(out2, name))
		if !bytes.Equal(b1, b2) {
			t.Fatalf("%s not deterministic", name)
		}
	}
	pBytes, _ := os.ReadFile(filepath.Join(out1, "profile.json"))
	if strings.Contains(string(pBytes), `"demo"`) || strings.Contains(string(pBytes), `"fixture-item"`) {
		t.Fatalf("fixture leakage in profile: %s", string(pBytes))
	}
	var prof map[string]any
	if err := json.Unmarshal(pBytes, &prof); err != nil {
		t.Fatal(err)
	}
	if len(prof["conditions"].([]any)) != 2 {
		t.Fatalf("expected 2 conditions (list + watch), got %d", len(prof["conditions"].([]any)))
	}
}

func TestWatchSignatureMatchesClientGo(t *testing.T) {
	cfg := &packages.Config{
		Dir:  "fixture",
		Mode: packages.NeedTypes | packages.NeedDeps | packages.NeedImports,
	}
	ps, err := packages.Load(cfg, "k8s.io/client-go/kubernetes/typed/core/v1")
	if err != nil {
		t.Fatal(err)
	}
	if packages.PrintErrors(ps) > 0 {
		t.Fatal("failed loading client-go typed/core/v1")
	}
	obj := ps[0].Types.Scope().Lookup("PodInterface")
	if obj == nil {
		t.Fatal("PodInterface not found")
	}
	sel := types.NewMethodSet(obj.Type()).Lookup(nil, "Watch")
	if sel == nil {
		t.Fatal("PodInterface.Watch not found")
	}
	sig := sel.Type().(*types.Signature)
	if sig.Params().Len() != 2 || sig.Results().Len() != 2 {
		t.Fatalf("unexpected Watch signature: %s", sig)
	}
	if got := sig.Results().At(0).Type().String(); got != "k8s.io/apimachinery/pkg/watch.Interface" {
		t.Fatalf("unexpected Watch return type: %s", got)
	}
}

func TestGeneratedWatchProfileAndTraceFromFixture(t *testing.T) {
	outDir := t.TempDir()
	if err := run("list_watch_fixture", discoveredListWatchMappingPath, outDir); err != nil {
		t.Fatalf("run list_watch_fixture: %v", err)
	}
	pBytes, err := os.ReadFile(filepath.Join(outDir, "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var prof struct {
		Conditions []struct {
			Kind      string `json:"kind"`
			Interface struct {
				Type       string `json:"type"`
				Operations []struct {
					Verb       string `json:"verb"`
					APIGroup   string `json:"apiGroup"`
					APIVersion string `json:"apiVersion"`
					Resource   string `json:"resource"`
					Scope      string `json:"scope"`
				} `json:"operations"`
			} `json:"interface"`
		} `json:"conditions"`
	}
	if err := json.Unmarshal(pBytes, &prof); err != nil {
		t.Fatal(err)
	}
	if len(prof.Conditions) != 3 {
		t.Fatalf("expected 3 conditions (list + 2 watch), got %d", len(prof.Conditions))
	}
	var gotVerbs []string
	for _, c := range prof.Conditions {
		if c.Kind != "kubernetes.api" || c.Interface.Type != "api" || len(c.Interface.Operations) != 1 {
			t.Fatalf("unexpected condition shape: %+v", c)
		}
		op := c.Interface.Operations[0]
		if op.Resource != "pods" || op.Scope != "namespaced" || op.APIVersion != "v1" || op.APIGroup != "" {
			t.Fatalf("unexpected operation metadata: %+v", op)
		}
		gotVerbs = append(gotVerbs, op.Verb)
	}
	if !reflect.DeepEqual(gotVerbs, []string{"list", "watch", "watch"}) {
		t.Fatalf("got verbs %v, want [list watch watch]", gotVerbs)
	}

	tBytes, err := os.ReadFile(filepath.Join(outDir, "trace.json"))
	if err != nil {
		t.Fatal(err)
	}
	var trace struct {
		Calls []Call `json:"calls"`
	}
	if err := json.Unmarshal(tBytes, &trace); err != nil {
		t.Fatal(err)
	}
	if len(trace.Calls) != 3 {
		t.Fatalf("expected 3 trace calls, got %d", len(trace.Calls))
	}
	wantRules := []string{"pods-list", "pods-watch", "pods-watch"}
	wantPos := []string{"workload.go:12", "workload.go:13", "workload.go:14"}
	for i, c := range trace.Calls {
		if c.Rule != wantRules[i] || c.Position != wantPos[i] {
			t.Fatalf("call[%d] got rule=%s pos=%s, want rule=%s pos=%s", i, c.Rule, c.Position, wantRules[i], wantPos[i])
		}
	}
}
