package main

import (
	"encoding/json"
	"fmt"
	"os"

	rbacv1 "k8s.io/api/rbac/v1"
)

func loadProfileConditions(profilePath string) ([]map[string]any, error) {
	b, err := os.ReadFile(profilePath)
	if err != nil {
		return nil, err
	}
	var prof struct {
		Conditions []map[string]any `json:"conditions"`
	}
	if err := json.Unmarshal(b, &prof); err != nil {
		return nil, err
	}
	if len(prof.Conditions) == 0 {
		return nil, fmt.Errorf("no conditions in profile %s", profilePath)
	}
	return prof.Conditions, nil
}

// deriveRBACPolicyRule translates one validated kubernetes.api Condition
// operation into a Kubernetes RBAC PolicyRule without reading discovery
// traces, application ASTs, or fixture labels. Namespace scoping must be
// supplied by explicit platform/test deployment configuration.
func deriveRBACPolicyRule(condition map[string]any) (rbacv1.PolicyRule, error) {
	if condition == nil {
		return rbacv1.PolicyRule{}, fmt.Errorf("nil condition")
	}
	kind, _ := condition["kind"].(string)
	iface, _ := condition["interface"].(map[string]any)
	ifaceType, _ := iface["type"].(string)
	if kind != "kubernetes.api" || ifaceType != "api" {
		return rbacv1.PolicyRule{}, fmt.Errorf("unsupported condition kind=%q type=%q", kind, ifaceType)
	}
	ops, ok := iface["operations"].([]any)
	if !ok || len(ops) != 1 {
		return rbacv1.PolicyRule{}, fmt.Errorf("expected exactly 1 operation in condition")
	}
	op, ok := ops[0].(map[string]any)
	if !ok {
		return rbacv1.PolicyRule{}, fmt.Errorf("malformed operation object")
	}
	verb, _ := op["verb"].(string)
	apiGroup, hasGroup := op["apiGroup"].(string)
	apiVersion, _ := op["apiVersion"].(string)
	resource, _ := op["resource"].(string)
	scope, _ := op["scope"].(string)
	if !hasGroup || apiVersion == "" || resource == "" || (scope != "namespaced" && scope != "cluster") {
		return rbacv1.PolicyRule{}, fmt.Errorf("incomplete operation fields: %+v", op)
	}
	if verb != "list" && verb != "watch" && verb != "get" {
		return rbacv1.PolicyRule{}, fmt.Errorf("unsupported verb %q for bounded RBAC consumer", verb)
	}
	return rbacv1.PolicyRule{
		APIGroups: []string{apiGroup},
		Resources: []string{resource},
		Verbs:     []string{verb},
	}, nil
}
