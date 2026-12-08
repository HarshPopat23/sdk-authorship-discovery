package main

import (
	"fmt"
	"go/types"
)

const (
	FixtureNamespace      = "demo"
	FixtureObjectName     = "fixture-item"
	FixturePatchMediaType = "application/merge-patch+json"
)

// KubernetesFixturePolicy isolates Kubernetes-specific fixture values,
// identity-carrier selection heuristics, and response assertions from the
// generic Go SDK binding and codegen engine.
type KubernetesFixturePolicy struct {
	Namespace      string
	ObjectName     string
	PatchMediaType string
}

func DefaultKubernetesFixturePolicy() KubernetesFixturePolicy {
	return KubernetesFixturePolicy{
		Namespace:      FixtureNamespace,
		ObjectName:     FixtureObjectName,
		PatchMediaType: FixturePatchMediaType,
	}
}

func (p KubernetesFixturePolicy) DefaultStringArgValue() string {
	return p.Namespace
}

func (p KubernetesFixturePolicy) TargetScope(spec CaseSpec) string {
	if spec.Scope == "namespaced" {
		return "string_getter"
	}
	return spec.Scope
}

func (p KubernetesFixturePolicy) EnrichDiscoveredCase(spec *CaseSpec, hasStringArg bool, termArgs []TerminalArg) {
	if spec == nil {
		return
	}
	if spec.Scope == "" {
		if hasStringArg {
			spec.Scope = "namespaced"
		} else {
			spec.Scope = "cluster"
		}
	}
	if spec.Scope == "namespaced" && spec.Namespace == "" {
		spec.Namespace = p.Namespace
	}
	if spec.FixtureName == "" {
		if len(termArgs) > 0 {
			for _, ta := range termArgs {
				if ta.Kind == "literalString" || (ta.Kind == "structPtr" && len(ta.FieldBindings) > 0) {
					spec.FixtureName = p.ObjectName
					break
				}
			}
		} else if spec.MethodName == "Get" {
			spec.FixtureName = p.ObjectName
		}
	}
}

func (p KubernetesFixturePolicy) effectiveForCase(spec CaseSpec) KubernetesFixturePolicy {
	eff := p
	if spec.Namespace != "" {
		eff.Namespace = spec.Namespace
	}
	if spec.FixtureName != "" {
		eff.ObjectName = spec.FixtureName
	}
	return eff
}

func (p KubernetesFixturePolicy) ResolveTerminalArgs(sig *types.Signature, spec CaseSpec) ([]TerminalArg, error) {
	return ResolveKubernetesTerminalArgs(sig, spec.Scope, p.effectiveForCase(spec))
}

func (p KubernetesFixturePolicy) ResolveResponseAssertions(retStruct *types.Struct, spec CaseSpec) []ResponseAssertion {
	return ResolveKubernetesResponseAssertions(retStruct, spec.Scope, p.effectiveForCase(spec))
}

func ReadAndCrossValidate(mappingBytes, provBytes, openAPIBytes []byte, sdkDir string) (*CaseManifest, error) {
	plan, err := ReadAndCrossValidatePlan(mappingBytes, provBytes, openAPIBytes, sdkDir, "")
	if err != nil {
		return nil, err
	}
	return plan.Manifest, nil
}

func ReadAndCrossValidatePlan(mappingBytes, provBytes, openAPIBytes []byte, sdkDir, explicitConstructor string) (*ResolvedPlan, error) {
	return ReadAndCrossValidatePlanWithPolicy(mappingBytes, provBytes, openAPIBytes, sdkDir, explicitConstructor, DefaultKubernetesFixturePolicy())
}

// DiscoverPlanFromSDK discovers Kubernetes client-go invocation cases using the
// default Kubernetes fixture policy.
func DiscoverPlanFromSDK(openAPIBytes []byte, sdkDir string, sdkPkgs []string, explicitConstructor, extensionID string) (*ResolvedPlan, error) {
	return DiscoverPlanFromSDKWithPolicy(openAPIBytes, sdkDir, sdkPkgs, explicitConstructor, extensionID, DefaultKubernetesFixturePolicy())
}

