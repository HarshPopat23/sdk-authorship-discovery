package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/token"
	"go/types"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
	"gopkg.in/yaml.v3"

	"example.test/rc-client-go-verification-runner/chaindiscover"
)

const (
	ExpectedOpenAPISHA256 = "a3cbb14c08e7832e80776e717a5658a178dccb3562cc5c1238193634b6985ff8"
	maxBindingDepth       = 6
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

type ProvenanceSDK struct {
	GetterName    string `json:"getterName"`
	InterfaceName string `json:"interfaceName"`
	Scope         string `json:"scope"`
	MethodName    string `json:"methodName"`
	Action        string `json:"action"`
	Signature     string `json:"signature"`
	ObjectPackage string `json:"objectPackage"`
	ObjectName    string `json:"objectName"`
	ListTypeName  string `json:"listTypeName,omitempty"`
}

type ProvenanceOpenAPI struct {
	HTTPMethod  string `json:"httpMethod"`
	Path        string `json:"path"`
	OperationID string `json:"operationId"`
	Action      string `json:"action"`
	GVK         struct {
		Group   string `json:"group"`
		Version string `json:"version"`
		Kind    string `json:"kind"`
	} `json:"gvk"`
	Scope    string `json:"scope"`
	Resource string `json:"resource"`
}

type MatchedContract struct {
	SDK       ProvenanceSDK     `json:"sdk"`
	OpenAPI   ProvenanceOpenAPI `json:"openapi"`
	RuleID    string            `json:"ruleId"`
	SurfaceID string            `json:"surfaceId"`
	Evidence  string            `json:"evidence"`
}

type Provenance struct {
	SDKModule        string            `json:"sdkModule"`
	SDKVersion       string            `json:"sdkVersion"`
	OpenAPIURL       string            `json:"openapiUrl"`
	OpenAPISHA256    string            `json:"openapiSha256"`
	ExtensionID      string            `json:"extensionId"`
	MatchedContracts []MatchedContract `json:"matchedContracts"`
}

type ConditionOp struct {
	Verb       string `json:"verb"`
	APIGroup   string `json:"apiGroup"`
	APIVersion string `json:"apiVersion"`
	Resource   string `json:"resource"`
	Scope      string `json:"scope"`
}

type CaseSpec struct {
	RuleID        string       `json:"ruleId"`
	SDKMethod     string       `json:"sdkMethod"`
	Getter        string       `json:"getter"`
	InterfacePkg  string       `json:"interfacePkg,omitempty"`
	Interface     string       `json:"interface"`
	Scope         string       `json:"scope"`
	Verb          string       `json:"verb,omitempty"`
	MethodName    string       `json:"methodName"`
	ArgumentCount int          `json:"argumentCount,omitempty"`
	Resource      string       `json:"resource,omitempty"`
	ObjectName    string       `json:"objectName,omitempty"`
	OperationID   string       `json:"operationId,omitempty"`
	OpenAPIPath   string       `json:"openapiPath,omitempty"`
	Namespace     string       `json:"namespace,omitempty"`
	FixtureName   string       `json:"fixtureName,omitempty"`
	Condition     *ConditionOp `json:"condition,omitempty"`
}

type CaseManifest struct {
	SDKModule     string     `json:"sdkModule"`
	SDKVersion    string     `json:"sdkVersion"`
	OpenAPISHA256 string     `json:"openapiSha256"`
	ExtensionID   string     `json:"extensionId"`
	Cases         []CaseSpec `json:"cases"`
}

type NamedTypeRef struct {
	PkgPath  string
	PkgName  string
	TypeName string
}

type FieldSegment struct {
	FieldName string
	TypeRef   NamedTypeRef
	IsPtr     bool
}

type FieldBinding struct {
	Path         []FieldSegment
	TargetRef    NamedTypeRef
	TargetIsPtr  bool
	LiteralValue string
}

type FieldBindingSpec struct {
	Path  []string
	Value string
}

type TerminalArg struct {
	Kind          string // "context" | "literalString" | "emptyComposite" | "structPtr" | "patchType" | "byteSlice"
	TypeRef       NamedTypeRef
	LiteralValue  string
	FieldBindings []FieldBinding
}

type ResponseAssertionSpec struct {
	Kind      string // "sliceLenEqZero" | "fieldEquals"
	FieldPath []string
	Expected  string
}

type ResponseAssertion struct {
	Kind        string // "sliceLenEqZero" | "fieldEquals"
	FieldPath   []string
	Expected    string
	TargetIsPtr bool
}

type ResolvedCase struct {
	Spec           CaseSpec
	Chain          *chaindiscover.ChainPlan
	TerminalArgs   []TerminalArg
	ReturnsErrOnly bool
	ResponseChecks []ResponseAssertion
}

type ChainDiagnostics struct {
	SeedTypes           []string                            `json:"seedTypes"`
	ExplicitConstructor string                              `json:"explicitConstructor"`
	Constructors        []chaindiscover.CandidateRecord     `json:"constructors"`
	Cases               map[string]*chaindiscover.ChainPlan `json:"cases"`
}

// SDKBindingPolicy supplies domain-specific fixture defaults, terminal-argument
// bindings, and response assertions to the shared SDK discovery engine.
type SDKBindingPolicy interface {
	DefaultStringArgValue() string
	TargetScope(spec CaseSpec) string
	EnrichDiscoveredCase(spec *CaseSpec, hasStringArg bool, termArgs []TerminalArg)
	ResolveTerminalArgs(sig *types.Signature, spec CaseSpec) ([]TerminalArg, error)
	ResolveResponseAssertions(retStruct *types.Struct, spec CaseSpec) []ResponseAssertion
}

type ResolvedPlan struct {
	Manifest    *CaseManifest
	SeedType    NamedTypeRef
	Cases       []ResolvedCase
	Diagnostics *ChainDiagnostics
}

func ReadAndCrossValidatePlanWithPolicy(mappingBytes, provBytes, openAPIBytes []byte, sdkDir, explicitConstructor string, policy SDKBindingPolicy) (*ResolvedPlan, error) {
	if policy == nil {
		return nil, fmt.Errorf("missing SDKBindingPolicy")
	}
	if openAPIBytes != nil {
		actual := fmt.Sprintf("%x", sha256.Sum256(openAPIBytes))
		if actual != ExpectedOpenAPISHA256 {
			return nil, fmt.Errorf("OpenAPI checksum mismatch: got %s, expected %s", actual, ExpectedOpenAPISHA256)
		}
	}

	m, err := parseStrictMapping(mappingBytes)
	if err != nil {
		return nil, err
	}
	var prov Provenance
	if err := json.Unmarshal(provBytes, &prov); err != nil {
		return nil, fmt.Errorf("parse provenance.json: %w", err)
	}

	if prov.SDKModule == "" || m.SDK.Package != prov.SDKModule {
		return nil, fmt.Errorf("SDK module mismatch: mapping=%q provenance=%q", m.SDK.Package, prov.SDKModule)
	}
	if prov.SDKVersion == "" {
		return nil, fmt.Errorf("missing provenance SDK version")
	}
	if prov.OpenAPISHA256 != ExpectedOpenAPISHA256 {
		return nil, fmt.Errorf("provenance openapiSha256 %q != %q", prov.OpenAPISHA256, ExpectedOpenAPISHA256)
	}
	if m.Extension.ID == "" || m.Extension.ID != prov.ExtensionID {
		return nil, fmt.Errorf("extensionId mismatch: mapping=%q provenance=%q", m.Extension.ID, prov.ExtensionID)
	}

	producers := map[string]Rule{}
	terminals := map[string]Rule{}
	for _, r := range m.Rules {
		if r.Produces != nil {
			producers[r.Produces.Surface] = r
		} else if r.Condition != nil {
			terminals[r.ID] = r
		}
	}

	contractsByID := map[string]MatchedContract{}
	for _, c := range prov.MatchedContracts {
		if c.RuleID == "" {
			return nil, fmt.Errorf("provenance contract missing ruleId")
		}
		if _, dup := contractsByID[c.RuleID]; dup {
			return nil, fmt.Errorf("duplicate provenance contract %q", c.RuleID)
		}
		contractsByID[c.RuleID] = c
	}

	if len(terminals) != len(contractsByID) {
		return nil, fmt.Errorf("terminal rule count (%d) != provenance contract count (%d)", len(terminals), len(contractsByID))
	}

	var ruleIDs []string
	for id := range terminals {
		ruleIDs = append(ruleIDs, id)
	}
	sort.Strings(ruleIDs)

	var cases []CaseSpec
	for _, id := range ruleIDs {
		r := terminals[id]
		c, ok := contractsByID[id]
		if !ok {
			return nil, fmt.Errorf("terminal rule %q has no provenance entry", id)
		}
		prod, ok := producers[r.Match.Method.ReceiverSurface]
		if !ok {
			return nil, fmt.Errorf("missing producer for surface %q", r.Match.Method.ReceiverSurface)
		}
		if prod.ID != c.SurfaceID || prod.Match.Method.Name != c.SDK.GetterName {
			return nil, fmt.Errorf("producer mismatch for %q", id)
		}
		if r.Match.Method.Receiver.Name != c.SDK.InterfaceName || r.Match.Method.Name != c.SDK.MethodName {
			return nil, fmt.Errorf("receiver/method mismatch for %q", id)
		}
		condOp, err := extractConditionOp(r.Condition.Writes)
		if err != nil {
			return nil, fmt.Errorf("rule %q: %w", id, err)
		}
		if condOp.Verb != c.OpenAPI.Action || condOp.Resource != c.OpenAPI.Resource || condOp.Scope != c.OpenAPI.Scope || condOp.Scope != c.SDK.Scope {
			return nil, fmt.Errorf("condition/provenance mismatch on %q", id)
		}
		if c.OpenAPI.OperationID == "" || c.OpenAPI.Path == "" {
			return nil, fmt.Errorf("missing OpenAPI operationId or path on %q", id)
		}
		if !token.IsIdentifier(c.SDK.GetterName) || !token.IsIdentifier(c.SDK.MethodName) || !token.IsIdentifier(c.SDK.ObjectName) {
			return nil, fmt.Errorf("invalid Go identifier in contract %q", id)
		}
		if c.SDK.MethodName != "List" && c.SDK.MethodName != "Get" {
			return nil, fmt.Errorf("unsupported method %q on %q", c.SDK.MethodName, id)
		}

		spec := CaseSpec{
			RuleID:       id,
			SDKMethod:    fmt.Sprintf("%s.%s.%s", r.Match.Method.Receiver.Package, c.SDK.InterfaceName, c.SDK.MethodName),
			Getter:       c.SDK.GetterName,
			InterfacePkg: r.Match.Method.Receiver.Package,
			Interface:    c.SDK.InterfaceName,
			Scope:        c.SDK.Scope,
			Verb:         condOp.Verb,
			MethodName:   c.SDK.MethodName,
			Resource:     condOp.Resource,
			ObjectName:   c.SDK.ObjectName,
			OperationID:  c.OpenAPI.OperationID,
			OpenAPIPath:  c.OpenAPI.Path,
			Condition:    &condOp,
		}
		policy.EnrichDiscoveredCase(&spec, c.SDK.Scope == "namespaced", nil)
		cases = append(cases, spec)
	}

	var resolved []ResolvedCase
	var diag *ChainDiagnostics
	var seedRef NamedTypeRef
	if sdkDir != "" {
		var err error
		loadPkgs := collectMappingPackages(m)
		resolved, diag, seedRef, err = validateCasesAndDiscoverChains(sdkDir, m.SDK.Package, prov.SDKVersion, loadPkgs, cases, explicitConstructor, policy)
		if err != nil {
			return nil, err
		}
	} else {
		for _, c := range cases {
			resolved = append(resolved, ResolvedCase{Spec: c})
		}
	}

	manifest := &CaseManifest{
		SDKModule:     prov.SDKModule,
		SDKVersion:    prov.SDKVersion,
		OpenAPISHA256: prov.OpenAPISHA256,
		ExtensionID:   prov.ExtensionID,
		Cases:         cases,
	}
	return &ResolvedPlan{Manifest: manifest, SeedType: seedRef, Cases: resolved, Diagnostics: diag}, nil
}

func collectMappingPackages(m Mapping) []string {
	seen := map[string]bool{}
	for _, r := range m.Rules {
		if pkg := r.Match.Method.Receiver.Package; pkg != "" {
			seen[pkg] = true
		}
		for _, a := range r.Match.Method.Arguments {
			if a.Type != nil && a.Type.Package != "" {
				seen[a.Type.Package] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func validateCasesAndDiscoverChains(sdkDir, sdkModule, expectedSDKVersion string, loadPkgs []string, cases []CaseSpec, explicitConstructor string, policy SDKBindingPolicy) ([]ResolvedCase, *ChainDiagnostics, NamedTypeRef, error) {
	if policy == nil {
		return nil, nil, NamedTypeRef{}, fmt.Errorf("missing SDKBindingPolicy")
	}
	if len(loadPkgs) == 0 {
		return nil, nil, NamedTypeRef{}, fmt.Errorf("no SDK packages declared in mapping")
	}
	cfg := &packages.Config{
		Dir:  sdkDir,
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedDeps | packages.NeedImports | packages.NeedModule,
	}
	pkgs, err := packages.Load(cfg, loadPkgs...)
	if err != nil {
		return nil, nil, NamedTypeRef{}, fmt.Errorf("load sdk packages: %w", err)
	}
	if len(pkgs) == 0 || packages.PrintErrors(pkgs) > 0 {
		return nil, nil, NamedTypeRef{}, fmt.Errorf("sdk package loading failed")
	}
	byPath := map[string]*packages.Package{}
	modules := map[string]*packages.Module{}
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		byPath[p.PkgPath] = p
		if p.Module != nil {
			modules[p.Module.Path] = p.Module
		}
	})
	mod, ok := modules[sdkModule]
	if !ok || mod.Replace != nil {
		return nil, nil, NamedTypeRef{}, fmt.Errorf("invalid module %s", sdkModule)
	}
	if !mod.Main && mod.Version != expectedSDKVersion {
		return nil, nil, NamedTypeRef{}, fmt.Errorf("module %s version %q != %q", sdkModule, mod.Version, expectedSDKVersion)
	}
	for modPath, m := range modules {
		if m.Replace != nil {
			return nil, nil, NamedTypeRef{}, fmt.Errorf("module %s uses unsupported replace directive", modPath)
		}
	}

	seedType, seedRef, err := findHTTPConfigSeed(byPath, sdkModule)
	if err != nil {
		return nil, nil, NamedTypeRef{}, err
	}
	seeds := []chaindiscover.Seed{{Type: seedType, Expr: "config", Role: "config"}}

	var searchPkgs []*packages.Package
	for _, pkgPath := range loadPkgs {
		if p := byPath[pkgPath]; p != nil && p.Types != nil {
			searchPkgs = append(searchPkgs, p)
		}
	}

	diag := &ChainDiagnostics{
		SeedTypes:           []string{seedType.String()},
		ExplicitConstructor: explicitConstructor,
		Cases:               map[string]*chaindiscover.ChainPlan{},
	}

	seenCtors := map[string]bool{}
	resolved := make([]ResolvedCase, 0, len(cases))
	for _, c := range cases {
		targetPkg := byPath[c.InterfacePkg]
		if targetPkg == nil || targetPkg.Types == nil {
			return nil, nil, NamedTypeRef{}, fmt.Errorf("target package %s not loaded", c.InterfacePkg)
		}
		resObj := targetPkg.Types.Scope().Lookup(c.Interface)
		if resObj == nil {
			return nil, nil, NamedTypeRef{}, fmt.Errorf("target interface %s not found in %s", c.Interface, c.InterfacePkg)
		}
		resIface, ok := resObj.Type().Underlying().(*types.Interface)
		if !ok {
			return nil, nil, NamedTypeRef{}, fmt.Errorf("%s is not an interface", c.Interface)
		}
		resIface.Complete()
		mSel := types.NewMethodSet(resObj.Type()).Lookup(nil, c.MethodName)
		if mSel == nil {
			return nil, nil, NamedTypeRef{}, fmt.Errorf("method %s.%s not found", c.Interface, c.MethodName)
		}
		sig, ok := mSel.Type().(*types.Signature)
		if !ok {
			return nil, nil, NamedTypeRef{}, fmt.Errorf("method %s.%s has no signature", c.Interface, c.MethodName)
		}
		termArgs, err := policy.ResolveTerminalArgs(sig, c)
		if err != nil {
			return nil, nil, NamedTypeRef{}, fmt.Errorf("method %s.%s: %w", c.Interface, c.MethodName, err)
		}
		returnsErrOnly, retStruct, ok := classifyTerminalReturnShape(sig)
		if !ok {
			return nil, nil, NamedTypeRef{}, fmt.Errorf("method %s.%s has unsupported return signature", c.Interface, c.MethodName)
		}

		pol := chaindiscover.DefaultPolicy()
		pol.ExplicitConstructor = explicitConstructor
		pol.StringArgValue = policy.DefaultStringArgValue()
		plan, err := chaindiscover.DiscoverChain(searchPkgs, seeds, resObj.Type(), policy.TargetScope(c), c.Getter, pol)
		if err != nil {
			return nil, nil, NamedTypeRef{}, fmt.Errorf("discover chain for %s: %w", c.RuleID, err)
		}
		for _, cand := range plan.Candidates {
			if cand.Kind == "constructor" && !seenCtors[cand.Symbol] {
				seenCtors[cand.Symbol] = true
				diag.Constructors = append(diag.Constructors, cand)
			}
		}
		diag.Cases[c.RuleID] = plan
		resolved = append(resolved, ResolvedCase{
			Spec:           c,
			Chain:          plan,
			TerminalArgs:   termArgs,
			ReturnsErrOnly: returnsErrOnly,
			ResponseChecks: policy.ResolveResponseAssertions(retStruct, c),
		})
	}
	return resolved, diag, seedRef, nil
}

// findHTTPConfigSeed discovers the SDK's transport config struct by capability
// (exported struct with Host string and WrapTransport(http.RoundTripper) http.RoundTripper)
// rather than hardcoding a package path.
func findHTTPConfigSeed(byPath map[string]*packages.Package, sdkModule string) (types.Type, NamedTypeRef, error) {
	var paths []string
	for p := range byPath {
		if p == sdkModule || strings.HasPrefix(p, sdkModule+"/") {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)

	var matches []struct {
		typ types.Type
		ref NamedTypeRef
	}
	for _, pkgPath := range paths {
		p := byPath[pkgPath]
		if p == nil || p.Types == nil || p.Types.Scope() == nil {
			continue
		}
		names := p.Types.Scope().Names()
		sort.Strings(names)
		for _, name := range names {
			obj, ok := p.Types.Scope().Lookup(name).(*types.TypeName)
			if !ok || !obj.Exported() {
				continue
			}
			st, ok := obj.Type().Underlying().(*types.Struct)
			if !ok {
				continue
			}
			if hasHTTPTransportConfigFields(st) {
				matches = append(matches, struct {
					typ types.Type
					ref NamedTypeRef
				}{
					typ: types.NewPointer(obj.Type()),
					ref: NamedTypeRef{PkgPath: p.PkgPath, PkgName: p.Name, TypeName: obj.Name()},
				})
			}
		}
	}
	if len(matches) == 0 {
		return nil, NamedTypeRef{}, fmt.Errorf("no HTTP transport config struct found in %s import graph", sdkModule)
	}
	if len(matches) > 1 {
		var syms []string
		for _, m := range matches {
			syms = append(syms, m.typ.String())
		}
		return nil, NamedTypeRef{}, fmt.Errorf("ambiguous HTTP transport config structs (%d): %s", len(syms), strings.Join(syms, ", "))
	}
	return matches[0].typ, matches[0].ref, nil
}

func hasHTTPTransportConfigFields(st *types.Struct) bool {
	var hasHost, hasWrap bool
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		switch f.Name() {
		case "Host":
			hasHost = types.Identical(types.Unalias(f.Type()), types.Typ[types.String])
		case "WrapTransport":
			sig, ok := f.Type().Underlying().(*types.Signature)
			if ok && sig.Params().Len() == 1 && sig.Results().Len() == 1 &&
				isHTTPRoundTripper(sig.Params().At(0).Type()) &&
				isHTTPRoundTripper(sig.Results().At(0).Type()) {
				hasWrap = true
			}
		}
	}
	_ = http.MethodGet
	return hasHost && hasWrap
}

func isHTTPRoundTripper(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == "net/http" && named.Obj().Name() == "RoundTripper"
}

func classifyStringType(t types.Type) (ref NamedTypeRef, isPtr bool, ok bool) {
	ft := types.Unalias(t)
	if ptr, pOK := ft.(*types.Pointer); pOK {
		isPtr = true
		ft = types.Unalias(ptr.Elem())
	}
	if types.Identical(ft, types.Typ[types.String]) {
		return NamedTypeRef{}, isPtr, true
	}
	if named, nOK := ft.(*types.Named); nOK && named.Obj().Pkg() != nil && named.Obj().Exported() {
		if basic, bOK := named.Underlying().(*types.Basic); bOK && basic.Kind() == types.String {
			return NamedTypeRef{
				PkgPath:  named.Obj().Pkg().Path(),
				PkgName:  named.Obj().Pkg().Name(),
				TypeName: named.Obj().Name(),
			}, isPtr, true
		}
	}
	return NamedTypeRef{}, false, false
}

func lookupDirectOrEmbeddedStringField(st *types.Struct, name string, depth int, seen map[*types.Struct]bool) (NamedTypeRef, bool, bool) {
	if depth > maxBindingDepth || seen[st] {
		return NamedTypeRef{}, false, false
	}
	seen[st] = true
	defer delete(seen, st)
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Exported() {
			continue
		}
		if f.Name() == name {
			ref, isPtr, ok := classifyStringType(f.Type())
			return ref, isPtr, ok
		}
		if f.Embedded() {
			ft := types.Unalias(f.Type())
			if ptr, ok := ft.(*types.Pointer); ok {
				ft = types.Unalias(ptr.Elem())
			}
			if named, ok := ft.(*types.Named); ok {
				if sub, ok := named.Underlying().(*types.Struct); ok {
					if ref, isPtr, found := lookupDirectOrEmbeddedStringField(sub, name, depth+1, seen); found {
						return ref, isPtr, true
					}
				}
			}
		}
	}
	return NamedTypeRef{}, false, false
}

func unwrapNamedStruct(t types.Type, label string) (*types.Named, *types.Struct, bool, error) {
	ft := types.Unalias(t)
	isPtr := false
	if ptr, ok := ft.(*types.Pointer); ok {
		isPtr = true
		ft = types.Unalias(ptr.Elem())
	}
	named, ok := ft.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || !named.Obj().Exported() {
		return nil, nil, false, fmt.Errorf("intermediate field %s (%s) is not an exported named struct", label, t)
	}
	sub, isStruct := named.Underlying().(*types.Struct)
	if !isStruct {
		return nil, nil, false, fmt.Errorf("intermediate field %s (%s) is not a struct", label, t)
	}
	return named, sub, isPtr, nil
}

func resolveStructFieldStep(st *types.Struct, name string, depth int, seen map[*types.Struct]bool) ([]*types.Var, error) {
	if depth > maxBindingDepth {
		return nil, fmt.Errorf("field path exceeds max depth %d at %q", maxBindingDepth, name)
	}
	if seen[st] {
		return nil, fmt.Errorf("recursive struct cycle encountered while resolving %q", name)
	}
	seen[st] = true
	defer delete(seen, st)

	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Name() == name {
			if !f.Exported() {
				return nil, fmt.Errorf("field %q is unexported/inaccessible", name)
			}
			return []*types.Var{f}, nil
		}
	}

	var promoted [][]*types.Var
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() || !f.Exported() {
			continue
		}
		ft := types.Unalias(f.Type())
		if ptr, ok := ft.(*types.Pointer); ok {
			ft = types.Unalias(ptr.Elem())
		}
		named, ok := ft.(*types.Named)
		if !ok || !named.Obj().Exported() {
			continue
		}
		sub, isStruct := named.Underlying().(*types.Struct)
		if !isStruct {
			continue
		}
		cand, err := resolveStructFieldStep(sub, name, depth+1, seen)
		if err != nil {
			if strings.Contains(err.Error(), "ambiguous") || strings.Contains(err.Error(), "unexported") || strings.Contains(err.Error(), "cycle") || strings.Contains(err.Error(), "max depth") {
				return nil, err
			}
			continue
		}
		if len(cand) > 0 {
			promoted = append(promoted, append([]*types.Var{f}, cand...))
		}
	}
	if len(promoted) > 1 {
		return nil, fmt.Errorf("ambiguous promoted selector %q across embedded structs", name)
	}
	if len(promoted) == 1 {
		return promoted[0], nil
	}
	return nil, fmt.Errorf("missing field %q", name)
}

