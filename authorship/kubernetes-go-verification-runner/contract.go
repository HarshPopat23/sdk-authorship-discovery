package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/token"
	"go/types"
	"io"
	"os"
	"sort"

	"golang.org/x/tools/go/packages"
	"gopkg.in/yaml.v3"
)

const (
	ExpectedSDKModule     = "k8s.io/client-go"
	ExpectedSDKVersion    = "v0.36.2"
	ExpectedOpenAPISHA256 = "a3cbb14c08e7832e80776e717a5658a178dccb3562cc5c1238193634b6985ff8"
	ClientsetPkg          = "k8s.io/client-go/kubernetes"
	CoreV1TypedPkg        = "k8s.io/client-go/kubernetes/typed/core/v1"
	CoreV1APIPkg          = "k8s.io/api/core/v1"
	MetaV1Pkg             = "k8s.io/apimachinery/pkg/apis/meta/v1"
	FixtureNamespace      = "demo"
	FixtureObjectName     = "fixture-item"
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
	RuleID      string      `json:"ruleId"`
	SDKMethod   string      `json:"sdkMethod"`
	Getter      string      `json:"getter"`
	Interface   string      `json:"interface"`
	Scope       string      `json:"scope"`
	Verb        string      `json:"verb"`
	MethodName  string      `json:"methodName"`
	Resource    string      `json:"resource"`
	ObjectName  string      `json:"objectName"`
	OperationID string      `json:"operationId"`
	OpenAPIPath string      `json:"openapiPath"`
	Namespace   string      `json:"namespace,omitempty"`
	FixtureName string      `json:"fixtureName,omitempty"`
	Condition   ConditionOp `json:"condition"`
}

type CaseManifest struct {
	SDKModule     string     `json:"sdkModule"`
	SDKVersion    string     `json:"sdkVersion"`
	OpenAPISHA256 string     `json:"openapiSha256"`
	ExtensionID   string     `json:"extensionId"`
	Cases         []CaseSpec `json:"cases"`
}

func ReadAndCrossValidate(mappingBytes, provBytes, openAPIBytes []byte, sdkDir string) (*CaseManifest, error) {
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

	if prov.SDKModule != ExpectedSDKModule || m.SDK.Package != prov.SDKModule {
		return nil, fmt.Errorf("SDK module mismatch: mapping=%q provenance=%q", m.SDK.Package, prov.SDKModule)
	}
	if prov.SDKVersion != ExpectedSDKVersion {
		return nil, fmt.Errorf("unexpected SDK version %q != %q", prov.SDKVersion, ExpectedSDKVersion)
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
			RuleID:      id,
			SDKMethod:   fmt.Sprintf("%s.%s.%s", CoreV1TypedPkg, c.SDK.InterfaceName, c.SDK.MethodName),
			Getter:      c.SDK.GetterName,
			Interface:   c.SDK.InterfaceName,
			Scope:       c.SDK.Scope,
			Verb:        condOp.Verb,
			MethodName:  c.SDK.MethodName,
			Resource:    condOp.Resource,
			ObjectName:  c.SDK.ObjectName,
			OperationID: c.OpenAPI.OperationID,
			OpenAPIPath: c.OpenAPI.Path,
			Condition:   condOp,
		}
		if c.SDK.Scope == "namespaced" {
			spec.Namespace = FixtureNamespace
		}
		if c.SDK.MethodName == "Get" {
			spec.FixtureName = FixtureObjectName
		}
		cases = append(cases, spec)
	}

	if sdkDir != "" {
		if err := validateCasesAgainstSDKTypes(sdkDir, cases); err != nil {
			return nil, err
		}
	}

	return &CaseManifest{
		SDKModule:     prov.SDKModule,
		SDKVersion:    prov.SDKVersion,
		OpenAPISHA256: prov.OpenAPISHA256,
		ExtensionID:   prov.ExtensionID,
		Cases:         cases,
	}, nil
}

func validateCasesAgainstSDKTypes(sdkDir string, cases []CaseSpec) error {
	cfg := &packages.Config{
		Dir:  sdkDir,
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedDeps | packages.NeedImports | packages.NeedModule,
	}
	pkgs, err := packages.Load(cfg, ClientsetPkg, CoreV1TypedPkg, CoreV1APIPkg, MetaV1Pkg)
	if err != nil {
		return fmt.Errorf("load sdk packages: %w", err)
	}
	if len(pkgs) == 0 || packages.PrintErrors(pkgs) > 0 {
		return fmt.Errorf("sdk package loading failed")
	}
	byPath := map[string]*packages.Package{}
	modules := map[string]*packages.Module{}
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		byPath[p.PkgPath] = p
		if p.Module != nil {
			modules[p.Module.Path] = p.Module
		}
	})
	for _, modPath := range []string{"k8s.io/api", "k8s.io/apimachinery", "k8s.io/client-go"} {
		mod, ok := modules[modPath]
		if !ok || mod.Replace != nil || mod.Version != ExpectedSDKVersion {
			return fmt.Errorf("invalid module %s", modPath)
		}
	}

	coreTyped := byPath[CoreV1TypedPkg]
	if coreTyped == nil || coreTyped.Types == nil {
		return fmt.Errorf("missing %s", CoreV1TypedPkg)
	}
	coreIfaceObj := coreTyped.Types.Scope().Lookup("CoreV1Interface")
	if coreIfaceObj == nil {
		return fmt.Errorf("CoreV1Interface not found")
	}
	coreIface := coreIfaceObj.Type().Underlying().(*types.Interface)
	coreIface.Complete()
	coreMset := types.NewMethodSet(coreIfaceObj.Type())

	for _, c := range cases {
		getterSel := coreMset.Lookup(nil, c.Getter)
		if getterSel == nil {
			return fmt.Errorf("getter %s not found on CoreV1Interface", c.Getter)
		}
		getterSig := getterSel.Type().(*types.Signature)
		wantParams := 0
		if c.Scope == "namespaced" {
			wantParams = 1
		}
		if getterSig.Params().Len() != wantParams || getterSig.Results().Len() != 1 {
			return fmt.Errorf("getter %s signature mismatch for scope %s", c.Getter, c.Scope)
		}
		resNamed, ok := types.Unalias(getterSig.Results().At(0).Type()).(*types.Named)
		if !ok || resNamed.Obj().Name() != c.Interface {
			return fmt.Errorf("getter %s returns %v, expected %s", c.Getter, getterSig.Results().At(0).Type(), c.Interface)
		}
		resIface := resNamed.Underlying().(*types.Interface)
		resIface.Complete()
		mSel := types.NewMethodSet(resNamed).Lookup(nil, c.MethodName)
		if mSel == nil {
			return fmt.Errorf("method %s.%s not found", c.Interface, c.MethodName)
		}
	}
	return nil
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
