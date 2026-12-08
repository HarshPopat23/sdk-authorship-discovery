package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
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

func TestFindKubernetesIdentityCarrier(t *testing.T) {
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
		c := findKubernetesIdentityCarrier(st)
		if c.Direct || c.FieldName != "MetaPtr" || !c.HasNamespace || !c.Embedded {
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
		c := findKubernetesIdentityCarrier(st)
		if c.Direct || c.FieldName != "" || c.HasNamespace {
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
		c := findKubernetesIdentityCarrier(st)
		if c.FieldName != "" || c.Direct {
			t.Fatalf("expected empty carrier on ambiguous nested Name carriers, got %+v", c)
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
		c := findKubernetesIdentityCarrier(st)
		if c.FieldName != "" || c.Direct {
			t.Fatalf("expected empty carrier when multiple embedded carriers qualify, got %+v", c)
		}
	})
}

func TestGenericFieldBindingNegativeCases(t *testing.T) {
	src := `package synthetic
type EmbeddedA struct { Tenant string }
type EmbeddedB struct { Tenant string }
type DualPromoted struct {
	EmbeddedA
	EmbeddedB
}
type UnexportedHolder struct {
	secret string
}
type CycleNode struct {
	Next *CycleNode
	Name string
}
type BadTypes struct {
	Count int
	Any   any
}
`
	t.Run("missing_field", func(t *testing.T) {
		st := parseSyntheticStruct(t, src, "BadTypes")
		_, err := ResolveStructFieldBindings(st, []FieldBindingSpec{{Path: []string{"Missing"}, Value: "x"}})
		if err == nil || !strings.Contains(err.Error(), "missing field") {
			t.Fatalf("expected missing field error, got %v", err)
		}
	})

	t.Run("unexported_field", func(t *testing.T) {
		st := parseSyntheticStruct(t, src, "UnexportedHolder")
		_, err := ResolveStructFieldBindings(st, []FieldBindingSpec{{Path: []string{"secret"}, Value: "x"}})
		if err == nil || !strings.Contains(err.Error(), "unexported") {
			t.Fatalf("expected unexported error, got %v", err)
		}
	})

	t.Run("ambiguous_promoted_selector", func(t *testing.T) {
		st := parseSyntheticStruct(t, src, "DualPromoted")
		_, err := ResolveStructFieldBindings(st, []FieldBindingSpec{{Path: []string{"Tenant"}, Value: "acme"}})
		if err == nil || !strings.Contains(err.Error(), "ambiguous promoted selector") {
			t.Fatalf("expected ambiguous promoted selector error, got %v", err)
		}
	})

	t.Run("conflicting_assignments", func(t *testing.T) {
		st := parseSyntheticStruct(t, src, "CycleNode")
		_, err := ResolveStructFieldBindings(st, []FieldBindingSpec{
			{Path: []string{"Name"}, Value: "a"},
			{Path: []string{"Name"}, Value: "b"},
		})
		if err == nil || !strings.Contains(err.Error(), "conflicting assignments") {
			t.Fatalf("expected conflicting assignments error, got %v", err)
		}
	})

	t.Run("unsupported_target_type", func(t *testing.T) {
		st := parseSyntheticStruct(t, src, "BadTypes")
		if _, err := ResolveStructFieldBindings(st, []FieldBindingSpec{{Path: []string{"Count"}, Value: "1"}}); err == nil {
			t.Fatal("expected unsupported target type for int")
		}
		if _, err := ResolveStructFieldBindings(st, []FieldBindingSpec{{Path: []string{"Any"}, Value: "1"}}); err == nil {
			t.Fatal("expected unsupported target type for interface/any")
		}
	})

	t.Run("max_depth_exhaustion", func(t *testing.T) {
		st := parseSyntheticStruct(t, src, "CycleNode")
		_, err := ResolveStructFieldBindings(st, []FieldBindingSpec{{
			Path:  []string{"Next", "Next", "Next", "Next", "Next", "Next", "Name"},
			Value: "deep",
		}})
		if err == nil || !strings.Contains(err.Error(), "max depth") {
			t.Fatalf("expected max depth error, got %v", err)
		}
	})

	t.Run("invalid_response_assertion_type", func(t *testing.T) {
		st := parseSyntheticStruct(t, src, "BadTypes")
		if _, err := ResolveResponseAssertions(st, []ResponseAssertionSpec{{Kind: "fieldEquals", FieldPath: []string{"Count"}, Expected: "1"}}); err == nil {
			t.Fatal("expected error for non-string response assertion")
		}
	})
}
