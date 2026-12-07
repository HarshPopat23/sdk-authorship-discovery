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

func GenerateGoCasesFromPlan(plan *ResolvedPlan) ([]byte, error) {
	if plan.SeedType.PkgPath == "" || plan.SeedType.TypeName == "" {
		return nil, fmt.Errorf("missing resolved seed type in plan")
	}
	im := chaindiscover.NewImportManager("example.test/rc-client-go-verification-runner/invoke")
	im.Qualifier("context", "context")
	seedQual := im.Qualifier(plan.SeedType.PkgPath, plan.SeedType.PkgName)
	seedParamType := fmt.Sprintf("*%s.%s", seedQual, plan.SeedType.TypeName)

	usesStrPtr := false
	var casesBuf bytes.Buffer
	for _, rc := range plan.Cases {
		c := rc.Spec
		if rc.Chain == nil || len(rc.Chain.Steps) == 0 {
			return nil, fmt.Errorf("missing discovered construction chain for %s", c.RuleID)
		}
		casesBuf.WriteString(fmt.Sprintf("\t%s: func(ctx context.Context, config %s) (string, error, bool, error) {\n", strconv.Quote(c.RuleID), seedParamType))
		var curVar string
		errDeclared := false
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
				errDeclared = true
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
			case "objectPtr":
				qual := im.Qualifier(ta.TypeRef.PkgPath, ta.TypeRef.PkgName)
				nameVal := strconv.Quote(c.FixtureName)
				if ta.NamePtr {
					usesStrPtr = true
					nameVal = fmt.Sprintf("rcStrPtr(%s)", nameVal)
				}
				nsPart := ""
				if c.Scope == "namespaced" && ta.HasNamespace && c.Namespace != "" {
					nsVal := strconv.Quote(c.Namespace)
					if ta.NamespacePtr {
						usesStrPtr = true
						nsVal = fmt.Sprintf("rcStrPtr(%s)", nsVal)
					}
					nsPart = fmt.Sprintf(", Namespace: %s", nsVal)
				}
				if ta.NameDirect {
					termCallArgs = append(termCallArgs, fmt.Sprintf("&%s.%s{Name: %s%s}", qual, ta.TypeRef.TypeName, nameVal, nsPart))
				} else if ta.NameField != "" {
					metaQual := im.Qualifier(ta.NameFieldRef.PkgPath, ta.NameFieldRef.PkgName)
					amp := ""
					if ta.NameFieldPtr {
						amp = "&"
					}
					termCallArgs = append(termCallArgs, fmt.Sprintf("&%s.%s{%s: %s%s.%s{Name: %s%s}}", qual, ta.TypeRef.TypeName, ta.NameField, amp, metaQual, ta.NameFieldRef.TypeName, nameVal, nsPart))
				} else {
					termCallArgs = append(termCallArgs, fmt.Sprintf("&%s.%s{}", qual, ta.TypeRef.TypeName))
				}
			case "patchType":
				qual := im.Qualifier(ta.TypeRef.PkgPath, ta.TypeRef.PkgName)
				termCallArgs = append(termCallArgs, fmt.Sprintf(`%s.%s("application/merge-patch+json")`, qual, ta.TypeRef.TypeName))
			case "byteSlice":
				termCallArgs = append(termCallArgs, `[]byte("{}")`)
			default:
				return nil, fmt.Errorf("unsupported terminal arg kind %q on %s", ta.Kind, c.RuleID)
			}
		}

		if rc.ReturnsErrOnly {
			assign := ":="
			if errDeclared {
				assign = "="
			}
			casesBuf.WriteString(fmt.Sprintf("\t\terr %s %s.%s(%s)\n", assign, curVar, c.MethodName, strings.Join(termCallArgs, ", ")))
			casesBuf.WriteString(fmt.Sprintf("\t\treturn %s, nil, err == nil, err\n", strconv.Quote(c.SDKMethod)))
		} else {
			casesBuf.WriteString(fmt.Sprintf("\t\tres, err := %s.%s(%s)\n", curVar, c.MethodName, strings.Join(termCallArgs, ", ")))
			if rc.ResponseHasItems {
				casesBuf.WriteString(fmt.Sprintf("\t\treturn %s, nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err\n", strconv.Quote(c.SDKMethod)))
			} else if rc.ResponseHasName && rc.ResponseHasNamespace && c.Scope == "namespaced" {
				casesBuf.WriteString(fmt.Sprintf("\t\treturn %s, nil, err == nil && res != nil && res.Name == %s && res.Namespace == %s, err\n", strconv.Quote(c.SDKMethod), strconv.Quote(c.FixtureName), strconv.Quote(c.Namespace)))
			} else if rc.ResponseHasName {
				casesBuf.WriteString(fmt.Sprintf("\t\treturn %s, nil, err == nil && res != nil && res.Name == %s, err\n", strconv.Quote(c.SDKMethod), strconv.Quote(c.FixtureName)))
			} else {
				casesBuf.WriteString(fmt.Sprintf("\t\treturn %s, nil, err == nil && res != nil, err\n", strconv.Quote(c.SDKMethod)))
			}
		}
		casesBuf.WriteString("\t},\n")
	}

	var buf bytes.Buffer
	buf.WriteString("// Code generated from mapping, provenance, and discovered typed chains. DO NOT EDIT.\n")
	buf.WriteString("package main\n\n")
	buf.WriteString(chaindiscover.FormatImports(im.Imports()))
	buf.WriteString("\n\n")
	if usesStrPtr {
		buf.WriteString("func rcStrPtr(s string) *string { return &s }\n\n")
	}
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
