package chaindiscover

import (
	"fmt"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

type Seed struct {
	Type types.Type
	Expr string
	Role string
}

type Policy struct {
	PreferErrorReturning bool
	ExplicitConstructor  string
	MaxDepth             int
	MaxNodes             int
	MaxEdges             int
	MaxPaths             int
	FixtureNamespace     string
}

func DefaultPolicy() Policy {
	return Policy{
		PreferErrorReturning: true,
		MaxDepth:             5,
		MaxNodes:             2048,
		MaxEdges:             4096,
		MaxPaths:             32,
		FixtureNamespace:     "demo",
	}
}

type ArgBinding struct {
	Kind string `json:"kind"` // "seed" | "fixtureNamespace"
	Expr string `json:"expr,omitempty"`
	Role string `json:"role,omitempty"`
	Type string `json:"type"`
}

type Step struct {
	Kind       string       `json:"kind"` // "constructor" | "method"
	Symbol     string       `json:"symbol"`
	PkgPath    string       `json:"pkgPath"`
	PkgName    string       `json:"pkgName"`
	FuncName   string       `json:"funcName"`
	Args       []ArgBinding `json:"args,omitempty"`
	ResultType string       `json:"resultType"`
	ReturnsErr bool         `json:"returnsError"`
	ResTypeObj types.Type   `json:"-"`
}

type CandidateRecord struct {
	Kind     string `json:"kind"`
	Symbol   string `json:"symbol"`
	Approved bool   `json:"approved"`
	Reason   string `json:"reason,omitempty"`
}

type ChainPlan struct {
	TargetType string            `json:"targetType"`
	Steps      []Step            `json:"steps"`
	Selection  string            `json:"selection"`
	Candidates []CandidateRecord `json:"-"`
}

func DiscoverChain(
	pkgs []*packages.Package,
	seeds []Seed,
	targetReceiver types.Type,
	targetScope string,
	expectedGetter string,
	policy Policy,
) (*ChainPlan, error) {
	def := DefaultPolicy()
	if policy.MaxDepth <= 0 {
		policy.MaxDepth = def.MaxDepth
	}
	if policy.MaxNodes <= 0 {
		policy.MaxNodes = def.MaxNodes
	}
	if policy.MaxEdges <= 0 {
		policy.MaxEdges = def.MaxEdges
	}
	if policy.MaxPaths <= 0 {
		policy.MaxPaths = def.MaxPaths
	}
	if targetReceiver == nil {
		return nil, fmt.Errorf("nil target receiver type")
	}

	sortedPkgs := append([]*packages.Package(nil), pkgs...)
	sort.Slice(sortedPkgs, func(i, j int) bool { return sortedPkgs[i].PkgPath < sortedPkgs[j].PkgPath })

	var candidates []CandidateRecord
	var approvedConstructors []Step

	for _, p := range sortedPkgs {
		if p == nil || p.Types == nil || p.Types.Scope() == nil {
			continue
		}
		names := p.Types.Scope().Names()
		sort.Strings(names)
		for _, name := range names {
			obj := p.Types.Scope().Lookup(name)
			fn, ok := obj.(*types.Func)
			if !ok || !fn.Exported() {
				continue
			}
			sig, ok := fn.Type().(*types.Signature)
			if !ok {
				continue
			}
			symbol := fmt.Sprintf("%s.%s", p.PkgPath, fn.Name())
			resType, retErr, reason := classifyCallableResult(sig)
			if reason != "" {
				candidates = append(candidates, CandidateRecord{Kind: "constructor", Symbol: symbol, Approved: false, Reason: reason})
				continue
			}
			if !isExportedType(resType) {
				candidates = append(candidates, CandidateRecord{Kind: "constructor", Symbol: symbol, Approved: false, Reason: "unexported return type"})
				continue
			}
			args, reason := bindConstructorParams(sig, seeds)
			if reason != "" {
				candidates = append(candidates, CandidateRecord{Kind: "constructor", Symbol: symbol, Approved: false, Reason: reason})
				continue
			}
			candidates = append(candidates, CandidateRecord{Kind: "constructor", Symbol: symbol, Approved: true})
			approvedConstructors = append(approvedConstructors, Step{
				Kind:       "constructor",
				Symbol:     symbol,
				PkgPath:    p.PkgPath,
				PkgName:    p.Name,
				FuncName:   fn.Name(),
				Args:       args,
				ResultType: resType.String(),
				ReturnsErr: retErr,
				ResTypeObj: resType,
			})
		}
	}

	if len(approvedConstructors) == 0 {
		return &ChainPlan{TargetType: targetReceiver.String(), Candidates: candidates},
			fmt.Errorf("no approved constructor found for target %s from available seeds", targetReceiver)
	}

	if policy.ExplicitConstructor != "" {
		var filtered []Step
		for _, c := range approvedConstructors {
			if c.Symbol == policy.ExplicitConstructor {
				filtered = append(filtered, c)
			}
		}
		if len(filtered) != 1 {
			return &ChainPlan{TargetType: targetReceiver.String(), Candidates: candidates},
				fmt.Errorf("explicit constructor %q not uniquely found among approved constructors", policy.ExplicitConstructor)
		}
		approvedConstructors = filtered
	} else if len(approvedConstructors) > 1 {
		if policy.PreferErrorReturning {
			var errOnly []Step
			for _, c := range approvedConstructors {
				if c.ReturnsErr {
					errOnly = append(errOnly, c)
				}
			}
			if len(errOnly) == 1 {
				approvedConstructors = errOnly
			}
		}
		if len(approvedConstructors) > 1 {
			syms := make([]string, len(approvedConstructors))
			for i, c := range approvedConstructors {
				syms[i] = c.Symbol
			}
			return &ChainPlan{TargetType: targetReceiver.String(), Candidates: candidates},
				fmt.Errorf("ambiguous approved constructors (%d): %s", len(syms), strings.Join(syms, ", "))
		}
	}

	// Breadth-first search over producer method chains from approved constructor(s) to targetReceiver.
	type queueItem struct {
		curType types.Type
		path    []Step
		active  map[types.Type]bool
	}
	var queue []queueItem
	for _, ctor := range approvedConstructors {
		queue = append(queue, queueItem{
			curType: ctor.ResTypeObj,
			path:    []Step{ctor},
			active:  map[types.Type]bool{},
		})
	}

	var validPaths [][]Step
	nodes := 0
	edges := 0
	cycleHit := false
	budgetHit := false

	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]

		nodes++
		if nodes > policy.MaxNodes || len(item.path) > policy.MaxDepth {
			budgetHit = true
			break
		}
		if types.AssignableTo(item.curType, targetReceiver) {
			if len(validPaths) >= policy.MaxPaths {
				budgetHit = true
				break
			}
			validPaths = append(validPaths, item.path)
			continue
		}
		if len(item.path) == policy.MaxDepth {
			continue
		}

		canon := types.Unalias(item.curType)
		if item.active[canon] {
			cycleHit = true
			continue
		}
		nextActive := make(map[types.Type]bool, len(item.active)+1)
		for k, v := range item.active {
			nextActive[k] = v
		}
		nextActive[canon] = true

		completeIfInterface(item.curType)
		mset := types.NewMethodSet(item.curType)
		var methodNames []string
		selections := map[string]*types.Selection{}
		for i := 0; i < mset.Len(); i++ {
			sel := mset.At(i)
			methodNames = append(methodNames, sel.Obj().Name())
			selections[sel.Obj().Name()] = sel
		}
		sort.Strings(methodNames)

		for _, mName := range methodNames {
			edges++
			if edges > policy.MaxEdges {
				budgetHit = true
				break
			}
			sel := selections[mName]
			fn, ok := sel.Obj().(*types.Func)
			if !ok || !fn.Exported() {
				continue
			}
			sig, ok := sel.Type().(*types.Signature)
			if !ok {
				continue
			}
			symbol := fmt.Sprintf("%s.%s", item.curType.String(), mName)
			resType, retErr, reason := classifyCallableResult(sig)
			if reason != "" {
				continue
			}
			if !isExportedType(resType) {
				continue
			}
			args, reason := bindProducerParams(sig, seeds, targetScope, resType, targetReceiver, policy.FixtureNamespace)
			if reason != "" {
				continue
			}
			step := Step{
				Kind:       "method",
				Symbol:     symbol,
				FuncName:   mName,
				Args:       args,
				ResultType: resType.String(),
				ReturnsErr: retErr,
				ResTypeObj: resType,
			}
			nextPath := make([]Step, len(item.path)+1)
			copy(nextPath, item.path)
			nextPath[len(item.path)] = step
			queue = append(queue, queueItem{
				curType: resType,
				path:    nextPath,
				active:  nextActive,
			})
		}
		if budgetHit {
			break
		}
	}

	if budgetHit && len(validPaths) == 0 {
		return &ChainPlan{TargetType: targetReceiver.String(), Candidates: candidates},
			fmt.Errorf("search budget exhausted before reaching %s", targetReceiver)
	}
	if len(validPaths) == 0 {
		if cycleHit {
			return &ChainPlan{TargetType: targetReceiver.String(), Candidates: candidates},
				fmt.Errorf("unreachable target %s (cycle encountered)", targetReceiver)
		}
		return &ChainPlan{TargetType: targetReceiver.String(), Candidates: candidates},
			fmt.Errorf("unreachable target receiver %s", targetReceiver)
	}

	if len(validPaths) > 1 && expectedGetter != "" {
		var matched [][]Step
		for _, p := range validPaths {
			if p[len(p)-1].FuncName == expectedGetter {
				matched = append(matched, p)
			}
		}
		if len(matched) > 0 {
			validPaths = matched
		}
	}

	if len(validPaths) > 1 {
		desc := make([]string, len(validPaths))
		for i, p := range validPaths {
			parts := make([]string, len(p))
			for j, s := range p {
				parts[j] = s.FuncName
			}
			desc[i] = strings.Join(parts, " -> ")
		}
		return &ChainPlan{TargetType: targetReceiver.String(), Candidates: candidates},
			fmt.Errorf("ambiguous receiver chains (%d) to %s: %s", len(validPaths), targetReceiver, strings.Join(desc, "; "))
	}

	return &ChainPlan{
		TargetType: targetReceiver.String(),
		Steps:      validPaths[0],
		Selection:  fmt.Sprintf("unique path (%d steps) from seed policy", len(validPaths[0])),
		Candidates: candidates,
	}, nil
}