type k8sIdentityCarrier struct {
	Direct       bool
	HasNamespace bool
	Embedded     bool
	FieldName    string
}

// findKubernetesIdentityCarrier applies the Kubernetes fixture heuristic:
//  1. Direct exported Name (string or *string) on the struct, with optional Namespace.
//  2. Otherwise inspect exported struct/*struct subfields carrying Name; if multiple
//     qualify, select a unique embedded carrier (e.g. metav1.ObjectMeta or
//     *metaapplyv1.ObjectMetaApplyConfiguration). Multiple equally eligible embedded
//     carriers are rejected as ambiguous.
func findKubernetesIdentityCarrier(st *types.Struct) k8sIdentityCarrier {
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Exported() || f.Name() != "Name" {
			continue
		}
		if _, _, ok := classifyStringType(f.Type()); ok {
			_, _, hasNS := lookupDirectOrEmbeddedStringField(st, "Namespace", 0, map[*types.Struct]bool{})
			return k8sIdentityCarrier{
				Direct:       true,
				HasNamespace: hasNS,
			}
		}
	}

	var matches []k8sIdentityCarrier
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Exported() {
			continue
		}
		ft := types.Unalias(f.Type())
		if ptr, ok := ft.(*types.Pointer); ok {
			ft = types.Unalias(ptr.Elem())
		}
		named, ok := ft.(*types.Named)
		if !ok || named.Obj().Pkg() == nil || !named.Obj().Exported() {
			continue
		}
		sub, isStruct := named.Underlying().(*types.Struct)
		if !isStruct {
			continue
		}
		_, _, hasName := lookupDirectOrEmbeddedStringField(sub, "Name", 0, map[*types.Struct]bool{})
		if !hasName {
			continue
		}
		_, _, hasNS := lookupDirectOrEmbeddedStringField(sub, "Namespace", 0, map[*types.Struct]bool{})
		matches = append(matches, k8sIdentityCarrier{
			HasNamespace: hasNS,
			Embedded:     f.Embedded(),
			FieldName:    f.Name(),
		})
	}
	if len(matches) == 1 {
		return matches[0]
	}
	var embeddedMatches []k8sIdentityCarrier
	for _, m := range matches {
		if m.Embedded {
			embeddedMatches = append(embeddedMatches, m)
		}
	}
	if len(embeddedMatches) == 1 {
		return embeddedMatches[0]
	}
	return k8sIdentityCarrier{}
}

