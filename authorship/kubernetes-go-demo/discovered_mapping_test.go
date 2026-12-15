package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const discoveredCompactMappingPath = "../kubernetes-go-verification-runner/results/discovered-compact-sdk-mapping.yaml"

func TestDiscoveredCompactMappingE2EAndDeterminism(t *testing.T) {
	out1 := filepath.Join(t.TempDir(), "run1")
	out2 := filepath.Join(t.TempDir(), "run2")
	if err := run("fixture", discoveredCompactMappingPath, out1); err != nil {
		t.Fatalf("run1: %v", err)
	}
	if err := run("fixture", discoveredCompactMappingPath, out2); err != nil {
		t.Fatalf("run2: %v", err)
	}
	for _, name := range []string{"profile.json", "trace.json"} {
		b1, err := os.ReadFile(filepath.Join(out1, name))
		if err != nil {
			t.Fatal(err)
		}
		b2, err := os.ReadFile(filepath.Join(out2, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("%s is not deterministic across identical runs", name)
		}
	}

	var profile struct {
		Extensions []string `json:"extensions"`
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
	pBytes, err := os.ReadFile(filepath.Join(out1, "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(pBytes, &profile); err != nil {
		t.Fatal(err)
	}
	if len(profile.Conditions) != 3 {
		t.Fatalf("expected 3 conditions, got %d", len(profile.Conditions))
	}
	wantOps := []string{"list:pods:namespaced", "list:configmaps:namespaced", "get:configmaps:namespaced"}
	var gotOps []string
	for _, c := range profile.Conditions {
		if c.Kind != "kubernetes.api" || c.Interface.Type != "api" || len(c.Interface.Operations) != 1 {
			t.Fatalf("unexpected condition shape: %+v", c)
		}
		op := c.Interface.Operations[0]
		gotOps = append(gotOps, op.Verb+":"+op.Resource+":"+op.Scope)
	}
	if !reflect.DeepEqual(gotOps, wantOps) {
		t.Fatalf("got operations %v, want %v", gotOps, wantOps)
	}

	var trace struct {
		SDKModule  string `json:"sdkModule"`
		SDKVersion string `json:"sdkVersion"`
		Calls      []Call `json:"calls"`
	}
	tBytes, err := os.ReadFile(filepath.Join(out1, "trace.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(tBytes, &trace); err != nil {
		t.Fatal(err)
	}
	if trace.SDKModule != "k8s.io/client-go" || trace.SDKVersion != validatedVersion || len(trace.Calls) != 3 {
		t.Fatalf("unexpected trace metadata/calls: %+v", trace)
	}
	for _, c := range trace.Calls {
		if len(c.Arguments) == 0 {
			t.Fatalf("expected recorded argument checks on %s", c.Rule)
		}
		for _, a := range c.Arguments {
			if !a.Passed {
				t.Fatalf("expected passed argument check on %s: %+v", c.Rule, a)
			}
		}
	}
}

func TestDiscoveredCompactMappingVariantsAndGuards(t *testing.T) {
	m, _, err := readMapping(discoveredCompactMappingPath)
	if err != nil {
		t.Fatalf("readMapping discovered compact: %v", err)
	}
	baseSrc, err := os.ReadFile("fixture/workload.go")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		edit func(string) string
		want int
	}{
		{"different_constants", func(s string) string {
			return strings.ReplaceAll(strings.ReplaceAll(s, `"demo"`, `"prod-ns"`), `"settings"`, `"app-cfg"`)
		}, 3},
		{"runtime_list_options_rejected", func(s string) string {
			return strings.Replace(s, "_, _ = clientset.CoreV1().Pods(\"demo\").List(ctx, metav1.ListOptions{})", "var opts metav1.ListOptions; _, _ = clientset.CoreV1().Pods(\"demo\").List(ctx, opts)", 1)
		}, 2},
		{"watch_true_rejected", func(s string) string {
			return strings.Replace(s, "metav1.ListOptions{}", "metav1.ListOptions{Watch: true}", 1)
		}, 2},
		{"sentinel_no_execution_side_effect", func(s string) string {
			return s + "\nvar _ = func() int { panic(\"sentinel side effect must not execute\") }()\n"
		}, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, err := analyze(workload(t, tc.edit(string(baseSrc))), m)
			if err != nil {
				t.Fatal(err)
			}
			if len(calls) != tc.want {
				t.Fatalf("got %d calls, want %d", len(calls), tc.want)
			}
		})
	}
}

func TestCyclicSurfaceRejectedAndStaleOutputsCleaned(t *testing.T) {
	m := mapping(t)
	m.Rules[0].Match.Method.Root = false
	m.Rules[0].Match.Method.ReceiverSurface = m.Rules[1].Produces.Surface
	if err := validateMapping(m); err == nil {
		t.Fatal("expected cyclic receiver surface rejection")
	}

	outDir := t.TempDir()
	staleTrace := filepath.Join(outDir, "trace.json")
	staleProfile := filepath.Join(outDir, "profile.json")
	for _, p := range []string{staleTrace, staleProfile} {
		if err := os.WriteFile(p, []byte(`{"stale":true}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := run("fixture", "does-not-exist.yaml", outDir); err == nil {
		t.Fatal("expected missing mapping error")
	}
	for _, p := range []string{staleTrace, staleProfile} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("stale output %s not removed on failed run", p)
		}
	}
}
