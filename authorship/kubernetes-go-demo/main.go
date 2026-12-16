// An isolated consumer for a compact, experimental subset of SDK mapping rules.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"golang.org/x/tools/go/packages"
	"gopkg.in/yaml.v3"
)

type TypeRef struct {
	Package string `yaml:"package"`
	Name    string `yaml:"name"`
	Pointer bool   `yaml:"pointer,omitempty"`
}
type Argument struct {
	Position int      `yaml:"position"`
	Kind     string   `yaml:"kind"`
	Type     *TypeRef `yaml:"type,omitempty"`
	Fields   []string `yaml:"fields,omitempty"`
}
type Method struct {
	Receiver        TypeRef    `yaml:"receiver"`
	Name            string     `yaml:"name"`
	ReceiverSurface string     `yaml:"receiverSurface,omitempty"`
	Root            bool       `yaml:"root,omitempty"`
	ArgumentCount   int        `yaml:"argumentCount"`
	Arguments       []Argument `yaml:"arguments,omitempty"`
}
type Match struct {
	Method Method `yaml:"method"`
}
type Produces struct {
	Surface string `yaml:"surface"`
}
type Write struct {
	Target string `yaml:"target"`
	Value  any    `yaml:"value"`
}
type Condition struct {
	Writes []Write `yaml:"writes"`
}
type Rule struct {
	ID        string     `yaml:"id"`
	Match     Match      `yaml:"match"`
	Produces  *Produces  `yaml:"produces,omitempty"`
	Condition *Condition `yaml:"condition,omitempty"`
}
type Mapping struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Metadata   struct {
		Name    string `yaml:"name"`
		Version string `yaml:"version"`
	} `yaml:"metadata"`
	SDK struct {
		Ecosystem string `yaml:"ecosystem"`
		Package   string `yaml:"package"`
		Language  string `yaml:"language"`
	} `yaml:"sdk"`
	Extension struct {
		ID string `yaml:"id"`
	} `yaml:"extension"`
	Rules []Rule `yaml:"rules"`
}

// Exact tested SDK coordinate belongs to the local validation selection, not a second dependency lock.
const validatedVersion = "v0.36.2"

