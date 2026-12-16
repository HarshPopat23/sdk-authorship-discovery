package main

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
)

func generateListWatchProfileForTest(t *testing.T) string {
	t.Helper()
	outDir := t.TempDir()
	cmd := exec.Command(
		"go", "run", ".",
		"--project", "list_watch_fixture",
		"--mapping", "../kubernetes-go-verification-runner/results/discovered-list-watch-compact-sdk-mapping.yaml",
		"--out", outDir,
	)
	cmd.Dir = "../kubernetes-go-demo"
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate list/watch profile: %v\n%s", err, string(out))
	}
	return filepath.Join(outDir, "profile.json")
}

func TestDeriveRBACPolicyRuleFromGeneratedProfile(t *testing.T) {
	profilePath := generateListWatchProfileForTest(t)
	conds, err := loadProfileConditions(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(conds) != 3 {
		t.Fatalf("expected 3 generated conditions, got %d", len(conds))
	}
	var rules []rbacv1.PolicyRule
	for _, c := range conds {
		r, err := deriveRBACPolicyRule(c)
		if err != nil {
			t.Fatalf("deriveRBACPolicyRule: %v", err)
		}
		rules = append(rules, r)
	}
	wantList := rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"list"}}
	wantWatch := rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"watch"}}
	if !reflect.DeepEqual(rules[0], wantList) {
		t.Fatalf("rules[0] = %+v, want %+v", rules[0], wantList)
	}
	if !reflect.DeepEqual(rules[1], wantWatch) || !reflect.DeepEqual(rules[2], wantWatch) {
		t.Fatalf("watch rules = %+v / %+v, want %+v", rules[1], rules[2], wantWatch)
	}
}

func TestDeriveRBACPolicyRule(t *testing.T) {
	listCond := map[string]any{
		"kind": "kubernetes.api",
		"interface": map[string]any{
			"type": "api",
			"operations": []any{
				map[string]any{"verb": "list", "apiGroup": "", "apiVersion": "v1", "resource": "pods", "scope": "namespaced"},
			},
		},
	}
	watchCond := map[string]any{
		"kind": "kubernetes.api",
		"interface": map[string]any{
			"type": "api",
			"operations": []any{
				map[string]any{"verb": "watch", "apiGroup": "", "apiVersion": "v1", "resource": "pods", "scope": "namespaced"},
			},
		},
	}

	listRule, err := deriveRBACPolicyRule(listCond)
	if err != nil {
		t.Fatal(err)
	}
	watchRule, err := deriveRBACPolicyRule(watchCond)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(listRule.Verbs, []string{"list"}) || !reflect.DeepEqual(listRule.Resources, []string{"pods"}) {
		t.Fatalf("unexpected list rule: %+v", listRule)
	}
	if !reflect.DeepEqual(watchRule.Verbs, []string{"watch"}) || !reflect.DeepEqual(watchRule.Resources, []string{"pods"}) {
		t.Fatalf("unexpected watch rule: %+v", watchRule)
	}

	for _, bad := range []map[string]any{
		nil,
		{"kind": "other", "interface": map[string]any{"type": "api", "operations": []any{}}},
		{"kind": "kubernetes.api", "interface": map[string]any{"type": "api", "operations": []any{
			map[string]any{"verb": "unknown", "apiGroup": "", "apiVersion": "v1", "resource": "pods", "scope": "namespaced"},
		}}},
		{"kind": "kubernetes.api", "interface": map[string]any{"type": "api", "operations": []any{
			map[string]any{"verb": "list", "apiVersion": "v1", "resource": "pods", "scope": "namespaced"},
		}}},
	} {
		if _, err := deriveRBACPolicyRule(bad); err == nil {
			t.Fatalf("expected error for invalid condition %+v", bad)
		}
	}
}