func ResolveStructFieldBindings(root *types.Struct, specs []FieldBindingSpec) ([]FieldBinding, error) {
	if root == nil {
		return nil, fmt.Errorf("nil root struct")
	}
	seenAssignments := map[string]string{}
	bindings := make([]FieldBinding, 0, len(specs))
	for _, spec := range specs {
		if len(spec.Path) == 0 {
			return nil, fmt.Errorf("empty field binding path")
		}
		if len(spec.Path) > maxBindingDepth {
			return nil, fmt.Errorf("field binding path %v exceeds max depth %d", spec.Path, maxBindingDepth)
		}
		pathKey := strings.Join(spec.Path, ".")
		if prev, exists := seenAssignments[pathKey]; exists {
			if prev != spec.Value {
				return nil, fmt.Errorf("conflicting assignments for %s (%q vs %q)", pathKey, prev, spec.Value)
			}
			continue
		}
		seenAssignments[pathKey] = spec.Value

		cur := root
		var segments []FieldSegment
		for idx, segName := range spec.Path {
			chain, err := resolveStructFieldStep(cur, segName, idx, map[*types.Struct]bool{})
			if err != nil {
				return nil, fmt.Errorf("resolve %s: %w", pathKey, err)
			}
			for ci, f := range chain {
				isFinalSegment := idx == len(spec.Path)-1 && ci == len(chain)-1
				if isFinalSegment {
					targetRef, targetIsPtr, ok := classifyStringType(f.Type())
					if !ok {
						return nil, fmt.Errorf("unsupported target field type for %s (%s)", pathKey, f.Type())
					}
					segments = append(segments, FieldSegment{FieldName: f.Name()})
					bindings = append(bindings, FieldBinding{
						Path:         segments,
						TargetRef:    targetRef,
						TargetIsPtr:  targetIsPtr,
						LiteralValue: spec.Value,
					})
					break
				}
				named, sub, isPtr, err := unwrapNamedStruct(f.Type(), f.Name())
				if err != nil {
					return nil, err
				}
				segments = append(segments, FieldSegment{
					FieldName: f.Name(),
					TypeRef: NamedTypeRef{
						PkgPath:  named.Obj().Pkg().Path(),
						PkgName:  named.Obj().Pkg().Name(),
						TypeName: named.Obj().Name(),
					},
					IsPtr: isPtr,
				})
				cur = sub
			}
		}
	}
	return bindings, nil
}

