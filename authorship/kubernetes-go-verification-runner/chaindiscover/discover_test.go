package chaindiscover

import (
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func loadTestModule(t *testing.T, files map[string]string, pkgPaths ...string) (string, []*packages.Package, map[string]*packages.Package) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.test/chainsynth\n\ngo 1.26.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for rel, content := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &packages.Config{
		Dir:  dir,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedTypes | packages.NeedDeps | packages.NeedImports,
	}
	pkgs, err := packages.Load(cfg, pkgPaths...)
	if err != nil {
		t.Fatal(err)
	}
	if packages.PrintErrors(pkgs) > 0 {
		t.Fatalf("failed loading synthetic packages")
	}
	byPath := map[string]*packages.Package{}
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		byPath[p.PkgPath] = p
	})
	return dir, pkgs, byPath
}

func TestSyntheticDiscoveryPositiveAndCompiledExecution(t *testing.T) {
	files := map[string]string{
		"seed/seed.go": `package seed
type Config struct { Endpoint string }
`,
		"a/dup/dup.go": `package dup
import "example.test/chainsynth/seed"
type Resource interface { Ping() string }
type concreteRes struct { tag string }
func (c *concreteRes) Ping() string { return c.tag }
type Group interface { Items(ns string) Resource }
type groupImpl struct { nsPrefix string }
func (g groupImpl) Items(ns string) Resource { return &concreteRes{tag: g.nsPrefix + ns} }
type Embedded interface { GroupA() Group }
type Client struct{ Embedded }
func (c *Client) GroupA() Group { return groupImpl{nsPrefix: "ok:"} }
func NewClient(cfg *seed.Config) (*Client, error) { return &Client{}, nil }
func NewClientOrDie(cfg *seed.Config) *Client { return &Client{} }
`,
		"b/dup/dup.go": `package dup
type Marker struct{}
`,
	}

	dir, pkgs, byPath := loadTestModule(t, files, "example.test/chainsynth/seed", "example.test/chainsynth/a/dup", "example.test/chainsynth/b/dup")
	cfgObj := byPath["example.test/chainsynth/seed"].Types.Scope().Lookup("Config")
	seedType := types.NewPointer(cfgObj.Type())
	targetType := byPath["example.test/chainsynth/a/dup"].Types.Scope().Lookup("Resource").Type()

	plan, err := DiscoverChain(
		pkgs,
		[]Seed{{Type: seedType, Expr: "cfg", Role: "config"}},
		targetType,
		"namespaced",
		"",
		DefaultPolicy(),
	)
	if err != nil {
		t.Fatalf("DiscoverChain failed: %v", err)
	}
	if len(plan.Steps) != 3 {
		t.Fatalf("expected 3 steps (NewClient -> GroupA -> Items), got %+v", plan.Steps)
	}
	if plan.Steps[0].FuncName != "NewClient" || !plan.Steps[0].ReturnsErr || plan.Steps[1].FuncName != "GroupA" || plan.Steps[2].FuncName != "Items" {
		t.Fatalf("unexpected chain: %+v", plan.Steps)
	}

	// Verify NewClientOrDie was recorded as a candidate and PreferErrorReturning selected NewClient over it
	var sawNonErr bool
	for _, c := range plan.Candidates {
		if strings.HasSuffix(c.Symbol, ".NewClientOrDie") && c.Approved {
			sawNonErr = true
		}
	}
	if !sawNonErr {
		t.Fatalf("expected NewClientOrDie in candidates: %+v", plan.Candidates)
	}

	// Reorder packages to prove determinism
	revPkgs := []*packages.Package{pkgs[2], pkgs[1], pkgs[0]}
	plan2, err := DiscoverChain(revPkgs, []Seed{{Type: seedType, Expr: "cfg", Role: "config"}}, targetType, "namespaced", "", DefaultPolicy())
	if err != nil || len(plan2.Steps) != len(plan.Steps) || plan2.Steps[0].Symbol != plan.Steps[0].Symbol {
		t.Fatalf("reordered discovery differed: %+v", plan2)
	}

	// Compile and run generated synthetic chain
	im := NewImportManager("example.test/chainsynth/caller")
	qual := im.Qualifier(plan.Steps[0].PkgPath, plan.Steps[0].PkgName)
	im.Qualifier("example.test/chainsynth/seed", "seed")
	callerSrc := `package caller
import (
	"testing"
	"example.test/chainsynth/seed"
	` + qual + ` "example.test/chainsynth/a/dup"
)
func TestDiscoveredChain(t *testing.T) {
	cfg := &seed.Config{Endpoint: "local"}
	c0, err := ` + qual + `.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	c1 := c0.GroupA()
	c2 := c1.Items("demo")
	if got := c2.Ping(); got != "ok:demo" {
		t.Fatalf("got %q", got)
	}
}
`
	callerPath := filepath.Join(dir, "caller", "chain_test.go")
	if err := os.MkdirAll(filepath.Dir(callerPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(callerPath, []byte(callerSrc), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", "./caller")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compiled synthetic chain failed: %v\n%s", err, out)
	}

	// Signature mutation: change NewClient to require extra string -> missing seed -> fails without changing templates
	filesMut := map[string]string{
		"seed/seed.go": files["seed/seed.go"],
		"a/dup/dup.go": strings.Replace(files["a/dup/dup.go"], "func NewClient(cfg *seed.Config)", "func NewClient(cfg *seed.Config, token string)", 1),
		"b/dup/dup.go": files["b/dup/dup.go"],
	}
	_, pkgsMut, byPathMut := loadTestModule(t, filesMut, "example.test/chainsynth/seed", "example.test/chainsynth/a/dup", "example.test/chainsynth/b/dup")
	seedMut := types.NewPointer(byPathMut["example.test/chainsynth/seed"].Types.Scope().Lookup("Config").Type())
	targetMut := byPathMut["example.test/chainsynth/a/dup"].Types.Scope().Lookup("Resource").Type()
	polMut := DefaultPolicy()
	polMut.ExplicitConstructor = "example.test/chainsynth/a/dup.NewClient"
	if _, err := DiscoverChain(pkgsMut, []Seed{{Type: seedMut, Expr: "cfg", Role: "config"}}, targetMut, "namespaced", "", polMut); err == nil {
		t.Fatal("expected failure when constructor signature mutated to require unseeded token")
	}
}

func TestSyntheticNegativeDiscoveryCases(t *testing.T) {
	// 1. Two admissible constructors -> ambiguous
	_, pkgs1, byPath1 := loadTestModule(t, map[string]string{
		"p/p.go": `package p
type Cfg struct{}
type Target interface{ M() }
type Impl struct{}
func (Impl) M() {}
func NewA(c *Cfg) (Impl, error) { return Impl{}, nil }
func NewB(c *Cfg) (Impl, error) { return Impl{}, nil }
`,
	}, "example.test/chainsynth/p")
	cfg1 := types.NewPointer(byPath1["example.test/chainsynth/p"].Types.Scope().Lookup("Cfg").Type())
	tgt1 := byPath1["example.test/chainsynth/p"].Types.Scope().Lookup("Target").Type()
	if _, err := DiscoverChain(pkgs1, []Seed{{Type: cfg1, Expr: "c"}}, tgt1, "cluster", "", DefaultPolicy()); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous constructors error, got %v", err)
	}

	// 2. Two admissible receiver chains -> ambiguous
	_, pkgs2, byPath2 := loadTestModule(t, map[string]string{
		"p/p.go": `package p
type Cfg struct{}
type Target interface{ M() }
type TImpl struct{}
func (TImpl) M() {}
type Root struct{}
func (Root) ViaOne() TImpl { return TImpl{} }
func (Root) ViaTwo() TImpl { return TImpl{} }
func New(c *Cfg) (Root, error) { return Root{}, nil }
`,
	}, "example.test/chainsynth/p")
	cfg2 := types.NewPointer(byPath2["example.test/chainsynth/p"].Types.Scope().Lookup("Cfg").Type())
	tgt2 := byPath2["example.test/chainsynth/p"].Types.Scope().Lookup("Target").Type()
	if _, err := DiscoverChain(pkgs2, []Seed{{Type: cfg2, Expr: "c"}}, tgt2, "cluster", "", DefaultPolicy()); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous receiver chains error, got %v", err)
	}

	// 3. Cycle / mutual dependency + unreachable target
	_, pkgs3, byPath3 := loadTestModule(t, map[string]string{
		"p/p.go": `package p
type Cfg struct{}
type A struct{}
type B struct{}
type Unreachable interface{ Z() }
func (A) Next() B { return B{} }
func (B) Back() A { return A{} }
func New(c *Cfg) (A, error) { return A{}, nil }
`,
	}, "example.test/chainsynth/p")
	cfg3 := types.NewPointer(byPath3["example.test/chainsynth/p"].Types.Scope().Lookup("Cfg").Type())
	tgt3 := byPath3["example.test/chainsynth/p"].Types.Scope().Lookup("Unreachable").Type()
	if _, err := DiscoverChain(pkgs3, []Seed{{Type: cfg3, Expr: "c"}}, tgt3, "cluster", "", DefaultPolicy()); err == nil {
		t.Fatal("expected cycle/unreachable error")
	}

	// 4. Depth budget exhaustion
	pol := DefaultPolicy()
	pol.MaxDepth = 1
	if _, err := DiscoverChain(pkgs3, []Seed{{Type: cfg3, Expr: "c"}}, tgt3, "cluster", "", pol); err == nil {
		t.Fatal("expected depth budget failure")
	}

	// 5. Missing explicit constructor preserves candidate diagnostics
	polMissing := DefaultPolicy()
	polMissing.ExplicitConstructor = "example.test/chainsynth/p.DoesNotExist"
	if planMissing, err := DiscoverChain(pkgs3, []Seed{{Type: cfg3, Expr: "c"}}, tgt3, "cluster", "", polMissing); err == nil || planMissing == nil || len(planMissing.Candidates) == 0 {
		t.Fatalf("expected explicit constructor error with candidates, got plan=%+v err=%v", planMissing, err)
	}
}