// classifyCallableResult checks whether a constructor or producer method can be
// chained in generated code, returning (producedType, returnsError, rejectionReason).
// It rejects variadic or generic callables (since discovery only binds fixed
// positional seeds) and only accepts `T` or `(T, error)` return shapes so codegen
// knows whether to emit an `if err != nil` check.
func classifyCallableResult(sig *types.Signature) (types.Type, bool, string) {
	if sig.Variadic() {
		return nil, false, "variadic callable unsupported"
	}
	if sig.TypeParams().Len() > 0 {
		return nil, false, "generic callable unsupported"
	}
	switch sig.Results().Len() {
	case 1:
		return sig.Results().At(0).Type(), false, ""
	case 2:
		errType := types.Universe.Lookup("error").Type()
		if !types.Identical(types.Unalias(sig.Results().At(1).Type()), errType) {
			return nil, false, "second result is not error"
		}
		return sig.Results().At(0).Type(), true, ""
	default:
		return nil, false, fmt.Sprintf("unsupported result count %d", sig.Results().Len())
	}
}

func bindConstructorParams(sig *types.Signature, seeds []Seed) ([]ArgBinding, string) {
	var args []ArgBinding
	for i := 0; i < sig.Params().Len(); i++ {
		pt := sig.Params().At(i).Type()
		var matched *Seed
		for idx := range seeds {
			if types.AssignableTo(seeds[idx].Type, pt) {
				matched = &seeds[idx]
				break
			}
		}
		if matched == nil {
			return nil, fmt.Sprintf("missing seed for param %d (%s)", i, pt)
		}
		args = append(args, ArgBinding{
			Kind: "seed",
			Expr: matched.Expr,
			Role: matched.Role,
			Type: pt.String(),
		})
	}
	return args, ""
}

