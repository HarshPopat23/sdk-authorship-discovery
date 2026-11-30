// Validates generated mapping/provenance contracts and emits typed SDK invocation code.
package main

import (
	"flag"
	"fmt"
	"os"
)

func run(mappingPath, provPath, openAPIPath, sdkDir, outGo, outManifest string) error {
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
	manifest, err := ReadAndCrossValidate(mBytes, pBytes, oBytes, sdkDir)
	if err != nil {
		return err
	}
	goBytes, err := GenerateGoCases(manifest)
	if err != nil {
		return err
	}
	manifestBytes, err := GenerateManifestJSON(manifest)
	if err != nil {
		return err
	}
	if err := WriteFileAtomic(outGo, goBytes); err != nil {
		return err
	}
	return WriteFileAtomic(outManifest, manifestBytes)
}

func main() {
	mappingPath := flag.String("mapping", "../kubernetes-go-mapping-generator/results/runtimeconditions.sdk-mapping.yaml", "generated SDK mapping YAML")
	provPath := flag.String("provenance", "../kubernetes-go-mapping-generator/results/provenance.json", "generated provenance JSON")
	openAPIPath := flag.String("openapi", ".cache/core-v1.json", "pinned core-v1 OpenAPI v3 JSON")
	sdkDir := flag.String("sdk-dir", ".", "module directory for go/types SDK validation")
	outGo := flag.String("out-go", "invoke/generated_cases.go", "generated Go invocation source")
	outManifest := flag.String("out-manifest", "results/cases.json", "generated case manifest JSON")
	flag.Parse()
	if err := run(*mappingPath, *provPath, *openAPIPath, *sdkDir, *outGo, *outManifest); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