func ResolveResponseAssertions(root *types.Struct, specs []ResponseAssertionSpec) ([]ResponseAssertion, error) {
	if root == nil {
		return nil, fmt.Errorf("nil response struct")
	}
	var out []ResponseAssertion
	for _, spec := range specs {
		if len(spec.FieldPath) == 0 {
			return nil, fmt.Errorf("empty response assertion path")
		}
		cur := root
		var targetField *types.Var
		for idx, segName := range spec.FieldPath {
			chain, err := resolveStructFieldStep(cur, segName, idx, map[*types.Struct]bool{})
			if err != nil {
				return nil, err
			}
			f := chain[len(chain)-1]
			if idx == len(spec.FieldPath)-1 {
				targetField = f
				break
			}
			_, sub, _, err := unwrapNamedStruct(f.Type(), segName)
			if err != nil {
				return nil, err
			}
			cur = sub
		}
		switch spec.Kind {
		case "sliceLenEqZero":
			if _, isSlice := types.Unalias(targetField.Type()).Underlying().(*types.Slice); !isSlice {
				return nil, fmt.Errorf("response field %v is not a slice", spec.FieldPath)
			}
			out = append(out, ResponseAssertion{Kind: "sliceLenEqZero", FieldPath: append([]string(nil), spec.FieldPath...)})
		case "fieldEquals":
			_, isPtr, ok := classifyStringType(targetField.Type())
			if !ok {
				return nil, fmt.Errorf("response field %v is not string-compatible", spec.FieldPath)
			}
			out = append(out, ResponseAssertion{
				Kind:        "fieldEquals",
				FieldPath:   append([]string(nil), spec.FieldPath...),
				Expected:    spec.Expected,
				TargetIsPtr: isPtr,
			})
		default:
			return nil, fmt.Errorf("unsupported response assertion kind %q", spec.Kind)
		}
	}
	return out, nil
}

