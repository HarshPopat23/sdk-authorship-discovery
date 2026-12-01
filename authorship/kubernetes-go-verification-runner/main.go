// Validates mapping/provenance contracts, discovers construction chains, and emits typed Go cases.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

func run(mappingPath, provPath, openAPIPath, sdkDir, explicitConstructor, outGo, outManifest, outChains string) error {
	mBytes, err := os.ReadFile(mappingPath)
	if err != nil {
		return err
	}
	pBytes, err := os.ReadFile(provPath)
	if err != nil {
		return err
	}
	oBytes, err := os.ReadFile(openAPIPath)
	if err != nil {
		return err
	}
	plan, err := ReadAndCrossValidatePlan(mBytes, pBytes, oBytes, sdkDir, explicitConstructor)
	if err != nil {
		return err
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
	mappingPath := flag.String("mapping", "../kubernetes-go-mapping-generator/results/runtimeconditions.sdk-mapping.yaml", "generated SDK mapping YAML")
	provPath := flag.String("provenance", "../kubernetes-go-mapping-generator/results/provenance.json", "generated provenance JSON")
	openAPIPath := flag.String("openapi", ".cache/core-v1.json", "pinned core-v1 OpenAPI v3 JSON")
	sdkDir := flag.String("sdk-dir", ".", "module directory for go/types SDK discovery")
	constructor := flag.String("constructor", DefaultConstructor, "explicit root constructor selection when multiple constructors are admissible")
	outGo := flag.String("out-go", "invoke/generated_cases.go", "generated Go invocation source")
	outManifest := flag.String("out-manifest", "results/cases.json", "generated case manifest JSON")
	outChains := flag.String("out-chains", "results/chains.json", "discovered construction-chain diagnostics JSON")
	flag.Parse()
	if err := run(*mappingPath, *provPath, *openAPIPath, *sdkDir, *constructor, *outGo, *outManifest, *outChains); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
