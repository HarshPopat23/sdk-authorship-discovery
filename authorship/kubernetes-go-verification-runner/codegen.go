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

type structLiteralNode struct {
	typeRef  NamedTypeRef
	isPtr    bool
	order    []string
	children map[string]*structLiteralNode
	leafExpr string
}

func newStructLiteralNode(ref NamedTypeRef, isPtr bool) *structLiteralNode {
	return &structLiteralNode{
		typeRef:  ref,
		isPtr:    isPtr,
		children: map[string]*structLiteralNode{},
	}
}

func insertFieldBinding(root *structLiteralNode, im *chaindiscover.ImportManager, fb FieldBinding, usesPtr *bool) {
	cur := root
	for idx, seg := range fb.Path {
		if idx == len(fb.Path)-1 {
			valExpr := strconv.Quote(fb.LiteralValue)
			if fb.TargetRef.TypeName != "" {
				qual := im.Qualifier(fb.TargetRef.PkgPath, fb.TargetRef.PkgName)
				valExpr = fmt.Sprintf("%s.%s(%s)", qual, fb.TargetRef.TypeName, valExpr)
			}
			if fb.TargetIsPtr {
				*usesPtr = true
				valExpr = fmt.Sprintf("rcPtr(%s)", valExpr)
			}
			if _, exists := cur.children[seg.FieldName]; !exists {
				cur.order = append(cur.order, seg.FieldName)
			}
			cur.children[seg.FieldName] = &structLiteralNode{leafExpr: valExpr}
			return
		}
		child, exists := cur.children[seg.FieldName]
		if !exists {
			cur.order = append(cur.order, seg.FieldName)
			child = newStructLiteralNode(seg.TypeRef, seg.IsPtr)
			cur.children[seg.FieldName] = child
		}
		cur = child
	}
}

func renderStructLiteral(node *structLiteralNode, im *chaindiscover.ImportManager) string {
	if node.leafExpr != "" {
		return node.leafExpr
	}
	qual := im.Qualifier(node.typeRef.PkgPath, node.typeRef.PkgName)
	prefix := ""
	if node.isPtr {
		prefix = "&"
	}
	if len(node.order) == 0 {
		return fmt.Sprintf("%s%s.%s{}", prefix, qual, node.typeRef.TypeName)
	}
	parts := make([]string, 0, len(node.order))
	for _, fname := range node.order {
		parts = append(parts, fmt.Sprintf("%s: %s", fname, renderStructLiteral(node.children[fname], im)))
	}
	return fmt.Sprintf("%s%s.%s{%s}", prefix, qual, node.typeRef.TypeName, strings.Join(parts, ", "))
}

func renderResponseCheckExpr(ra ResponseAssertion) string {
	pathExpr := "res." + strings.Join(ra.FieldPath, ".")
	switch ra.Kind {
	case "sliceLenEqZero":
		return fmt.Sprintf("%s != nil && len(%s) == 0", pathExpr, pathExpr)
	case "fieldEquals":
		if ra.TargetIsPtr {
			return fmt.Sprintf("%s != nil && *%s == %s", pathExpr, pathExpr, strconv.Quote(ra.Expected))
		}
		return fmt.Sprintf("%s == %s", pathExpr, strconv.Quote(ra.Expected))
	default:
		return "true"
	}
}

func GenerateGoCasesFromPlan(plan *ResolvedPlan) ([]byte, error) {
	if plan.SeedType.PkgPath == "" || plan.SeedType.TypeName == "" {
		return nil, fmt.Errorf("missing resolved seed type in plan")
	}
	im := chaindiscover.NewImportManager("example.test/rc-client-go-verification-runner/invoke")
	im.Qualifier("context", "context")
	seedQual := im.Qualifier(plan.SeedType.PkgPath, plan.SeedType.PkgName)
	seedParamType := fmt.Sprintf("*%s.%s", seedQual, plan.SeedType.TypeName)

	usesPtr := false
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
				if a.Kind == "stringLiteral" {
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
			case "literalString":
				termCallArgs = append(termCallArgs, strconv.Quote(ta.LiteralValue))
			case "emptyComposite":
				qual := im.Qualifier(ta.TypeRef.PkgPath, ta.TypeRef.PkgName)
				termCallArgs = append(termCallArgs, fmt.Sprintf("%s.%s{}", qual, ta.TypeRef.TypeName))
			case "structPtr":
				root := newStructLiteralNode(ta.TypeRef, true)
				for _, fb := range ta.FieldBindings {
					insertFieldBinding(root, im, fb, &usesPtr)
				}
				termCallArgs = append(termCallArgs, renderStructLiteral(root, im))
			case "patchType":
				qual := im.Qualifier(ta.TypeRef.PkgPath, ta.TypeRef.PkgName)
				termCallArgs = append(termCallArgs, fmt.Sprintf("%s.%s(%s)", qual, ta.TypeRef.TypeName, strconv.Quote(ta.LiteralValue)))
			case "byteSlice":
				termCallArgs = append(termCallArgs, fmt.Sprintf("[]byte(%s)", strconv.Quote(ta.LiteralValue)))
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
			checks := []string{"err == nil", "res != nil"}
			for _, ra := range rc.ResponseChecks {
				checks = append(checks, renderResponseCheckExpr(ra))
			}
			casesBuf.WriteString(fmt.Sprintf("\t\treturn %s, nil, %s, err\n", strconv.Quote(c.SDKMethod), strings.Join(checks, " && ")))
		}
		casesBuf.WriteString("\t},\n")
	}

	var buf bytes.Buffer
	buf.WriteString("// Code generated from mapping, provenance, and discovered typed chains. DO NOT EDIT.\n")
	buf.WriteString("package main\n\n")
	buf.WriteString(chaindiscover.FormatImports(im.Imports()))
	buf.WriteString("\n\n")
	if usesPtr {
		buf.WriteString("func rcPtr[T any](v T) *T { return &v }\n\n")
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
