package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

const ExtensionID = "https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml"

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

type MappingMetadata struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
}

type MappingSDK struct {
	Ecosystem string `yaml:"ecosystem"`
	Package   string `yaml:"package"`
	Language  string `yaml:"language"`
}

type MappingExtension struct {
	ID string `yaml:"id"`
}

type Mapping struct {
	APIVersion string           `yaml:"apiVersion"`
	Kind       string           `yaml:"kind"`
	Metadata   MappingMetadata  `yaml:"metadata"`
	SDK        MappingSDK       `yaml:"sdk"`
	Extension  MappingExtension `yaml:"extension"`
	Rules      []Rule           `yaml:"rules"`
}

type Provenance struct {
	SDKModule        string             `json:"sdkModule"`
	SDKVersion       string             `json:"sdkVersion"`
	Modules          []ModuleRecord     `json:"modules"`
	OpenAPIURL       string             `json:"openapiUrl"`
	OpenAPISHA256    string             `json:"openapiSha256"`
	ExtensionID      string             `json:"extensionId"`
	Note             string             `json:"note"`
	MatchedContracts []MatchedOperation `json:"matchedContracts"`
}

type ResourceCoverage struct {
	Resource string   `json:"resource"`
	Scope    string   `json:"scope"`
	Getter   string   `json:"getter"`
	Verbs    []string `json:"verbs"`
	RuleIDs  []string `json:"ruleIds"`
}

type Coverage struct {
	DiscoveredCoreInterfaceMethods int                `json:"discoveredCoreInterfaceMethods"`
	GeneratedGetterRules           int                `json:"generatedGetterRules"`
	GeneratedMethodRules           int                `json:"generatedMethodRules"`
	TotalRules                     int                `json:"totalRules"`
	OpenAPIPathCount               int                `json:"openapiPathCount"`
	OpenAPIOperationCount          int                `json:"openapiOperationCount"`
	Resources                      []ResourceCoverage `json:"resources"`
	ExcludedInterfaceMethods       []ExcludedItem     `json:"excludedInterfaceMethods"`
	ExcludedMethods                []ExcludedItem     `json:"excludedMethods"`
	InvalidOpenAPIRoutes           []ExcludedItem     `json:"invalidOpenapiRoutes"`
}

func BuildArtifacts(surface *SDKSurface, index *OpenAPIIndex, joined *JoinResult) (*Mapping, *Provenance, *Coverage, error) {
	m := &Mapping{
		APIVersion: "runtimeconditions.io/sdk-mapping/v1alpha1",
		Kind:       "RuntimeConditionsSDKMapping",
		Metadata: MappingMetadata{
			Name:    "client-go.kubernetes-api",
			Version: "0.1.0",
		},
		SDK: MappingSDK{
			Ecosystem: "go",
			Package:   ExpectedSDKModule,
			Language:  "go",
		},
		Extension: MappingExtension{
			ID: ExtensionID,
		},
	}

	m.Rules = append(m.Rules, Rule{
		ID: "core-client",
		Match: Match{
			Method: Method{
				Receiver: TypeRef{
					Package: ClientsetPkg,
					Name:    "Clientset",
					Pointer: true,
				},
				Name:          "CoreV1",
				ArgumentCount: 0,
				Root:          true,
			},
		},
		Produces: &Produces{Surface: "core-client"},
	})

	byGetter := map[string][]MatchedOperation{}
	var getterKeys []string
	for _, op := range joined.Matched {
		if _, ok := byGetter[op.SDK.GetterName]; !ok {
			getterKeys = append(getterKeys, op.SDK.GetterName)
		}
		byGetter[op.SDK.GetterName] = append(byGetter[op.SDK.GetterName], op)
	}
	sort.Slice(getterKeys, func(i, j int) bool {
		return byGetter[getterKeys[i]][0].OpenAPI.Resource < byGetter[getterKeys[j]][0].OpenAPI.Resource
	})

	var resources []ResourceCoverage
	getterCount := 0
	for _, getterName := range getterKeys {
		ops := byGetter[getterName]
		first := ops[0]
		getterRule := Rule{
			ID: first.SurfaceID,
			Match: Match{
				Method: Method{
					Receiver: TypeRef{
						Package: CoreV1TypedPkg,
						Name:    "CoreV1Interface",
					},
					Name:            getterName,
					ReceiverSurface: "core-client",
				},
			},
			Produces: &Produces{Surface: first.SurfaceID},
		}
		if first.SDK.Scope == "namespaced" {
			getterRule.Match.Method.ArgumentCount = 1
			getterRule.Match.Method.Arguments = []Argument{
				{Position: 0, Kind: "nonEmptyString"},
			}
		} else {
			getterRule.Match.Method.ArgumentCount = 0
		}
		m.Rules = append(m.Rules, getterRule)
		getterCount++

		rc := ResourceCoverage{
			Resource: first.OpenAPI.Resource,
			Scope:    first.OpenAPI.Scope,
			Getter:   getterName,
		}
		for _, op := range ops {
			term := Rule{
				ID: op.RuleID,
				Match: Match{
					Method: Method{
						Receiver: TypeRef{
							Package: CoreV1TypedPkg,
							Name:    op.SDK.InterfaceName,
						},
						Name:            op.SDK.MethodName,
						ReceiverSurface: op.SurfaceID,
					},
				},
				Condition: &Condition{
					Writes: []Write{
						{Target: "kind", Value: "kubernetes.api"},
						{Target: "interface.type", Value: "api"},
						{
							Target: "interface.operations[]",
							Value: map[string]any{
								"verb":       op.OpenAPI.Action,
								"apiGroup":   "",
								"apiVersion": "v1",
								"resource":   op.OpenAPI.Resource,
								"scope":      op.OpenAPI.Scope,
							},
						},
					},
				},
			}
			if op.SDK.MethodName == "List" {
				term.Match.Method.ArgumentCount = 2
				term.Match.Method.Arguments = []Argument{
					{
						Position: 1,
						Kind:     "emptyComposite",
						Type:     &TypeRef{Package: MetaV1Pkg, Name: "ListOptions"},
					},
				}
			} else {
				term.Match.Method.ArgumentCount = 3
				term.Match.Method.Arguments = []Argument{
					{
						Position: 1,
						Kind:     "nonEmptyString",
					},
					{
						Position: 2,
						Kind:     "emptyComposite",
						Type:     &TypeRef{Package: MetaV1Pkg, Name: "GetOptions"},
					},
				}
			}
			m.Rules = append(m.Rules, term)
			rc.Verbs = append(rc.Verbs, op.OpenAPI.Action)
			rc.RuleIDs = append(rc.RuleIDs, op.RuleID)
		}
		resources = append(resources, rc)
	}

	if err := ValidateMappingStrict(m); err != nil {
		return nil, nil, nil, err
	}

	prov := &Provenance{
		SDKModule:        ExpectedSDKModule,
		SDKVersion:       ExpectedSDKVersion,
		Modules:          surface.Modules,
		OpenAPIURL:       ExpectedOpenAPIURL,
		OpenAPISHA256:    index.SHA256,
		ExtensionID:      ExtensionID,
		Note:             "Generated candidate mappings from go/types + OpenAPI v3 contracts; not behavioural verification of every generated method.",
		MatchedContracts: joined.Matched,
	}

	cov := &Coverage{
		DiscoveredCoreInterfaceMethods: getterCount + len(joined.ExcludedGetters),
		GeneratedGetterRules:           getterCount,
		GeneratedMethodRules:           len(joined.Matched),
		TotalRules:                     len(m.Rules),
		OpenAPIPathCount:               index.PathCount,
		OpenAPIOperationCount:          index.OperationCount,
		Resources:                      resources,
		ExcludedInterfaceMethods:       nonNil(joined.ExcludedGetters),
		ExcludedMethods:                nonNil(joined.ExcludedMethods),
		InvalidOpenAPIRoutes:           nonNil(index.InvalidMetadata),
	}

	return m, prov, cov, nil
}