func ResolveKubernetesTerminalArgs(sig *types.Signature, scope string, pol KubernetesFixturePolicy) ([]TerminalArg, error) {
	nParams := sig.Params().Len()
	if sig.Variadic() {
		nParams--
	}
	args := make([]TerminalArg, 0, nParams)
	for i := 0; i < nParams; i++ {
		pt := types.Unalias(sig.Params().At(i).Type())
		if types.Identical(pt, types.Typ[types.String]) {
			args = append(args, TerminalArg{
				Kind:         "literalString",
				LiteralValue: pol.ObjectName,
			})
			continue
		}
		if sl, ok := pt.(*types.Slice); ok && types.Identical(types.Unalias(sl.Elem()), types.Typ[types.Byte]) {
			args = append(args, TerminalArg{
				Kind:         "byteSlice",
				LiteralValue: "{}",
			})
			continue
		}
		if ptr, ok := pt.(*types.Pointer); ok {
			elemNamed, ok := types.Unalias(ptr.Elem()).(*types.Named)
			if ok && elemNamed.Obj().Pkg() != nil && elemNamed.Obj().Exported() {
				if st, isStruct := elemNamed.Underlying().(*types.Struct); isStruct {
					carrier := findKubernetesIdentityCarrier(st)
					var specs []FieldBindingSpec
					if carrier.Direct {
						specs = append(specs, FieldBindingSpec{Path: []string{"Name"}, Value: pol.ObjectName})
						if scope == "namespaced" && carrier.HasNamespace && pol.Namespace != "" {
							specs = append(specs, FieldBindingSpec{Path: []string{"Namespace"}, Value: pol.Namespace})
						}
					} else if carrier.FieldName != "" {
						specs = append(specs, FieldBindingSpec{Path: []string{carrier.FieldName, "Name"}, Value: pol.ObjectName})
						if scope == "namespaced" && carrier.HasNamespace && pol.Namespace != "" {
							specs = append(specs, FieldBindingSpec{Path: []string{carrier.FieldName, "Namespace"}, Value: pol.Namespace})
						}
					}
					var bindings []FieldBinding
					if len(specs) > 0 {
						var err error
						bindings, err = ResolveStructFieldBindings(st, specs)
						if err != nil {
							return nil, fmt.Errorf("resolve kubernetes bindings for %s: %w", elemNamed.Obj().Name(), err)
						}
					}
					args = append(args, TerminalArg{
						Kind: "structPtr",
						TypeRef: NamedTypeRef{
							PkgPath:  elemNamed.Obj().Pkg().Path(),
							PkgName:  elemNamed.Obj().Pkg().Name(),
							TypeName: elemNamed.Obj().Name(),
						},
						FieldBindings: bindings,
					})
					continue
				}
			}
			return nil, fmt.Errorf("unsupported pointer terminal param %d (%s)", i, pt)
		}
		named, ok := pt.(*types.Named)
		if !ok || named.Obj().Pkg() == nil {
			return nil, fmt.Errorf("unsupported terminal param %d (%s)", i, pt)
		}
		if named.Obj().Pkg().Path() == "context" && named.Obj().Name() == "Context" {
			args = append(args, TerminalArg{Kind: "context"})
			continue
		}
		if basic, isBasic := named.Underlying().(*types.Basic); isBasic && basic.Kind() == types.String && named.Obj().Exported() {
			args = append(args, TerminalArg{
				Kind:         "patchType",
				LiteralValue: pol.PatchMediaType,
				TypeRef: NamedTypeRef{
					PkgPath:  named.Obj().Pkg().Path(),
					PkgName:  named.Obj().Pkg().Name(),
					TypeName: named.Obj().Name(),
				},
			})
			continue
		}
		if _, isStruct := named.Underlying().(*types.Struct); isStruct && named.Obj().Exported() {
			args = append(args, TerminalArg{
				Kind: "emptyComposite",
				TypeRef: NamedTypeRef{
					PkgPath:  named.Obj().Pkg().Path(),
					PkgName:  named.Obj().Pkg().Name(),
					TypeName: named.Obj().Name(),
				},
			})
			continue
		}
		return nil, fmt.Errorf("unsupported terminal param %d (%s)", i, pt)
	}
	return args, nil
}

func ResolveKubernetesResponseAssertions(retStruct *types.Struct, scope string, pol KubernetesFixturePolicy) []ResponseAssertion {
	if retStruct == nil {
		return nil
	}
	if _, err := ResolveResponseAssertions(retStruct, []ResponseAssertionSpec{{Kind: "sliceLenEqZero", FieldPath: []string{"Items"}}}); err == nil {
		return []ResponseAssertion{{Kind: "sliceLenEqZero", FieldPath: []string{"Items"}}}
	}
	var specs []ResponseAssertionSpec
	if _, err := ResolveResponseAssertions(retStruct, []ResponseAssertionSpec{{Kind: "fieldEquals", FieldPath: []string{"Name"}, Expected: pol.ObjectName}}); err == nil {
		specs = append(specs, ResponseAssertionSpec{Kind: "fieldEquals", FieldPath: []string{"Name"}, Expected: pol.ObjectName})
	}
	if scope == "namespaced" && pol.Namespace != "" {
		if _, err := ResolveResponseAssertions(retStruct, []ResponseAssertionSpec{{Kind: "fieldEquals", FieldPath: []string{"Namespace"}, Expected: pol.Namespace}}); err == nil {
			specs = append(specs, ResponseAssertionSpec{Kind: "fieldEquals", FieldPath: []string{"Namespace"}, Expected: pol.Namespace})
		}
	}
	if len(specs) == 0 {
		return nil
	}
	assertions, err := ResolveResponseAssertions(retStruct, specs)
	if err != nil {
		return nil
	}
	return assertions
}