// DiscoverPlanFromSDKWithPolicy discovers invocation cases directly from a Go SDK
// module using the supplied SDKBindingPolicy without hardcoding domain fixtures.
func DiscoverPlanFromSDKWithPolicy(openAPIBytes []byte, sdkDir string, sdkPkgs []string, explicitConstructor, extensionID string, policy SDKBindingPolicy) (*ResolvedPlan, error) {
	if policy == nil {
		return nil, fmt.Errorf("missing SDKBindingPolicy")
	}
	var openAPISHA string
	if openAPIBytes != nil {
		openAPISHA = fmt.Sprintf("%x", sha256.Sum256(openAPIBytes))
	}
	if len(sdkPkgs) == 0 {
		return nil, fmt.Errorf("no SDK packages specified")
	}

	cfg := &packages.Config{
		Dir:  sdkDir,
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedDeps | packages.NeedImports | packages.NeedModule,
	}
	pkgs, err := packages.Load(cfg, sdkPkgs...)
	if err != nil {
		return nil, fmt.Errorf("load sdk packages: %w", err)
	}
	if len(pkgs) == 0 || packages.PrintErrors(pkgs) > 0 {
		return nil, fmt.Errorf("sdk package loading failed")
	}

	byPath := map[string]*packages.Package{}
	modules := map[string]*packages.Module{}
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		byPath[p.PkgPath] = p
		if p.Module != nil {
			modules[p.Module.Path] = p.Module
		}
	})
	for modPath, m := range modules {
		if m.Replace != nil {
			return nil, fmt.Errorf("module %s uses unsupported replace directive", modPath)
		}
	}

	var sdkModule, sdkVersion string
	if pkgs[0].Module != nil {
		sdkModule = pkgs[0].Module.Path
		sdkVersion = pkgs[0].Module.Version
		if sdkVersion == "" {
			sdkVersion = "local"
		}
	} else {
		sdkModule = pkgs[0].PkgPath
		sdkVersion = "local"
	}

	seedType, seedRef, err := findHTTPConfigSeed(byPath, sdkModule)
	if err != nil {
		return nil, err
	}
	seeds := []chaindiscover.Seed{{Type: seedType, Expr: "config", Role: "config"}}

	scopePkgs := map[string]bool{}
	var searchPkgs []*packages.Package
	for _, pkgPath := range sdkPkgs {
		if p := byPath[pkgPath]; p != nil && p.Types != nil {
			scopePkgs[p.PkgPath] = true
			searchPkgs = append(searchPkgs, p)
		}
	}

	pol := chaindiscover.DefaultPolicy()
	pol.ExplicitConstructor = explicitConstructor
	pol.StringArgValue = policy.DefaultStringArgValue()
	targetPlans, ctors, err := chaindiscover.DiscoverSDKTargets(searchPkgs, scopePkgs, seeds, pol)
	if err != nil {
		return nil, err
	}

	diag := &ChainDiagnostics{
		SeedTypes:           []string{seedType.String()},
		ExplicitConstructor: explicitConstructor,
		Constructors:        ctors,
		Cases:               map[string]*chaindiscover.ChainPlan{},
	}

	var resolved []ResolvedCase
	seenRuleIDs := map[string]bool{}
	for _, plan := range targetPlans {
		lastStep := plan.Steps[len(plan.Steps)-1]
		resType := lastStep.ResTypeObj
		named, ok := types.Unalias(resType).(*types.Named)
		if !ok || named.Obj().Pkg() == nil {
			continue
		}
		iface, ok := named.Underlying().(*types.Interface)
		if !ok {
			continue
		}
		iface.Complete()

		hasStringArg := len(lastStep.Args) == 1 && lastStep.Args[0].Kind == "stringLiteral"

		mset := types.NewMethodSet(named)
		for i := 0; i < mset.Len(); i++ {
			sel := mset.At(i)
			fn, ok := sel.Obj().(*types.Func)
			if !ok || !fn.Exported() {
				continue
			}
			mName := fn.Name()
			sig, ok := sel.Type().(*types.Signature)
			if !ok {
				continue
			}
			returnsErrOnly, retStruct, ok := classifyTerminalReturnShape(sig)
			if !ok {
				continue
			}

			ruleID := strings.ToLower(lastStep.FuncName) + "-" + strings.ToLower(mName)
			if seenRuleIDs[ruleID] {
				ruleID = strings.ToLower(named.Obj().Pkg().Name()) + "-" + ruleID
			}
			seenRuleIDs[ruleID] = true

			ifacePkg := named.Obj().Pkg().Path()
			ifaceName := named.Obj().Name()
			spec := CaseSpec{
				RuleID:       ruleID,
				SDKMethod:    fmt.Sprintf("%s.%s.%s", ifacePkg, ifaceName, mName),
				Getter:       lastStep.FuncName,
				InterfacePkg: ifacePkg,
				Interface:    ifaceName,
				MethodName:   mName,
			}
			policy.EnrichDiscoveredCase(&spec, hasStringArg, nil)
			termArgs, err := policy.ResolveTerminalArgs(sig, spec)
			if err != nil {
				continue
			}
			spec.ArgumentCount = len(termArgs)
			policy.EnrichDiscoveredCase(&spec, hasStringArg, termArgs)
			diag.Cases[ruleID] = plan
			resolved = append(resolved, ResolvedCase{
				Spec:           spec,
				Chain:          plan,
				TerminalArgs:   termArgs,
				ReturnsErrOnly: returnsErrOnly,
				ResponseChecks: policy.ResolveResponseAssertions(retStruct, spec),
			})
		}
	}

	sort.Slice(resolved, func(i, j int) bool {
		return resolved[i].Spec.RuleID < resolved[j].Spec.RuleID
	})
	if len(resolved) == 0 {
		return nil, fmt.Errorf("no supported terminal cases discovered in %v", sdkPkgs)
	}

	cases := make([]CaseSpec, len(resolved))
	for i, rc := range resolved {
		cases[i] = rc.Spec
	}
	return &ResolvedPlan{
		Manifest: &CaseManifest{
			SDKModule:     sdkModule,
			SDKVersion:    sdkVersion,
			OpenAPISHA256: openAPISHA,
			ExtensionID:   extensionID,
			Cases:         cases,
		},
		SeedType:    seedRef,
		Cases:       resolved,
		Diagnostics: diag,
	}, nil
}

