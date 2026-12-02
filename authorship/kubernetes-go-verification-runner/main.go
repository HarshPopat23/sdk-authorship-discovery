// Validates mapping/provenance contracts, discovers construction chains, and emits typed Go cases.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
)

func run(mappingPath, provPath, openAPIPath, sdkDir, sdkPkgsCSV, explicitConstructor, extensionID, outGo, outManifest, outChains string) error {
	oBytes, err := os.ReadFile(openAPIPath)
	if err != nil {
		return err
	}

	var plan *ResolvedPlan
	if mappingPath != "" || provPath != "" {
		if mappingPath == "" || provPath == "" {
			return fmt.Errorf("both --mapping and --provenance must be provided together")
		}
		mBytes, err := os.ReadFile(mappingPath)
		if err != nil {
			return err
		}
		pBytes, err := os.ReadFile(provPath)
		if err != nil {
			return err
		}
		plan, err = ReadAndCrossValidatePlan(mBytes, pBytes, oBytes, sdkDir, explicitConstructor)
		if err != nil {
			return err
		}
	} else {
		var sdkPkgs []string
		for _, p := range strings.Split(sdkPkgsCSV, ",") {
			if p = strings.TrimSpace(p); p != "" {
				sdkPkgs = append(sdkPkgs, p)
			}
		}
		plan, err = DiscoverPlanFromSDK(oBytes, sdkDir, sdkPkgs, explicitConstructor, extensionID)
		if err != nil {
			return err
		}
	}

	goBytes, err := GenerateGoCasesFromPlan(plan)
	if err != nil {
		return err
	}
	manifestBytes, err := GenerateManifestJSON(plan.Manifest)
	if err != nil {
		return err
	}
	if err := WriteFileAtomic(outGo, goBytes); err != nil {
		return err
	}
	if err := WriteFileAtomic(outManifest, manifestBytes); err != nil {
		return err
	}
	if outChains != "" && plan.Diagnostics != nil {
		b, err := json.MarshalIndent(plan.Diagnostics, "", "  ")
		if err != nil {
			return err
		}
		if err := WriteFileAtomic(outChains, append(b, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	mappingPath := flag.String("mapping", "", "optional pre-authored SDK mapping YAML (contract verification mode)")
	provPath := flag.String("provenance", "", "optional provenance JSON (required with --mapping)")
	openAPIPath := flag.String("openapi", ".cache/core-v1.json", "pinned OpenAPI v3 JSON")
	sdkDir := flag.String("sdk-dir", ".", "module directory for go/types SDK discovery")
	sdkPkgs := flag.String("sdk-pkg", "k8s.io/client-go/kubernetes,k8s.io/client-go/kubernetes/typed/core/v1", "comma-separated Go SDK packages for direct discovery")
	constructor := flag.String("constructor", "k8s.io/client-go/kubernetes.NewForConfig", "explicit root constructor selection when multiple constructors are admissible")
	extensionID := flag.String("extension-id", "https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml", "target Runtime Conditions extension ID")
	outGo := flag.String("out-go", "invoke/generated_cases.go", "generated Go invocation source")
	outManifest := flag.String("out-manifest", "results/cases.json", "generated case manifest JSON")
	outChains := flag.String("out-chains", "results/chains.json", "discovered construction-chain diagnostics JSON")
	flag.Parse()
	if err := run(*mappingPath, *provPath, *openAPIPath, *sdkDir, *sdkPkgs, *constructor, *extensionID, *outGo, *outManifest, *outChains); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