func nonNil[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}

func ValidateMappingStrict(m *Mapping) error {
	raw, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	var decoded Mapping
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&decoded); err != nil {
		return fmt.Errorf("strict YAML decode: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return fmt.Errorf("expected single YAML document")
	}

	if decoded.APIVersion != "runtimeconditions.io/sdk-mapping/v1alpha1" ||
		decoded.Kind != "RuntimeConditionsSDKMapping" ||
		decoded.Metadata.Name == "" || decoded.Metadata.Version == "" ||
		decoded.SDK.Ecosystem != "go" || decoded.SDK.Language != "go" ||
		decoded.SDK.Package == "" || decoded.Extension.ID == "" {
		return fmt.Errorf("invalid mapping metadata")
	}

	ids := map[string]bool{}
	surfaces := map[string]bool{}
	selectors := map[string]bool{}
	for _, r := range decoded.Rules {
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
				return fmt.Errorf("invalid root rule %s", r.ID)
			}
		} else if x.ReceiverSurface == "" {
			return fmt.Errorf("missing receiverSurface on %s", r.ID)
		}
		selKey := fmt.Sprintf("%v/%s/%s", x.Receiver, x.Name, x.ReceiverSurface)
		if selectors[selKey] {
			return fmt.Errorf("ambiguous selector %s", r.ID)
		}
		selectors[selKey] = true
		if r.Produces != nil {
			s := r.Produces.Surface
			if s == "" || surfaces[s] {
				return fmt.Errorf("invalid or duplicate produced surface %q", s)
			}
			surfaces[s] = true
		}
	}
	for _, r := range decoded.Rules {
		if s := r.Match.Method.ReceiverSurface; s != "" && !surfaces[s] {
			return fmt.Errorf("unknown receiverSurface %q on %s", s, r.ID)
		}
	}
	return nil
}

func WriteArtifactsAtomic(outDir string, m *Mapping, prov *Provenance, cov *Coverage) error {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}
	yamlBytes, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	provBytes, err := json.MarshalIndent(prov, "", "  ")
	if err != nil {
		return err
	}
	covBytes, err := json.MarshalIndent(cov, "", "  ")
	if err != nil {
		return err
	}

	files := []struct {
		name string
		data []byte
	}{
		{"runtimeconditions.sdk-mapping.yaml", yamlBytes},
		{"provenance.json", append(provBytes, '\n')},
		{"coverage.json", append(covBytes, '\n')},
	}

	var staged []string
	cleanup := func() {
		for _, p := range staged {
			_ = os.Remove(p)
		}
	}

	for _, f := range files {
		tmp, err := os.CreateTemp(outDir, f.name+".tmp-*")
		if err != nil {
			cleanup()
			return err
		}
		tmpPath := tmp.Name()
		staged = append(staged, tmpPath)
		if _, err := tmp.Write(f.data); err != nil {
			_ = tmp.Close()
			cleanup()
			return err
		}
		if err := tmp.Close(); err != nil {
			cleanup()
			return err
		}
	}

	for i, f := range files {
		target := filepath.Join(outDir, f.name)
		if err := os.Rename(staged[i], target); err != nil {
			cleanup()
			return err
		}
	}
	return nil
}
