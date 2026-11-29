package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	ExpectedOpenAPISHA256 = "a3cbb14c08e7832e80776e717a5658a178dccb3562cc5c1238193634b6985ff8"
	ExpectedOpenAPIURL    = "https://raw.githubusercontent.com/kubernetes/kubernetes/24e2b02af5543d7910c2bb074c7264df5a8f0467/api/openapi-spec/v3/api__v1_openapi.json"
)

type GVK struct {
	Group   string `json:"group"`
	Version string `json:"version"`
	Kind    string `json:"kind"`
}

type OpenAPIOperation struct {
	HTTPMethod  string `json:"httpMethod"`
	Path        string `json:"path"`
	OperationID string `json:"operationId"`
	Action      string `json:"action"`
	GVK         GVK    `json:"gvk"`
	Scope       string `json:"scope"`
	Resource    string `json:"resource"`
}

type OpenAPIIndex struct {
	SHA256          string
	PathCount       int
	OperationCount  int
	Supported       []OpenAPIOperation
	InvalidMetadata []ExcludedItem
}

type rawOpenAPIDoc struct {
	OpenAPI string                                `json:"openapi"`
	Paths   map[string]map[string]json.RawMessage `json:"paths"`
}

type rawOp struct {
	OperationID string `json:"operationId"`
	Action      string `json:"x-kubernetes-action"`
	GVK         *GVK   `json:"x-kubernetes-group-version-kind"`
}

var httpMethods = map[string]bool{
	"get": true, "post": true, "put": true, "delete": true,
	"patch": true, "head": true, "options": true, "trace": true,
}

func ParseAndIndexOpenAPI(raw []byte, expectedSHA256 string) (*OpenAPIIndex, error) {
	actualSHA := fmt.Sprintf("%x", sha256.Sum256(raw))
	if expectedSHA256 != "" && actualSHA != expectedSHA256 {
		return nil, fmt.Errorf("OpenAPI checksum mismatch: got %s, expected %s", actualSHA, expectedSHA256)
	}

	var doc rawOpenAPIDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse OpenAPI JSON: %w", err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.") {
		return nil, fmt.Errorf("expected OpenAPI v3 document, got %q", doc.OpenAPI)
	}

	paths := make([]string, 0, len(doc.Paths))
	for p := range doc.Paths {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	index := &OpenAPIIndex{
		SHA256:    actualSHA,
		PathCount: len(doc.Paths),
	}

	for _, path := range paths {
		item := doc.Paths[path]
		for method := range item {
			if httpMethods[strings.ToLower(method)] {
				index.OperationCount++
			}
		}

		scope, resource, expectedAction, ok := classifyTopLevelCorePath(path)
		if !ok {
			continue
		}
		rawGet, hasGet := item["get"]
		if !hasGet {
			continue
		}
		var op rawOp
		if err := json.Unmarshal(rawGet, &op); err != nil {
			index.InvalidMetadata = append(index.InvalidMetadata, ExcludedItem{
				Symbol: "GET " + path,
				Reason: fmt.Sprintf("malformed GET operation: %v", err),
			})
			continue
		}
		if op.OperationID == "" || op.Action == "" || op.GVK == nil || op.GVK.Version == "" || op.GVK.Kind == "" {
			index.InvalidMetadata = append(index.InvalidMetadata, ExcludedItem{
				Symbol: "GET " + path,
				Reason: "missing operationId, x-kubernetes-action, or x-kubernetes-group-version-kind",
			})
			continue
		}
		if op.Action != expectedAction {
			index.InvalidMetadata = append(index.InvalidMetadata, ExcludedItem{
				Symbol: "GET " + path,
				Reason: fmt.Sprintf("x-kubernetes-action %q does not match path shape %q", op.Action, expectedAction),
			})
			continue
		}
		if op.GVK.Group != "" || op.GVK.Version != "v1" {
			index.InvalidMetadata = append(index.InvalidMetadata, ExcludedItem{
				Symbol: "GET " + path,
				Reason: fmt.Sprintf("unsupported GVK group=%q version=%q", op.GVK.Group, op.GVK.Version),
			})
			continue
		}

		index.Supported = append(index.Supported, OpenAPIOperation{
			HTTPMethod:  "GET",
			Path:        path,
			OperationID: op.OperationID,
			Action:      op.Action,
			GVK:         *op.GVK,
			Scope:       scope,
			Resource:    resource,
		})
	}

	return index, nil
}

// classifyTopLevelCorePath matches only the 4 top-level /api/v1 GET resource shapes.
func classifyTopLevelCorePath(path string) (scope, resource, action string, ok bool) {
	if !strings.HasPrefix(path, "/api/v1/") {
		return "", "", "", false
	}
	rest := strings.TrimPrefix(path, "/api/v1/")
	parts := strings.Split(rest, "/")
	for _, part := range parts {
		if part == "" {
			return "", "", "", false
		}
	}

	switch len(parts) {
	case 1:
		// /api/v1/{resource} (includes /api/v1/namespaces, and all-namespace /api/v1/pods)
		if isTemplateParam(parts[0]) {
			return "", "", "", false
		}
		return "cluster", parts[0], "list", true
	case 2:
		// /api/v1/{resource}/{name} (e.g. /api/v1/namespaces/{name}, /api/v1/nodes/{name})
		if isTemplateParam(parts[0]) || !isTemplateParam(parts[1]) {
			return "", "", "", false
		}
		return "cluster", parts[0], "get", true
	case 3:
		// /api/v1/namespaces/{namespace}/{resource} (excluding /api/v1/namespaces/{name}/status|finalize)
		if parts[0] != "namespaces" || !isTemplateParam(parts[1]) || isTemplateParam(parts[2]) {
			return "", "", "", false
		}
		if parts[2] == "status" || parts[2] == "finalize" {
			return "", "", "", false
		}
		return "namespaced", parts[2], "list", true
	case 4:
		// /api/v1/namespaces/{namespace}/{resource}/{name}
		if parts[0] != "namespaces" || !isTemplateParam(parts[1]) || isTemplateParam(parts[2]) || !isTemplateParam(parts[3]) {
			return "", "", "", false
		}
		return "namespaced", parts[2], "get", true
	default:
		return "", "", "", false
	}
}

func isTemplateParam(segment string) bool {
	return len(segment) >= 3 && segment[0] == '{' && segment[len(segment)-1] == '}'
}