func readMapping(path string) (Mapping, []byte, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return Mapping{}, nil, e
	}
	var m Mapping
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if e = d.Decode(&m); e != nil {
		return m, nil, e
	}
	var extra any
	if e = d.Decode(&extra); e != io.EOF {
		return m, nil, fmt.Errorf("expected one mapping document")
	}
	return m, b, validateMapping(m)
}
func validateMapping(m Mapping) error {
	if m.APIVersion != "runtimeconditions.io/sdk-mapping/v1alpha1" || m.Kind != "RuntimeConditionsSDKMapping" || m.Metadata.Name == "" || m.Metadata.Version == "" || m.SDK.Ecosystem != "go" || m.SDK.Language != "go" || m.SDK.Package == "" || m.Extension.ID == "" {
		return fmt.Errorf("invalid mapping metadata")
	}
	ids, surfaces, selectors := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, r := range m.Rules {
		x := r.Match.Method
		if r.ID == "" || ids[r.ID] || x.Receiver.Package == "" || x.Receiver.Name == "" || x.Name == "" || x.ArgumentCount < 0 {
			return fmt.Errorf("invalid or duplicate rule %q", r.ID)
		}
		ids[r.ID] = true
		if (r.Produces == nil) == (r.Condition == nil) {
			return fmt.Errorf("rule %s needs exactly one output", r.ID)
		}
		if x.Root {
			if x.ReceiverSurface != "" || r.Produces == nil {
				return fmt.Errorf("invalid root %s", r.ID)
			}
		} else if x.ReceiverSurface == "" {
			return fmt.Errorf("missing receiver surface %s", r.ID)
		}
		key := fmt.Sprintf("%v/%s/%s", x.Receiver, x.Name, x.ReceiverSurface)
		if selectors[key] {
			return fmt.Errorf("ambiguous selector %s", r.ID)
		}
		selectors[key] = true
		seen := map[int]bool{}
		for _, a := range x.Arguments {
			if a.Position < 0 || a.Position >= x.ArgumentCount || seen[a.Position] {
				return fmt.Errorf("invalid argument position %s", r.ID)
			}
			seen[a.Position] = true
			switch a.Kind {
			case "nonEmptyString":
				if a.Type != nil || len(a.Fields) != 0 {
					return fmt.Errorf("unexpected argument type or fields")
				}
			case "emptyComposite":
				if a.Type == nil || a.Type.Name == "" || a.Type.Package == "" || len(a.Fields) != 0 {
					return fmt.Errorf("missing argument type or unexpected fields")
				}
			case "emptyOrFalseBoolFields", "emptyOrOverriddenBoolFields":
				if a.Type == nil || a.Type.Name == "" || a.Type.Package == "" || len(a.Fields) == 0 {
					return fmt.Errorf("missing argument type or fields")
				}
				seenFields := map[string]bool{}
				for _, fname := range a.Fields {
					if !token.IsIdentifier(fname) || !token.IsExported(fname) || seenFields[fname] {
						return fmt.Errorf("invalid or duplicate argument field %q", fname)
					}
					seenFields[fname] = true
				}
			default:
				return fmt.Errorf("unsupported argument constraint %q", a.Kind)
			}
		}
		if r.Produces != nil {
			s := r.Produces.Surface
			if s == "" || surfaces[s] {
				return fmt.Errorf("invalid produced surface %s", r.ID)
			}
			surfaces[s] = true
		}
		if r.Condition != nil {
			if _, e := applyWrites(r.Condition.Writes); e != nil {
				return fmt.Errorf("%s: %w", r.ID, e)
			}
		}
	}
	surfaceParent := map[string]string{}
	for _, r := range m.Rules {
		if r.Produces != nil {
			surfaceParent[r.Produces.Surface] = r.Match.Method.ReceiverSurface
		}
		if s := r.Match.Method.ReceiverSurface; s != "" && !surfaces[s] {
			return fmt.Errorf("unknown surface %s", s)
		}
	}
	for surf := range surfaceParent {
		seen := map[string]bool{}
		cur := surf
		for cur != "" {
			if seen[cur] {
				return fmt.Errorf("cyclic receiver surface %s", cur)
			}
			seen[cur] = true
			cur = surfaceParent[cur]
		}
	}
	return nil
}

// Only the constant-write subset needed by this pilot; extension validity is checked by verify.py.
func applyWrites(writes []Write) (map[string]any, error) {
	out := map[string]any{}
	iface := map[string]any{}
	seen := map[string]bool{}
	var ops []any
	for _, w := range writes {
		switch w.Target {
		case "kind", "interface.type":
			v, ok := w.Value.(string)
			if !ok || v == "" || seen[w.Target] {
				return nil, fmt.Errorf("invalid scalar write %s", w.Target)
			}
			seen[w.Target] = true
			if w.Target == "kind" {
				out["kind"] = v
			} else {
				iface["type"] = v
			}
		case "interface.operations[]":
			v, ok := w.Value.(map[string]any)
			if !ok || len(v) == 0 {
				return nil, fmt.Errorf("expected operation object")
			}
			ops = append(ops, v)
		default:
			return nil, fmt.Errorf("unsupported write target %s", w.Target)
		}
	}
	if !seen["kind"] || !seen["interface.type"] || len(ops) == 0 {
		return nil, fmt.Errorf("incomplete condition writes")
	}
	iface["operations"] = ops
	out["interface"] = iface
	return out, nil
}
func matchesType(t types.Type, r TypeRef) bool {
	if r.Pointer {
		p, ok := t.(*types.Pointer)
		if !ok {
			return false
		}
		t = p.Elem()
	} else if _, ok := t.(*types.Pointer); ok {
		return false
	}
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == r.Package && n.Obj().Name() == r.Name
}

