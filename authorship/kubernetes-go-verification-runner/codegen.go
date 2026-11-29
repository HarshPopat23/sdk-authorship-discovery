package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"strconv"
)

func GenerateGoCases(manifest *CaseManifest) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("// Code generated from mapping and provenance records. DO NOT EDIT.\n")
	buf.WriteString("package main\n\n")
	buf.WriteString("import (\n")
	buf.WriteString("\t\"context\"\n\n")
	buf.WriteString("\tmetav1 \"k8s.io/apimachinery/pkg/apis/meta/v1\"\n")
	buf.WriteString("\t\"k8s.io/client-go/kubernetes\"\n")
	buf.WriteString(")\n\n")
	buf.WriteString("type generatedCase func(ctx context.Context, clientset *kubernetes.Clientset) (sdkMethod string, responseVerified bool, err error)\n\n")
	buf.WriteString("var generatedCases = map[string]generatedCase{\n")

	for _, c := range manifest.Cases {
		getterCall := fmt.Sprintf("clientset.CoreV1().%s()", c.Getter)
		if c.Scope == "namespaced" {
			getterCall = fmt.Sprintf("clientset.CoreV1().%s(%s)", c.Getter, strconv.Quote(c.Namespace))
		}
		buf.WriteString(fmt.Sprintf("\t%s: func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {\n", strconv.Quote(c.RuleID)))
		if c.MethodName == "List" {
			buf.WriteString(fmt.Sprintf("\t\tres, err := %s.List(ctx, metav1.ListOptions{})\n", getterCall))
			buf.WriteString(fmt.Sprintf("\t\treturn %s, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err\n", strconv.Quote(c.SDKMethod)))
		} else {
			buf.WriteString(fmt.Sprintf("\t\tres, err := %s.Get(ctx, %s, metav1.GetOptions{})\n", getterCall, strconv.Quote(c.FixtureName)))
			if c.Scope == "namespaced" {
				buf.WriteString(fmt.Sprintf("\t\treturn %s, err == nil && res != nil && res.Name == %s && res.Namespace == %s, err\n", strconv.Quote(c.SDKMethod), strconv.Quote(c.FixtureName), strconv.Quote(c.Namespace)))
			} else {
				buf.WriteString(fmt.Sprintf("\t\treturn %s, err == nil && res != nil && res.Name == %s, err\n", strconv.Quote(c.SDKMethod), strconv.Quote(c.FixtureName)))
			}
		}
		buf.WriteString("\t},\n")
	}

	buf.WriteString("}\n")
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated Go source: %w", err)
	}
	return formatted, nil
}

func GenerateManifestJSON(manifest *CaseManifest) ([]byte, error) {
	b, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
