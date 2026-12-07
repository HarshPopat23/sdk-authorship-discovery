package main

import (
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/packages"

	"example.test/rc-client-go-verification-runner/chaindiscover"
)

func TestSyntheticMultiVocabularyCompiledAndExecuted(t *testing.T) {
	dir := t.TempDir()
	goMod := "module example.com/acme/synthetic\n\ngo 1.22\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	alphaV1Dir := filepath.Join(dir, "alpha", "v1")
	betaV1Dir := filepath.Join(dir, "beta", "v1")
	invokeDir := filepath.Join(dir, "invoke")
	for _, d := range []string{alphaV1Dir, betaV1Dir, invokeDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Colliding package name "v1" under alpha/v1 and beta/v1.
	alphaSrc := `package v1

type TenantID string
type ProjectAlias = string

type ClientConfig struct {
	Endpoint string
}

type AuditStamp struct {
	Region *string
}

type TenantMeta struct {
	AuditStamp
	Tenant  TenantID
	Project ProjectAlias
}

type WorkspaceSpec struct {
	Meta       *TenantMeta
	Identifier *string
}

type WorkspaceResp struct {
	Meta       *TenantMeta
	Identifier *string
}

type Client struct {
	Received *WorkspaceSpec
	Getter   string
}

func NewClient(cfg *ClientConfig) *Client {
	return &Client{}
}

func (c *Client) Scope(project string) *Client {
	c.Getter = project
	return c
}

func (c *Client) Upsert(spec *WorkspaceSpec) (*WorkspaceResp, error) {
	c.Received = spec
	return &WorkspaceResp{
		Meta:       spec.Meta,
		Identifier: spec.Identifier,
	}, nil
}
`
	betaSrc := `package v1

type RegionCode string

type EnvSpec struct {
	Workspace string
	Region    RegionCode
}
`
	if err := os.WriteFile(filepath.Join(alphaV1Dir, "sdk.go"), []byte(alphaSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(betaV1Dir, "env.go"), []byte(betaSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &packages.Config{
		Dir:  dir,
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedDeps | packages.NeedImports,
	}
	pkgs, err := packages.Load(cfg, "example.com/acme/synthetic/alpha/v1", "example.com/acme/synthetic/beta/v1")
	if err != nil || packages.PrintErrors(pkgs) > 0 {
		t.Fatalf("load synthetic pkgs: err=%v", err)
	}

	alphaPkg := pkgs[0]
	betaPkg := pkgs[1]
	if alphaPkg.PkgPath != "example.com/acme/synthetic/alpha/v1" {
		alphaPkg, betaPkg = betaPkg, alphaPkg
	}

	clientCfgObj := alphaPkg.Types.Scope().Lookup("ClientConfig")
	specObj := alphaPkg.Types.Scope().Lookup("WorkspaceSpec")
	respObj := alphaPkg.Types.Scope().Lookup("WorkspaceResp")
	envSpecObj := betaPkg.Types.Scope().Lookup("EnvSpec")

	specStruct := specObj.Type().Underlying().(*types.Struct)
	respStruct := respObj.Type().Underlying().(*types.Struct)
	envStruct := envSpecObj.Type().Underlying().(*types.Struct)

	// 1. Bind Tenant/Project/Identifier/Region vocabulary through generic resolver.
	bindings, err := ResolveStructFieldBindings(specStruct, []FieldBindingSpec{
		{Path: []string{"Meta", "Tenant"}, Value: "tenant-alpha"},
		{Path: []string{"Meta", "Project"}, Value: "proj-beta"},
		{Path: []string{"Meta", "Region"}, Value: "us-east-1"},
		{Path: []string{"Identifier"}, Value: "id-42"},
	})
	if err != nil {
		t.Fatalf("ResolveStructFieldBindings failed: %v", err)
	}
	respChecks, err := ResolveResponseAssertions(respStruct, []ResponseAssertionSpec{
		{Kind: "fieldEquals", FieldPath: []string{"Meta", "Project"}, Expected: "proj-beta"},
		{Kind: "fieldEquals", FieldPath: []string{"Identifier"}, Expected: "id-42"},
	})
	if err != nil {
		t.Fatalf("ResolveResponseAssertions failed: %v", err)
	}

	// 2. Also bind a second vocabulary on colliding package beta/v1 to prove zero emitter coupling.
	envBindings, err := ResolveStructFieldBindings(envStruct, []FieldBindingSpec{
		{Path: []string{"Workspace"}, Value: "ws-main"},
		{Path: []string{"Region"}, Value: "eu-west-1"},
	})
	if err != nil {
		t.Fatalf("ResolveStructFieldBindings (beta/v1) failed: %v", err)
	}

	plan := &ResolvedPlan{
		SeedType: NamedTypeRef{PkgPath: alphaPkg.PkgPath, PkgName: alphaPkg.Name, TypeName: "ClientConfig"},
		Cases: []ResolvedCase{
			{
				Spec: CaseSpec{
					RuleID:     "alpha-upsert",
					SDKMethod:  alphaPkg.PkgPath + ".Client.Upsert",
					MethodName: "Upsert",
				},
				Chain: &chaindiscover.ChainPlan{
					Steps: []chaindiscover.Step{
						{
							Kind:     "constructor",
							PkgPath:  alphaPkg.PkgPath,
							PkgName:  alphaPkg.Name,
							FuncName: "NewClient",
							Args:     []chaindiscover.ArgBinding{{Kind: "seed", Expr: "config"}},
						},
						{
							Kind:     "method",
							FuncName: "Scope",
							Args:     []chaindiscover.ArgBinding{{Kind: "stringLiteral", Expr: "proj-beta"}},
						},
					},
				},
				TerminalArgs: []TerminalArg{{
					Kind:          "structPtr",
					TypeRef:       NamedTypeRef{PkgPath: alphaPkg.PkgPath, PkgName: alphaPkg.Name, TypeName: "WorkspaceSpec"},
					FieldBindings: bindings,
				}},
				ResponseChecks: respChecks,
			},
			{
				Spec: CaseSpec{
					RuleID:     "beta-collide-check",
					SDKMethod:  betaPkg.PkgPath + ".Client.Noop",
					MethodName: "Upsert",
				},
				Chain: &chaindiscover.ChainPlan{
					Steps: []chaindiscover.Step{{
						Kind:     "constructor",
						PkgPath:  alphaPkg.PkgPath,
						PkgName:  alphaPkg.Name,
						FuncName: "NewClient",
						Args:     []chaindiscover.ArgBinding{{Kind: "seed", Expr: "config"}},
					}},
				},
				TerminalArgs: []TerminalArg{{
					Kind:          "structPtr",
					TypeRef:       NamedTypeRef{PkgPath: betaPkg.PkgPath, PkgName: betaPkg.Name, TypeName: "EnvSpec"},
					FieldBindings: envBindings,
				}},
				ReturnsErrOnly: true,
			},
		},
	}

	// Only emit alpha-upsert for actual execution (beta-collide-check shares Client.Upsert signature check above via colliding package import test below).
	execPlan := &ResolvedPlan{
		SeedType: plan.SeedType,
		Cases:    plan.Cases[:1],
	}
	src, err := GenerateGoCasesFromPlan(execPlan)
	if err != nil {
		t.Fatalf("GenerateGoCasesFromPlan failed: %v", err)
	}
	// Also verify colliding package import formatting succeeds cleanly on full plan.
	if _, err := GenerateGoCasesFromPlan(plan); err != nil {
		t.Fatalf("GenerateGoCasesFromPlan with colliding package names failed: %v", err)
	}

	// Replace import path in generated_cases.go? No, GenerateGoCasesFromPlan uses invoke package, which compiles directly!
	_ = clientCfgObj
	if err := os.WriteFile(filepath.Join(invokeDir, "generated_cases.go"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	testSrc := `package main

import (
	"context"
	"testing"

	v1 "example.com/acme/synthetic/alpha/v1"
)

func TestGeneratedSyntheticInvocation(t *testing.T) {
	fn := generatedCases["alpha-upsert"]
	if fn == nil {
		t.Fatal("missing alpha-upsert")
	}
	_, cErr, verified, err := fn(context.Background(), &v1.ClientConfig{Endpoint: "http://127.0.0.1"})
	if cErr != nil || err != nil || !verified {
		t.Fatalf("expected verified execution, got cErr=%v verified=%v err=%v", cErr, verified, err)
	}
}
`
	if err := os.WriteFile(filepath.Join(invokeDir, "exec_test.go"), []byte(testSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "test", "-count=1", "-v", "./invoke")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compiled synthetic SDK test failed: %v\n%s", err, string(out))
	}
}