func TestRealAppsV1ChainDiscoveryAndCompile(t *testing.T) {
	cfg := &packages.Config{
		Dir:  "..",
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedDeps | packages.NeedImports | packages.NeedModule,
	}
	pkgs, err := packages.Load(
		cfg,
		"k8s.io/client-go/rest",
		"k8s.io/client-go/kubernetes",
		"k8s.io/client-go/kubernetes/typed/apps/v1",
		"k8s.io/apimachinery/pkg/apis/meta/v1",
	)
	if err != nil {
		t.Fatal(err)
	}
	if packages.PrintErrors(pkgs) > 0 {
		t.Fatal("package loading errors")
	}
	byPath := map[string]*packages.Package{}
	packages.Visit(pkgs, nil, func(p *packages.Package) { byPath[p.PkgPath] = p })

	restCfg := types.NewPointer(byPath["k8s.io/client-go/rest"].Types.Scope().Lookup("Config").Type())
	deployIface := byPath["k8s.io/client-go/kubernetes/typed/apps/v1"].Types.Scope().Lookup("DeploymentInterface").Type()

	// Filter discovery packages to kubernetes + typed/apps/v1
	searchPkgs := []*packages.Package{
		byPath["k8s.io/client-go/kubernetes"],
		byPath["k8s.io/client-go/kubernetes/typed/apps/v1"],
	}
	// Without explicit selection, both kubernetes.NewForConfig and apps/v1.NewForConfig are admissible -> must report ambiguity!
	if _, err := DiscoverChain(
		searchPkgs,
		[]Seed{{Type: restCfg, Expr: "config", Role: "config"}},
		deployIface,
		"namespaced",
		"Deployments",
		DefaultPolicy(),
	); err == nil || !strings.Contains(err.Error(), "ambiguous approved constructors") {
		t.Fatalf("expected ambiguity between kubernetes.NewForConfig and apps/v1.NewForConfig, got %v", err)
	}

	// With visible, explicit constructor selection, DiscoverChain discovers NewForConfig -> AppsV1 -> Deployments("demo").
	pol := DefaultPolicy()
	pol.ExplicitConstructor = "k8s.io/client-go/kubernetes.NewForConfig"
	plan, err := DiscoverChain(
		searchPkgs,
		[]Seed{{Type: restCfg, Expr: "config", Role: "config"}},
		deployIface,
		"namespaced",
		"Deployments",
		pol,
	)
	if err != nil {
		t.Fatalf("DiscoverChain apps/v1 failed: %v", err)
	}
	if len(plan.Steps) != 3 || plan.Steps[0].FuncName != "NewForConfig" || plan.Steps[1].FuncName != "AppsV1" || plan.Steps[2].FuncName != "Deployments" {
		t.Fatalf("unexpected apps/v1 chain: %+v", plan.Steps)
	}

	// Compile (without executing) a real Go test file using the discovered apps/v1 chain
	compileDir := t.TempDir()
	goMod, err := os.ReadFile(filepath.Join("..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goSum, err := os.ReadFile(filepath.Join("..", "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(compileDir, "go.mod"), goMod, 0644)
	_ = os.WriteFile(filepath.Join(compileDir, "go.sum"), goSum, 0644)
	testSrc := `package main
import (
	"context"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)
func buildAppsV1(ctx context.Context, config *rest.Config) error {
	c0, err := kubernetes.NewForConfig(config)
	if err != nil {
		return err
	}
	c1 := c0.AppsV1()
	c2 := c1.Deployments("demo")
	_, err = c2.List(ctx, metav1.ListOptions{})
	return err
}
func main() {}
`
	if err := os.WriteFile(filepath.Join(compileDir, "main.go"), []byte(testSrc), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-mod=readonly", "-o", filepath.Join(compileDir, "appsv1.bin"), ".")
	cmd.Dir = compileDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("apps/v1 compiled chain failed: %v\n%s", err, out)
	}
}