func classifyTerminalReturnShape(sig *types.Signature) (returnsErrOnly bool, retStruct *types.Struct, ok bool) {
	if sig.TypeParams().Len() > 0 {
		return false, nil, false
	}
	errType := types.Universe.Lookup("error").Type()
	switch sig.Results().Len() {
	case 1:
		return true, nil, types.Identical(types.Unalias(sig.Results().At(0).Type()), errType)
	case 2:
		if !types.Identical(types.Unalias(sig.Results().At(1).Type()), errType) {
			return false, nil, false
		}
		ptr, isPtr := types.Unalias(sig.Results().At(0).Type()).(*types.Pointer)
		if !isPtr {
			return false, nil, false
		}
		st, isStruct := types.Unalias(ptr.Elem()).Underlying().(*types.Struct)
		if !isStruct {
			return false, nil, false
		}
		return false, st, true
	default:
		return false, nil, false
	}
}

func parseStrictMapping(raw []byte) (Mapping, error) {
	var m Mapping
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return m, fmt.Errorf("strict mapping YAML decode: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return m, fmt.Errorf("expected single YAML document")
	}
	if m.APIVersion != "runtimeconditions.io/sdk-mapping/v1alpha1" || m.Kind != "RuntimeConditionsSDKMapping" ||
		m.SDK.Ecosystem != "go" || m.SDK.Language != "go" || m.SDK.Package == "" || m.Extension.ID == "" {
		return m, fmt.Errorf("invalid mapping header")
	}
	ids := map[string]bool{}
	surfaces := map[string]bool{}
	selectors := map[string]bool{}
	for _, r := range m.Rules {
		x := r.Match.Method
		if r.ID == "" || ids[r.ID] || x.Receiver.Package == "" || x.Receiver.Name == "" || x.Name == "" || x.ArgumentCount < 0 {
			return m, fmt.Errorf("invalid or duplicate rule %q", r.ID)
		}
		ids[r.ID] = true
		if (r.Produces == nil) == (r.Condition == nil) {
			return m, fmt.Errorf("rule %q must have exactly one output", r.ID)
		}
		selKey := fmt.Sprintf("%v/%s/%s", x.Receiver, x.Name, x.ReceiverSurface)
		if selectors[selKey] {
			return m, fmt.Errorf("duplicate selector on %q", r.ID)
		}
		selectors[selKey] = true
		if r.Produces != nil {
			if r.Produces.Surface == "" || surfaces[r.Produces.Surface] {
				return m, fmt.Errorf("invalid or duplicate surface on %q", r.ID)
			}
			surfaces[r.Produces.Surface] = true
		}
	}
	for _, r := range m.Rules {
		if s := r.Match.Method.ReceiverSurface; s != "" && !surfaces[s] {
			return m, fmt.Errorf("unknown receiverSurface %q on %q", s, r.ID)
		}
	}
	return m, nil
}