func bindProducerParams(
	sig *types.Signature,
	seeds []Seed,
	targetScope string,
	resType, targetReceiver types.Type,
	fixtureNS string,
) ([]ArgBinding, string) {
	if sig.Params().Len() == 0 {
		return nil, ""
	}
	if sig.Params().Len() == 1 && types.Identical(types.Unalias(sig.Params().At(0).Type()), types.Typ[types.String]) {
		if targetScope == "namespaced" && types.AssignableTo(resType, targetReceiver) {
			return []ArgBinding{{
				Kind: "fixtureNamespace",
				Expr: fixtureNS,
				Role: "namespace",
				Type: "string",
			}}, ""
		}
		return nil, "string-parameter producer only allowed on final namespaced resource getter"
	}
	return bindConstructorParams(sig, seeds)
}

func completeIfInterface(t types.Type) {
	u := types.Unalias(t).Underlying()
	if ptr, ok := u.(*types.Pointer); ok {
		u = types.Unalias(ptr.Elem()).Underlying()
	}
	if iface, ok := u.(*types.Interface); ok {
		iface.Complete()
	}
}

func isExportedType(t types.Type) bool {
	switch tt := t.(type) {
	case *types.Alias:
		return tt.Obj().Exported()
	case *types.Named:
		obj := tt.Obj()
		return obj.Pkg() == nil || obj.Exported()
	case *types.Pointer:
		return isExportedType(tt.Elem())
	default:
		return true
	}
}
