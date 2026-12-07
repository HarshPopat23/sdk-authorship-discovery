package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"example.test/rc-client-go-verification-runner/chaindiscover"
)

func parseSyntheticStruct(t *testing.T, src, structName string) *types.Struct {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "synthetic.go", src, 0)
	if err != nil {
		t.Fatalf("parse synthetic: %v", err)
	}
	conf := types.Config{Importer: importer.Default()}
	pkg, err := conf.Check("example.com/synthetic", fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatalf("typecheck synthetic: %v", err)
	}
	obj := pkg.Scope().Lookup(structName)
	if obj == nil {
		t.Fatalf("missing type %s", structName)
	}
	st, ok := obj.Type().Underlying().(*types.Struct)
	if !ok {
		t.Fatalf("%s is not a struct", structName)
	}
	return st
}

func TestFindIdentityCarrierSynthetic(t *testing.T) {
	t.Run("pointer_string_and_nested_pointer_meta", func(t *testing.T) {
		src := `package synthetic
type MetaPtr struct {
	Name      *string
	Namespace *string
}
type WidgetPatch struct {
	*MetaPtr
}
`
		st := parseSyntheticStruct(t, src, "WidgetPatch")
		c := findIdentityCarrier(st)
		if c.NameDirect || c.FieldName != "MetaPtr" || !c.FieldPtr || !c.NamePtr || !c.HasNamespace || !c.NamespacePtr {
			t.Fatalf("unexpected carrier: %+v", c)
		}
	})

	t.Run("unexported_fields_ignored", func(t *testing.T) {
		src := `package synthetic
type Hidden struct {
	name      string
	namespace string
}
`
		st := parseSyntheticStruct(t, src, "Hidden")
		c := findIdentityCarrier(st)
		if c.NameDirect || c.FieldName != "" || c.HasNamespace {
			t.Fatalf("expected empty carrier for unexported fields, got %+v", c)
		}
	})

	t.Run("ambiguous_nested_carriers_rejected", func(t *testing.T) {
		src := `package synthetic
type MetaA struct { Name string }
type MetaB struct { Name string }
type Ambiguous struct {
	Primary   MetaA
	Secondary MetaB
}
`
		st := parseSyntheticStruct(t, src, "Ambiguous")
		c := findIdentityCarrier(st)
		if c.FieldName != "" || c.NameDirect {
			t.Fatalf("expected empty carrier on ambiguous nested Name carriers, got %+v", c)
		}
	})

	t.Run("recursive_embedded_cycle_guarded", func(t *testing.T) {
		src := `package synthetic
type Node struct {
	*Node
	Label string
}
`
		st := parseSyntheticStruct(t, src, "Node")
		if hasStringField(st, "Name") {
			t.Fatal("expected false for missing Name on recursive Node")
		}
	})

	t.Run("multiple_equally_eligible_embedded_carriers_rejected", func(t *testing.T) {
		src := `package synthetic
type EmbeddedA struct { Name string }
type EmbeddedB struct { Name string }
type DualEmbedded struct {
	EmbeddedA
	EmbeddedB
}
`
		st := parseSyntheticStruct(t, src, "DualEmbedded")
		c := findIdentityCarrier(st)
		if c.FieldName != "" || c.NameDirect {
			t.Fatalf("expected empty carrier when multiple embedded carriers qualify, got %+v", c)
		}
	})

	t.Run("compiled_synthetic_codegen_unrelated_package", func(t *testing.T) {
		plan := &ResolvedPlan{
			SeedType: NamedTypeRef{PkgPath: "example.com/acme/widgets", PkgName: "widgets", TypeName: "ClientConfig"},
			Cases: []ResolvedCase{{
				Spec: CaseSpec{
					RuleID:      "widgets-apply",
					SDKMethod:   "example.com/acme/widgets.WidgetClient.Apply",
					MethodName:  "Apply",
					Scope:       "namespaced",
					Namespace:   "demo",
					FixtureName: "fixture-item",
				},
				Chain: &chaindiscover.ChainPlan{
					Steps: []chaindiscover.Step{{
						Kind:     "constructor",
						PkgPath:  "example.com/acme/widgets",
						PkgName:  "widgets",
						FuncName: "NewClient",
						Args:     []chaindiscover.ArgBinding{{Kind: "seed", Expr: "config"}},
					}},
				},
				TerminalArgs: []TerminalArg{
					{Kind: "context"},
					{
						Kind:         "objectPtr",
						TypeRef:      NamedTypeRef{PkgPath: "example.com/acme/widgets", PkgName: "widgets", TypeName: "WidgetPatch"},
						NamePtr:      true,
						HasNamespace: true,
						NamespacePtr: true,
						NameField:    "Meta",
						NameFieldPtr: true,
						NameFieldRef: NamedTypeRef{PkgPath: "example.com/acme/widgets", PkgName: "widgets", TypeName: "WidgetMeta"},
					},
				},
				ResponseHasName:      true,
				ResponseHasNamespace: true,
			}},
		}
		src, err := GenerateGoCasesFromPlan(plan)
		if err != nil {
			t.Fatalf("GenerateGoCasesFromPlan failed: %v", err)
		}
		fset := token.NewFileSet()
		if _, err := parser.ParseFile(fset, "generated_cases.go", src, 0); err != nil {
			t.Fatalf("generated code failed Go parse: %v\n%s", err, string(src))
		}
	})
}