func extractConditionOp(writes []Write) (ConditionOp, error) {
	var kind, ifaceType string
	var opMap map[string]any
	for _, w := range writes {
		switch w.Target {
		case "kind":
			kind, _ = w.Value.(string)
		case "interface.type":
			ifaceType, _ = w.Value.(string)
		case "interface.operations[]":
			opMap, _ = w.Value.(map[string]any)
		}
	}
	if kind != "kubernetes.api" || ifaceType != "api" || opMap == nil {
		return ConditionOp{}, fmt.Errorf("incomplete kubernetes.api condition writes")
	}
	verb, _ := opMap["verb"].(string)
	apiGroup, _ := opMap["apiGroup"].(string)
	apiVersion, _ := opMap["apiVersion"].(string)
	resource, _ := opMap["resource"].(string)
	scope, _ := opMap["scope"].(string)
	if verb == "" || apiVersion == "" || resource == "" || (scope != "namespaced" && scope != "cluster") {
		return ConditionOp{}, fmt.Errorf("invalid condition operation fields")
	}
	return ConditionOp{
		Verb:       verb,
		APIGroup:   apiGroup,
		APIVersion: apiVersion,
		Resource:   resource,
		Scope:      scope,
	}, nil
}

func WriteFileAtomic(path string, data []byte) error {
	dir := filepathDir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

func filepathDir(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' || path[i] == '\\' {
			if i == 0 {
				return path[:1]
			}
			return path[:i]
		}
	}
	return "."
}
