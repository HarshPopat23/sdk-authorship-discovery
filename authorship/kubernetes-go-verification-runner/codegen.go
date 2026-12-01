package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"strconv"
	"strings"

	"example.test/rc-client-go-verification-runner/chaindiscover"
)

func GenerateGoCases(manifest *CaseManifest) ([]byte, error) {
	const metaPkg = "k8s.io/apimachinery/pkg/apis/meta/v1"
	resolved := make([]ResolvedCase, 0, len(manifest.Cases))
	for _, c := range manifest.Cases {
		var getterArgs []chaindiscover.ArgBinding
		if c.Scope == "namespaced" {
			getterArgs = []chaindiscover.ArgBinding{{Kind: "fixtureNamespace", Expr: c.Namespace, Role: "namespace", Type: "string"}}
		}
		termArgs := []TerminalArg{{Kind: "context"}}
		if c.MethodName == "List" {
			termArgs = append(termArgs, TerminalArg{Kind: "emptyComposite", TypeRef: NamedTypeRef{PkgPath: metaPkg, PkgName: "metav1", TypeName: "ListOptions"}})
		} else {
			termArgs = append(termArgs, TerminalArg{Kind: "fixtureName"}, TerminalArg{Kind: "emptyComposite", TypeRef: NamedTypeRef{PkgPath: metaPkg, PkgName: "metav1", TypeName: "GetOptions"}})
		}
		resolved = append(resolved, ResolvedCase{
			Spec: c,
			Chain: &chaindiscover.ChainPlan{
				Steps: []chaindiscover.Step{
					{Kind: "constructor", PkgPath: "k8s.io/client-go/kubernetes", PkgName: "kubernetes", FuncName: "NewForConfig", Args: []chaindiscover.ArgBinding{{Kind: "seed", Expr: "config"}}, ReturnsErr: true},
					{Kind: "method", FuncName: "CoreV1"},
					{Kind: "method", FuncName: c.Getter, Args: getterArgs},
				},
			},
			TerminalArgs: termArgs,
		})
	}
	return GenerateGoCasesFromPlan(&ResolvedPlan{
		Manifest: manifest,
		SeedType: NamedTypeRef{PkgPath: "k8s.io/client-go/rest", PkgName: "rest", TypeName: "Config"},
		Cases:    resolved,
	})
}

func GenerateGoCasesFromPlan(plan *ResolvedPlan) ([]byte, error) {
	if plan.SeedType.PkgPath == "" || plan.SeedType.TypeName == "" {
		return nil, fmt.Errorf("missing resolved seed type in plan")
	}
	im := chaindiscover.NewImportManager("example.test/rc-client-go-verification-runner/invoke")
	im.Qualifier("context", "context")
	seedQual := im.Qualifier(plan.SeedType.PkgPath, plan.SeedType.PkgName)
	seedParamType := fmt.Sprintf("*%s.%s", seedQual, plan.SeedType.TypeName)

	var casesBuf bytes.Buffer
	for _, rc := range plan.Cases {
		c := rc.Spec
		if rc.Chain == nil || len(rc.Chain.Steps) == 0 {
			return nil, fmt.Errorf("missing discovered construction chain for %s", c.RuleID)
		}
		casesBuf.WriteString(fmt.Sprintf("\t%s: func(ctx context.Context, config %s) (string, error, bool, error) {\n", strconv.Quote(c.RuleID), seedParamType))
		var curVar string
		for idx, step := range rc.Chain.Steps {
			var args []string
			for _, a := range step.Args {
				if a.Kind == "fixtureNamespace" {
					args = append(args, strconv.Quote(a.Expr))
				} else {
					args = append(args, a.Expr)
				}
			}
			nextVar := fmt.Sprintf("c%d", idx)
			var callExpr string
			if step.Kind == "constructor" {
				qual := im.Qualifier(step.PkgPath, step.PkgName)
				if qual == "" {
					callExpr = fmt.Sprintf("%s(%s)", step.FuncName, strings.Join(args, ", "))
				} else {
					callExpr = fmt.Sprintf("%s.%s(%s)", qual, step.FuncName, strings.Join(args, ", "))
				}
			} else {
				callExpr = fmt.Sprintf("%s.%s(%s)", curVar, step.FuncName, strings.Join(args, ", "))
			}

			if step.ReturnsErr {
				casesBuf.WriteString(fmt.Sprintf("\t\t%s, err := %s\n", nextVar, callExpr))
				casesBuf.WriteString(fmt.Sprintf("\t\tif err != nil {\n\t\t\treturn %s, err, false, nil\n\t\t}\n", strconv.Quote(c.SDKMethod)))
			} else {
				casesBuf.WriteString(fmt.Sprintf("\t\t%s := %s\n", nextVar, callExpr))
			}
			curVar = nextVar
		}

		termCallArgs := make([]string, 0, len(rc.TerminalArgs))
		for _, ta := range rc.TerminalArgs {
			switch ta.Kind {
			case "context":
				termCallArgs = append(termCallArgs, "ctx")
			case "fixtureName":
				termCallArgs = append(termCallArgs, strconv.Quote(c.FixtureName))
			case "emptyComposite":
				qual := im.Qualifier(ta.TypeRef.PkgPath, ta.TypeRef.PkgName)
				termCallArgs = append(termCallArgs, fmt.Sprintf("%s.%s{}", qual, ta.TypeRef.TypeName))
			default:
				return nil, fmt.Errorf("unsupported terminal arg kind %q on %s", ta.Kind, c.RuleID)
			}
		}

		casesBuf.WriteString(fmt.Sprintf("\t\tres, err := %s.%s(%s)\n", curVar, c.MethodName, strings.Join(termCallArgs, ", ")))
		if c.MethodName == "List" {
			casesBuf.WriteString(fmt.Sprintf("\t\treturn %s, nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err\n", strconv.Quote(c.SDKMethod)))
		} else {
			if c.Scope == "namespaced" {
				casesBuf.WriteString(fmt.Sprintf("\t\treturn %s, nil, err == nil && res != nil && res.Name == %s && res.Namespace == %s, err\n", strconv.Quote(c.SDKMethod), strconv.Quote(c.FixtureName), strconv.Quote(c.Namespace)))
			} else {
				casesBuf.WriteString(fmt.Sprintf("\t\treturn %s, nil, err == nil && res != nil && res.Name == %s, err\n", strconv.Quote(c.SDKMethod), strconv.Quote(c.FixtureName)))
			}
		}
		casesBuf.WriteString("\t},\n")
	}

	var buf bytes.Buffer
	buf.WriteString("// Code generated from mapping, provenance, and discovered typed chains. DO NOT EDIT.\n")
	buf.WriteString("package main\n\n")
	buf.WriteString(chaindiscover.FormatImports(im.Imports()))
	buf.WriteString("\n\n")
	buf.WriteString(fmt.Sprintf("type generatedCase func(ctx context.Context, config %s) (sdkMethod string, constructionErr error, responseVerified bool, err error)\n\n", seedParamType))
	buf.WriteString("var generatedCases = map[string]generatedCase{\n")
	buf.Write(casesBuf.Bytes())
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
