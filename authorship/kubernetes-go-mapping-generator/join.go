package main

import (
	"fmt"
	"sort"
	"strings"
)

type MatchedOperation struct {
	SDK       DiscoveredMethod `json:"sdk"`
	OpenAPI   OpenAPIOperation `json:"openapi"`
	RuleID    string           `json:"ruleId"`
	SurfaceID string           `json:"surfaceId"`
	Evidence  string           `json:"evidence"`
}

type JoinResult struct {
	Matched         []MatchedOperation
	ExcludedGetters []ExcludedItem
	ExcludedMethods []ExcludedItem
}

func JoinSurfaceAndOpenAPI(surface *SDKSurface, index *OpenAPIIndex) *JoinResult {
	res := &JoinResult{
		ExcludedGetters: append([]ExcludedItem(nil), surface.ExcludedGetters...),
		ExcludedMethods: append([]ExcludedItem(nil), surface.ExcludedMethods...),
	}

	invalidByPath := map[string]string{}
	for _, inv := range index.InvalidMetadata {
		invalidByPath[inv.Symbol] = inv.Reason
	}

	methods := append([]DiscoveredMethod(nil), surface.Methods...)
	sort.Slice(methods, func(i, j int) bool {
		if methods[i].GetterName != methods[j].GetterName {
			return methods[i].GetterName < methods[j].GetterName
		}
		return methods[i].MethodName < methods[j].MethodName
	})

	for _, m := range methods {
		symbol := fmt.Sprintf("%s.%s.%s", CoreV1TypedPkg, m.InterfaceName, m.MethodName)
		if m.ObjectPkg != CoreV1APIPkg {
			res.ExcludedMethods = append(res.ExcludedMethods, ExcludedItem{
				Symbol:    symbol,
				Signature: m.Signature,
				Reason:    fmt.Sprintf("object package %s is outside core/v1 (%s)", m.ObjectPkg, CoreV1APIPkg),
			})
			continue
		}

		var candidates []OpenAPIOperation
		for _, op := range index.Supported {
			if op.Scope == m.Scope &&
				op.Action == m.Action &&
				op.GVK.Group == "" &&
				op.GVK.Version == "v1" &&
				op.GVK.Kind == m.ObjectName {
				candidates = append(candidates, op)
			}
		}

		if len(candidates) == 0 {
			reason := fmt.Sprintf("no OpenAPI core/v1 %s %s operation matched GVK Kind %s", m.Scope, m.Action, m.ObjectName)
			if len(invalidByPath) > 0 {
				reason += " (some OpenAPI routes had invalid/missing metadata)"
			}
			res.ExcludedMethods = append(res.ExcludedMethods, ExcludedItem{
				Symbol:    symbol,
				Signature: m.Signature,
				Reason:    reason,
			})
			continue
		}

		if len(candidates) > 1 {
			paths := make([]string, len(candidates))
			for i, c := range candidates {
				paths[i] = c.Path
			}
			sort.Strings(paths)
			res.ExcludedMethods = append(res.ExcludedMethods, ExcludedItem{
				Symbol:    symbol,
				Signature: m.Signature,
				Reason:    fmt.Sprintf("ambiguous OpenAPI candidates (%d): %s", len(candidates), strings.Join(paths, ", ")),
			})
			continue
		}

		op := candidates[0]
		surfaceID := op.Resource + "-client"
		ruleID := op.Resource + "-" + op.Action
		res.Matched = append(res.Matched, MatchedOperation{
			SDK:       m,
			OpenAPI:   op,
			RuleID:    ruleID,
			SurfaceID: surfaceID,
			Evidence: fmt.Sprintf(
				"scope=%s action=%s gvk=/v1/%s -> %s %s (%s)",
				m.Scope, m.Action, m.ObjectName, op.HTTPMethod, op.Path, op.OperationID,
			),
		})
	}

	sort.Slice(res.Matched, func(i, j int) bool {
		if res.Matched[i].OpenAPI.Resource != res.Matched[j].OpenAPI.Resource {
			return res.Matched[i].OpenAPI.Resource < res.Matched[j].OpenAPI.Resource
		}
		return res.Matched[i].OpenAPI.Action < res.Matched[j].OpenAPI.Action
	})
	sort.Slice(res.ExcludedGetters, func(i, j int) bool {
		return res.ExcludedGetters[i].Symbol < res.ExcludedGetters[j].Symbol
	})
	sort.Slice(res.ExcludedMethods, func(i, j int) bool {
		if res.ExcludedMethods[i].Symbol != res.ExcludedMethods[j].Symbol {
			return res.ExcludedMethods[i].Symbol < res.ExcludedMethods[j].Symbol
		}
		return res.ExcludedMethods[i].Reason < res.ExcludedMethods[j].Reason
	})

	return res
}