type Step struct {
	Rule      string `json:"rule"`
	Selection string `json:"selection"`
	Origin    string `json:"origin,omitempty"`
	Surface   string `json:"surface,omitempty"`
}
type ArgumentCheck struct {
	Position int      `json:"position"`
	Kind     string   `json:"kind"`
	Type     *TypeRef `json:"type,omitempty"`
	Origin   string   `json:"origin,omitempty"`
	Passed   bool     `json:"passed"`
}
type Call struct {
	Position  string          `json:"position"`
	Rule      string          `json:"rule"`
	Steps     []Step          `json:"steps"`
	Arguments []ArgumentCheck `json:"arguments,omitempty"`
	Condition map[string]any  `json:"condition"`
}
type Diagnostic struct {
	Position string `json:"position"`
	Rule     string `json:"rule"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
}
type evaluation struct {
	surface   string
	steps     []Step
	arguments []ArgumentCheck
	condition map[string]any
	rule      string
}

type boolState int

const (
	boolFalse boolState = iota
	boolTrue
	boolUnknown
)

type structSnapshot struct {
	typ           types.Type
	fields        map[string]boolState
	hasOtherField bool
}

func (s *structSnapshot) clone() *structSnapshot {
	if s == nil {
		return nil
	}
	cp := &structSnapshot{
		typ:           s.typ,
		fields:        make(map[string]boolState, len(s.fields)),
		hasOtherField: s.hasOtherField,
	}
	for k, v := range s.fields {
		cp.fields[k] = v
	}
	return cp
}

type valKind int

const (
	stateUnknown valKind = iota
	stateString
	stateReceiver
	stateStruct
)

type valState struct {
	kind      valKind
	strVal    string
	recv      *evaluation
	structVal *structSnapshot
	origin    string
	reason    string
}

type valueEnv map[types.Object]valState

func unwrapParens(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func evalStringExpr(e ast.Expr, info *types.Info, env valueEnv) (string, string, bool, string) {
	e = unwrapParens(e)
	if tv, ok := info.Types[e]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		s := constant.StringVal(tv.Value)
		if s == "" {
			return "", "const_or_literal", false, "empty string constant"
		}
		return s, "const_or_literal", true, ""
	}
	if id, ok := e.(*ast.Ident); ok {
		obj := info.ObjectOf(id)
		if obj != nil {
			if st, found := env[obj]; found {
				if st.kind == stateString {
					if st.strVal == "" {
						return "", st.origin, false, "empty string variable"
					}
					return st.strVal, st.origin, true, ""
				}
				return "", st.origin, false, st.reason
			}
		}
	}
	return "", "unknown", false, "non-constant or unknown string expression"
}

func evalStructExpr(e ast.Expr, info *types.Info, env valueEnv) (*structSnapshot, string, bool) {
	e = unwrapParens(e)
	if lit, ok := e.(*ast.CompositeLit); ok {
		snap := &structSnapshot{
			typ:    info.TypeOf(lit),
			fields: map[string]boolState{},
		}
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				snap.hasOtherField = true
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok {
				snap.hasOtherField = true
				continue
			}
			tv, hasType := info.Types[kv.Value]
			if hasType && tv.Value != nil && tv.Value.Kind() == constant.Bool {
				if constant.BoolVal(tv.Value) {
					snap.fields[key.Name] = boolTrue
				} else {
					snap.fields[key.Name] = boolFalse
				}
			} else {
				snap.fields[key.Name] = boolUnknown
			}
		}
		return snap, "literal", true
	}
	if id, ok := e.(*ast.Ident); ok {
		obj := info.ObjectOf(id)
		if obj != nil {
			if st, found := env[obj]; found && st.kind == stateStruct && st.structVal != nil {
				return st.structVal.clone(), st.origin, true
			}
		}
	}
	return nil, "unknown", false
}

func checkStructGuard(snap *structSnapshot, a Argument) (bool, string) {
	if snap == nil || !matchesType(snap.typ, *a.Type) {
		return false, "unexpected or unknown option type"
	}
	if snap.hasOtherField {
		return false, "unsupported non-empty option fields"
	}
	switch a.Kind {
	case "emptyComposite":
		if len(snap.fields) != 0 {
			return false, "expected empty composite literal"
		}
		return true, ""
	case "emptyOrFalseBoolFields":
		allowed := make(map[string]bool, len(a.Fields))
		for _, f := range a.Fields {
			allowed[f] = true
		}
		for fname, state := range snap.fields {
			if !allowed[fname] {
				return false, fmt.Sprintf("unsupported field %s", fname)
			}
			switch state {
			case boolTrue:
				return false, fmt.Sprintf("field %s is true", fname)
			case boolUnknown:
				return false, fmt.Sprintf("field %s is unknown", fname)
			}
		}
		return true, ""
	case "emptyOrOverriddenBoolFields":
		allowed := make(map[string]bool, len(a.Fields))
		for _, f := range a.Fields {
			allowed[f] = true
		}
		for fname := range snap.fields {
			if !allowed[fname] {
				return false, fmt.Sprintf("unsupported field %s", fname)
			}
		}
		return true, ""
	default:
		return false, fmt.Sprintf("unsupported guard %s", a.Kind)
	}
}

func evalExprState(e ast.Expr, info *types.Info, rules []Rule, env valueEnv) valState {
	e = unwrapParens(e)
	if s, origin, ok, reason := evalStringExpr(e, info, env); ok {
		return valState{kind: stateString, strVal: s, origin: origin}
	} else if tv, has := info.Types[e]; has && tv.Value != nil && tv.Value.Kind() == constant.String {
		return valState{kind: stateString, strVal: "", origin: origin, reason: reason}
	}
	if snap, origin, ok := evalStructExpr(e, info, env); ok {
		if origin == "local_var" {
			origin = "struct_copy"
		}
		return valState{kind: stateStruct, structVal: snap, origin: origin}
	}
	if call, ok := e.(*ast.CallExpr); ok {
		if v, matched, _ := evaluateCall(call, info, rules, env); matched && v.surface != "" {
			cp := v
			return valState{kind: stateReceiver, recv: &cp, origin: "direct_call"}
		}
	}
	if id, ok := e.(*ast.Ident); ok {
		if obj := info.ObjectOf(id); obj != nil {
			if prev, found := env[obj]; found {
				switch prev.kind {
				case stateReceiver:
					if prev.recv != nil {
						cp := *prev.recv
						return valState{kind: stateReceiver, recv: &cp, origin: "local_var"}
					}
				case stateStruct:
					return valState{kind: stateStruct, structVal: prev.structVal.clone(), origin: "struct_copy"}
				case stateString:
					return valState{kind: stateString, strVal: prev.strVal, origin: "local_var"}
				default:
					return valState{kind: stateUnknown, origin: "unknown", reason: prev.reason}
				}
			}
		}
	}
	return valState{kind: stateUnknown, origin: "unknown", reason: "unknown expression"}
}

func evaluateReceiver(expr ast.Expr, info *types.Info, rules []Rule, env valueEnv) (evaluation, string, bool, string) {
	expr = unwrapParens(expr)
	switch r := expr.(type) {
	case *ast.CallExpr:
		v, ok, reason := evaluateCall(r, info, rules, env)
		return v, "direct_call", ok, reason
	case *ast.Ident:
		obj := info.ObjectOf(r)
		if obj != nil {
			if st, found := env[obj]; found {
				if st.kind == stateReceiver && st.recv != nil {
					return *st.recv, "local_var", true, ""
				}
				return evaluation{}, "unknown", false, st.reason
			}
		}
		return evaluation{}, "unknown", false, "unknown receiver variable"
	default:
		return evaluation{}, "unknown", false, "unsupported receiver expression"
	}
}

func evaluateCall(call *ast.CallExpr, info *types.Info, rules []Rule, env valueEnv) (evaluation, bool, string) {
	s, ok := unwrapParens(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return evaluation{}, false, ""
	}
	sel := info.Selections[s]
	if sel == nil {
		return evaluation{}, false, ""
	}
	lastFailureReason := ""
	matchedRuleID := ""
	for _, r := range rules {
		x := r.Match.Method
		if sel.Obj().Name() != x.Name || !matchesType(sel.Recv(), x.Receiver) || len(call.Args) != x.ArgumentCount {
			continue
		}
		var steps []Step
		var prevArgs []ArgumentCheck
		if !x.Root {
			prev, recvOrigin, ok, reason := evaluateReceiver(s.X, info, rules, env)
			if !ok || prev.surface != x.ReceiverSurface {
				if r.Condition != nil && reason != "" {
					matchedRuleID = r.ID
					lastFailureReason = reason
				}
				continue
			}
			steps = make([]Step, len(prev.steps))
			copy(steps, prev.steps)
			if recvOrigin == "local_var" && len(steps) > 0 {
				steps[len(steps)-1].Origin = "local_var"
			}
			prevArgs = append(prevArgs, prev.arguments...)
		}
		good := true
		var checks []ArgumentCheck
		for _, a := range x.Arguments {
			arg := call.Args[a.Position]
			switch a.Kind {
			case "nonEmptyString":
				_, origin, ok, reason := evalStringExpr(arg, info, env)
				if !ok {
					good = false
					lastFailureReason = reason
					break
				}
				checks = append(checks, ArgumentCheck{Position: a.Position, Kind: a.Kind, Origin: origin, Passed: true})
			case "emptyComposite", "emptyOrFalseBoolFields", "emptyOrOverriddenBoolFields":
				snap, origin, ok := evalStructExpr(arg, info, env)
				if !ok {
					good = false
					lastFailureReason = "unknown option expression"
					break
				}
				okGuard, reason := checkStructGuard(snap, a)
				if !okGuard {
					good = false
					lastFailureReason = reason
					break
				}
				if a.Kind == "emptyOrOverriddenBoolFields" && len(snap.fields) > 0 {
					origin = "sdk_overridden_bool"
				}
				checks = append(checks, ArgumentCheck{Position: a.Position, Kind: a.Kind, Type: a.Type, Origin: origin, Passed: true})
			}
			if !good {
				break
			}
		}
		if !good {
			if matchedRuleID == "" {
				matchedRuleID = r.ID
			}
			continue
		}
		step := Step{Rule: r.ID, Selection: sel.Obj().(*types.Func).FullName(), Origin: "direct_call"}
		v := evaluation{rule: r.ID}
		if r.Produces != nil {
			v.surface = r.Produces.Surface
			step.Surface = v.surface
		} else {
			v.condition, _ = applyWrites(r.Condition.Writes)
		}
		v.steps = append(steps, step)
		v.arguments = append(prevArgs, checks...)
		return v, true, ""
	}
	if matchedRuleID != "" && lastFailureReason != "" {
		return evaluation{rule: matchedRuleID}, false, lastFailureReason
	}
	return evaluation{}, false, ""
}

func invalidateAddressEscapesAndClosures(node ast.Node, info *types.Info, env valueEnv) {
	if node == nil {
		return
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				if id, ok := unwrapParens(x.X).(*ast.Ident); ok {
					if obj := info.ObjectOf(id); obj != nil {
						if _, tracked := env[obj]; tracked {
							env[obj] = valState{kind: stateUnknown, origin: "unknown", reason: "address_taken"}
						}
					}
				}
			}
		case *ast.FuncLit:
			invalidateSubtree(x, info, env, "captured_in_closure")
			return false
		}
		return true
	})
}

func invalidateSubtree(node ast.Node, info *types.Info, env valueEnv, reason string) {
	if node == nil {
		return
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				invalidateExprTarget(l, info, env, reason)
			}
		case *ast.IncDecStmt:
			invalidateExprTarget(x.X, info, env, reason)
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				invalidateExprTarget(x.X, info, env, reason)
			}
		}
		return true
	})
}

func invalidateExprTarget(e ast.Expr, info *types.Info, env valueEnv, reason string) {
	e = unwrapParens(e)
	switch x := e.(type) {
	case *ast.Ident:
		if obj := info.ObjectOf(x); obj != nil {
			if _, tracked := env[obj]; tracked {
				env[obj] = valState{kind: stateUnknown, origin: "unknown", reason: reason}
			}
		}
	case *ast.SelectorExpr:
		invalidateExprTarget(x.X, info, env, reason)
	case *ast.IndexExpr:
		invalidateExprTarget(x.X, info, env, reason)
	case *ast.StarExpr:
		invalidateExprTarget(x.X, info, env, reason)
	}
}

func walkExpr(e ast.Expr, fset *token.FileSet, info *types.Info, rules []Rule, env valueEnv, out *[]Call, diags *[]Diagnostic) {
	if e == nil {
		return
	}
	switch x := unwrapParens(e).(type) {
	case *ast.CallExpr:
		if v, matched, reason := evaluateCall(x, info, rules, env); matched {
			if v.condition != nil {
				pos := fset.Position(x.Pos())
				*out = append(*out, Call{filepath.Base(pos.Filename) + ":" + strconv.Itoa(pos.Line), v.rule, v.steps, v.arguments, v.condition})
			}
			for _, arg := range x.Args {
				walkExpr(arg, fset, info, rules, env, out, diags)
			}
			return
		} else if v.rule != "" && reason != "" {
			pos := fset.Position(x.Pos())
			*diags = append(*diags, Diagnostic{
				Position: filepath.Base(pos.Filename) + ":" + strconv.Itoa(pos.Line),
				Rule:     v.rule,
				Status:   "rejected_by_guard",
				Reason:   reason,
			})
		}
		if sel, ok := unwrapParens(x.Fun).(*ast.SelectorExpr); ok {
			walkExpr(sel.X, fset, info, rules, env, out, diags)
		} else {
			walkExpr(x.Fun, fset, info, rules, env, out, diags)
		}
		for _, arg := range x.Args {
			if id, ok := unwrapParens(arg).(*ast.Ident); ok {
				if obj := info.ObjectOf(id); obj != nil {
					if st, tracked := env[obj]; tracked && st.kind == stateReceiver {
						env[obj] = valState{kind: stateUnknown, origin: "unknown", reason: "passed_to_unmapped_call"}
					}
				}
			}
			walkExpr(arg, fset, info, rules, env, out, diags)
		}
	case *ast.SelectorExpr:
		walkExpr(x.X, fset, info, rules, env, out, diags)
	case *ast.UnaryExpr:
		walkExpr(x.X, fset, info, rules, env, out, diags)
	case *ast.BinaryExpr:
		walkExpr(x.X, fset, info, rules, env, out, diags)
		walkExpr(x.Y, fset, info, rules, env, out, diags)
	case *ast.CompositeLit:
		for _, elt := range x.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				walkExpr(kv.Value, fset, info, rules, env, out, diags)
			} else {
				walkExpr(elt, fset, info, rules, env, out, diags)
			}
		}
	case *ast.TypeAssertExpr:
		walkExpr(x.X, fset, info, rules, env, out, diags)
	case *ast.IndexExpr:
		walkExpr(x.X, fset, info, rules, env, out, diags)
		walkExpr(x.Index, fset, info, rules, env, out, diags)
	}
}

func walkStmt(stmt ast.Stmt, fset *token.FileSet, info *types.Info, rules []Rule, env valueEnv, out *[]Call, diags *[]Diagnostic) {
	if stmt == nil {
		return
	}
	invalidateAddressEscapesAndClosures(stmt, info, env)
	switch s := stmt.(type) {
	case *ast.BlockStmt:
		for _, inner := range s.List {
			walkStmt(inner, fset, info, rules, env, out, diags)
		}
	case *ast.DeclStmt:
		gd, ok := s.Decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			return
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			if len(vs.Values) == len(vs.Names) {
				next := make([]valState, len(vs.Names))
				for i, rhs := range vs.Values {
					next[i] = evalExprState(rhs, info, rules, env)
					walkExpr(rhs, fset, info, rules, env, out, diags)
				}
				for i, name := range vs.Names {
					if obj := info.Defs[name]; obj != nil && name.Name != "_" {
						env[obj] = next[i]
					}
				}
			} else {
				for _, rhs := range vs.Values {
					walkExpr(rhs, fset, info, rules, env, out, diags)
				}
				for _, name := range vs.Names {
					if obj := info.Defs[name]; obj != nil && name.Name != "_" {
						env[obj] = valState{kind: stateUnknown, origin: "unknown", reason: "uninitialized_or_multi"}
					}
				}
			}
		}
	case *ast.AssignStmt:
		if len(s.Lhs) == 1 && len(s.Rhs) == 1 && s.Tok != token.ADD_ASSIGN && s.Tok != token.SUB_ASSIGN {
			rhs := s.Rhs[0]
			nextVal := evalExprState(rhs, info, rules, env)
			walkExpr(rhs, fset, info, rules, env, out, diags)
			switch lhs := unwrapParens(s.Lhs[0]).(type) {
			case *ast.Ident:
				if lhs.Name != "_" {
					if obj := info.ObjectOf(lhs); obj != nil {
						env[obj] = nextVal
					}
				}
			case *ast.SelectorExpr:
				if baseID, ok := unwrapParens(lhs.X).(*ast.Ident); ok {
					if obj := info.ObjectOf(baseID); obj != nil {
						if prev, found := env[obj]; found && prev.kind == stateStruct && prev.structVal != nil {
							cp := prev.structVal.clone()
							tv, has := info.Types[rhs]
							if has && tv.Value != nil && tv.Value.Kind() == constant.Bool {
								if constant.BoolVal(tv.Value) {
									cp.fields[lhs.Sel.Name] = boolTrue
								} else {
									cp.fields[lhs.Sel.Name] = boolFalse
								}
							} else {
								cp.fields[lhs.Sel.Name] = boolUnknown
							}
							env[obj] = valState{kind: stateStruct, structVal: cp, origin: "field_update"}
						}
					}
				}
			default:
				invalidateExprTarget(lhs, info, env, "complex_assignment")
			}
			return
		}
		for _, rhs := range s.Rhs {
			walkExpr(rhs, fset, info, rules, env, out, diags)
		}
		for _, lhs := range s.Lhs {
			invalidateExprTarget(lhs, info, env, "multi_or_compound_assignment")
		}
	case *ast.ExprStmt:
		walkExpr(s.X, fset, info, rules, env, out, diags)
	case *ast.ReturnStmt:
		for _, res := range s.Results {
			walkExpr(res, fset, info, rules, env, out, diags)
		}
	case *ast.DeferStmt:
		walkExpr(s.Call, fset, info, rules, env, out, diags)
	case *ast.GoStmt:
		walkExpr(s.Call, fset, info, rules, env, out, diags)
	case *ast.IfStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.ForStmt, *ast.RangeStmt:
		invalidateSubtree(s, info, env, "modified_in_control_flow")
	case *ast.LabeledStmt, *ast.BranchStmt:
		for obj := range env {
			env[obj] = valState{kind: stateUnknown, origin: "unknown", reason: "branch_or_label"}
		}
	}
}

func analyzePackages(ps []*packages.Package, m Mapping) ([]Call, []Diagnostic) {
	out := []Call{}
	diags := []Diagnostic{}
	for _, p := range ps {
		for _, f := range p.Syntax {
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				env := valueEnv{}
				walkStmt(fn.Body, p.Fset, p.TypesInfo, m.Rules, env, &out, &diags)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Position != out[j].Position {
			return out[i].Position < out[j].Position
		}
		return out[i].Rule < out[j].Rule
	})
	sort.Slice(diags, func(i, j int) bool {
		if diags[i].Position != diags[j].Position {
			return diags[i].Position < diags[j].Position
		}
		return diags[i].Rule < diags[j].Rule
	})
	return out, diags
}

func analyzeWithDiagnostics(dir string, m Mapping) ([]Call, []Diagnostic, error) {
	cfg := &packages.Config{Dir: dir, Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps | packages.NeedModule}
	ps, e := packages.Load(cfg, ".")
	if e != nil {
		return nil, nil, e
	}
	if packages.PrintErrors(ps) > 0 {
		return nil, nil, fmt.Errorf("type loading failed")
	}
	bad, found := false, false
	packages.Visit(ps, nil, func(p *packages.Package) {
		if p.Module != nil && p.Module.Path == m.SDK.Package {
			found = true
			if p.Module.Replace != nil || p.Module.Version != validatedVersion {
				bad = true
			}
		}
	})
	if bad {
		return nil, nil, fmt.Errorf("mapping not validated for selected SDK version or replacement")
	}
	if !found {
		return []Call{}, nil, nil
	}
	calls, diags := analyzePackages(ps, m)
	return calls, diags, nil
}

func analyze(dir string, m Mapping) ([]Call, error) {
	calls, _, err := analyzeWithDiagnostics(dir, m)
	return calls, err
}
func writeAtomicFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err = f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
func cleanupStaleOutputs(out string) {
	for _, name := range []string{"trace.json", "profile.json"} {
		_ = os.Remove(filepath.Join(out, name))
	}
}
func run(dir, mapping, out string) error {
	m, b, e := readMapping(mapping)
	if e != nil {
		cleanupStaleOutputs(out)
		return e
	}
	calls, diags, e := analyzeWithDiagnostics(dir, m)
	if e != nil {
		cleanupStaleOutputs(out)
		return e
	}
	conditions := []any{}
	for _, c := range calls {
		conditions = append(conditions, c.Condition)
	}
	profile := map[string]any{"apiVersion": "runtimeconditions.io/v1alpha1", "kind": "RuntimeConditionsProfile", "metadata": map[string]string{"name": "client-go-mapping-records"}, "workload": map[string]string{"uri": "https://example.test/client-go-mapping-records", "version": "dev"}, "extensions": []string{m.Extension.ID}, "conditions": conditions}
	trace := map[string]any{"mappingSha256": fmt.Sprintf("%x", sha256.Sum256(b)), "sdkModule": m.SDK.Package, "sdkVersion": validatedVersion, "calls": calls, "limitations": "static type/AST analysis of straight-line local receiver/argument values and explicit guards; does not prove runtime reachability, authorization, or unmapped SDK calls"}
	if len(diags) > 0 {
		trace["diagnostics"] = diags
	}
	if e = os.MkdirAll(out, 0755); e != nil {
		return e
	}
	for name, v := range map[string]any{"trace.json": trace, "profile.json": profile} {
		encoded, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			cleanupStaleOutputs(out)
			return e
		}
		if e = writeAtomicFile(filepath.Join(out, name), append(encoded, '\n')); e != nil {
			cleanupStaleOutputs(out)
			return e
		}
	}
	return nil
}
func main() {
	dir := flag.String("project", "fixture", "workload directory")
	mapping := flag.String("mapping", "runtimeconditions.sdk-mapping.yaml", "explicit local mapping")
	out := flag.String("out", "results", "output directory")
	flag.Parse()
	if e := run(*dir, *mapping, *out); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
