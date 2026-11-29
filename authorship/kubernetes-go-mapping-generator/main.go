// Generates candidate RuntimeConditionsSDKMapping rules for core/v1 client-go List and Get.
package main

import (
	"flag"
	"fmt"
	"os"
)

func run(sdkDir, openAPIPath, outDir string) error {
	raw, err := os.ReadFile(openAPIPath)
	if err != nil {
		return fmt.Errorf("read OpenAPI input: %w", err)
	}
	index, err := ParseAndIndexOpenAPI(raw, ExpectedOpenAPISHA256)
	if err != nil {
		return err
	}
	surface, err := LoadSDK(sdkDir)
	if err != nil {
		return err
	}
	joined := JoinSurfaceAndOpenAPI(surface, index)
	mapping, prov, cov, err := BuildArtifacts(surface, index, joined)
	if err != nil {
		return err
	}
	return WriteArtifactsAtomic(outDir, mapping, prov, cov)
}

func main() {
	sdkDir := flag.String("sdk-dir", ".", "module directory for loading k8s.io/client-go")
	openAPI := flag.String("openapi", ".cache/core-v1.json", "pinned core-v1 OpenAPI v3 JSON")
	outDir := flag.String("out", "results", "output directory for mapping, provenance, and coverage")
	flag.Parse()
	if err := run(*sdkDir, *openAPI, *outDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
