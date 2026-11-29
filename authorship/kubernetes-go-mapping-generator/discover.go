package main

import (
	"fmt"
	"go/types"
	"sort"

	"golang.org/x/tools/go/packages"
)

const (
	ExpectedSDKModule  = "k8s.io/client-go"
	ExpectedSDKVersion = "v0.36.2"
	ClientsetPkg       = "k8s.io/client-go/kubernetes"
	CoreV1TypedPkg     = "k8s.io/client-go/kubernetes/typed/core/v1"
	CoreV1APIPkg       = "k8s.io/api/core/v1"
	MetaV1Pkg          = "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type ModuleRecord struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

type DiscoveredMethod struct {
	GetterName    string `json:"getterName"`
	InterfaceName string `json:"interfaceName"`
	Scope         string `json:"scope"`
	MethodName    string `json:"methodName"`
	Action        string `json:"action"`
	Signature     string `json:"signature"`
	ObjectPkg     string `json:"objectPackage"`
	ObjectName    string `json:"objectName"`
	ListTypeName  string `json:"listTypeName,omitempty"`
}

type ExcludedItem struct {
	Symbol    string `json:"symbol"`
	Signature string `json:"signature,omitempty"`
	Reason    string `json:"reason"`
}

type SDKSurface struct {
	Modules         []ModuleRecord
	Methods         []DiscoveredMethod
	ExcludedGetters []ExcludedItem
	ExcludedMethods []ExcludedItem
}

func LoadSDK(dir string) (*SDKSurface, error) {
	cfg := &packages.Config{
		Dir: dir,
		Mode: packages.NeedName |
			packages.NeedFiles |
			packages.NeedTypes |
			packages.NeedDeps |
			packages.NeedImports |
			packages.NeedModule,
	}
	pkgs, err := packages.Load(cfg, ClientsetPkg, CoreV1TypedPkg, CoreV1APIPkg, MetaV1Pkg)
	if err != nil {
		return nil, fmt.Errorf("load sdk packages: %w", err)
	}
	if len(pkgs) == 0 || packages.PrintErrors(pkgs) > 0 {
		return nil, fmt.Errorf("sdk package loading failed with errors")
	}

	byPath := map[string]*packages.Package{}
	modules := map[string]*packages.Module{}
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		byPath[p.PkgPath] = p
		if p.Module != nil {
			modules[p.Module.Path] = p.Module
		}
	})

	requiredModules := []string{"k8s.io/api", "k8s.io/apimachinery", "k8s.io/client-go"}
	var modRecords []ModuleRecord
	for _, modPath := range requiredModules {
		mod, ok := modules[modPath]
		if !ok {
			return nil, fmt.Errorf("missing required module %s", modPath)
		}
		if mod.Replace != nil {
			return nil, fmt.Errorf("unexplained module replacement for %s", modPath)
		}
		if mod.Version != ExpectedSDKVersion {
			return nil, fmt.Errorf("module %s version %s != expected %s", modPath, mod.Version, ExpectedSDKVersion)
		}
		modRecords = append(modRecords, ModuleRecord{Path: mod.Path, Version: mod.Version})
	}

	clientsetPkg := byPath[ClientsetPkg]
	coreTypedPkg := byPath[CoreV1TypedPkg]
	if clientsetPkg == nil || coreTypedPkg == nil || clientsetPkg.Types == nil || coreTypedPkg.Types == nil {
		return nil, fmt.Errorf("missing required typed SDK packages")
	}

	return InspectCoreV1(clientsetPkg.Types, coreTypedPkg.Types, modRecords)
}

func InspectCoreV1(clientsetPkg, coreTypedPkg *types.Package, modules []ModuleRecord) (*SDKSurface, error) {
	csObj := clientsetPkg.Scope().Lookup("Clientset")
	if csObj == nil {
		return nil, fmt.Errorf("Clientset not found in %s", clientsetPkg.Path())
	}
	coreIfaceObj := coreTypedPkg.Scope().Lookup("CoreV1Interface")
	if coreIfaceObj == nil {
		return nil, fmt.Errorf("CoreV1Interface not found in %s", coreTypedPkg.Path())
	}
	coreIfaceNamed, ok := types.Unalias(coreIfaceObj.Type()).(*types.Named)
	if !ok {
		return nil, fmt.Errorf("CoreV1Interface is not a named type")
	}
	coreIface, ok := coreIfaceNamed.Underlying().(*types.Interface)
	if !ok {
		return nil, fmt.Errorf("CoreV1Interface underlying type is not an interface")
	}
	coreIface.Complete()

	csMset := types.NewMethodSet(types.NewPointer(csObj.Type()))
	coreV1Sel := csMset.Lookup(nil, "CoreV1")
	if coreV1Sel == nil {
		return nil, fmt.Errorf("(*Clientset).CoreV1 method not found")
	}
	coreV1Sig, ok := coreV1Sel.Type().(*types.Signature)
	if !ok || coreV1Sig.Variadic() || coreV1Sig.Params().Len() != 0 || coreV1Sig.Results().Len() != 1 {
		return nil, fmt.Errorf("unexpected (*Clientset).CoreV1 signature: %s", coreV1Sel.Type())
	}
	if !matchesNamedType(coreV1Sig.Results().At(0).Type(), coreTypedPkg.Path(), "CoreV1Interface") {
		return nil, fmt.Errorf("(*Clientset).CoreV1 does not return %s.CoreV1Interface", coreTypedPkg.Path())
	}

	surface := &SDKSurface{Modules: modules}
	getterMset := types.NewMethodSet(coreIfaceNamed)
	var getterNames []string
	getterMethods := map[string]*types.Selection{}
	for i := 0; i < getterMset.Len(); i++ {
		sel := getterMset.At(i)
		getterNames = append(getterNames, sel.Obj().Name())
		getterMethods[sel.Obj().Name()] = sel
	}
	sort.Strings(getterNames)

	for _, getterName := range getterNames {
		sel := getterMethods[getterName]
		sig, ok := sel.Type().(*types.Signature)
		symbol := fmt.Sprintf("%s.CoreV1Interface.%s", coreTypedPkg.Path(), getterName)
		if !ok || sig.Variadic() || sig.Results().Len() != 1 {
			surface.ExcludedGetters = append(surface.ExcludedGetters, ExcludedItem{
				Symbol:    symbol,
				Signature: sel.Type().String(),
				Reason:    "unsupported getter signature",
			})
			continue
		}

		var scope string
		switch sig.Params().Len() {
		case 0:
			scope = "cluster"
		case 1:
			if !types.Identical(types.Unalias(sig.Params().At(0).Type()), types.Typ[types.String]) {
				surface.ExcludedGetters = append(surface.ExcludedGetters, ExcludedItem{
					Symbol:    symbol,
					Signature: sig.String(),
					Reason:    "getter parameter is not string",
				})
				continue
			}
			scope = "namespaced"
		default:
			surface.ExcludedGetters = append(surface.ExcludedGetters, ExcludedItem{
				Symbol:    symbol,
				Signature: sig.String(),
				Reason:    "unsupported getter parameter count",
			})
			continue
		}

		resNamed, resIface := unwrapNamedInterface(sig.Results().At(0).Type(), coreTypedPkg.Path())
		if resNamed == nil || resIface == nil {
			surface.ExcludedGetters = append(surface.ExcludedGetters, ExcludedItem{
				Symbol:    symbol,
				Signature: sig.String(),
				Reason:    "getter return type is not a core/v1 named resource interface",
			})
			continue
		}
		resIface.Complete()

		inspectResourceInterface(surface, coreTypedPkg.Path(), getterName, scope, resNamed)
	}

	return surface, nil
}

func inspectResourceInterface(surface *SDKSurface, typedPkg, getterName, scope string, resNamed *types.Named) {
	mset := types.NewMethodSet(resNamed)
	var methodNames []string
	methods := map[string]*types.Selection{}
	for i := 0; i < mset.Len(); i++ {
		sel := mset.At(i)
		methodNames = append(methodNames, sel.Obj().Name())
		methods[sel.Obj().Name()] = sel
	}
	sort.Strings(methodNames)

	var candidateList, candidateGet *DiscoveredMethod
	var listErr, getErr string

	for _, name := range methodNames {
		sel := methods[name]
		symbol := fmt.Sprintf("%s.%s.%s", typedPkg, resNamed.Obj().Name(), name)
		sig, ok := sel.Type().(*types.Signature)
		if !ok {
			surface.ExcludedMethods = append(surface.ExcludedMethods, ExcludedItem{
				Symbol: symbol,
				Reason: "not a method signature",
			})
			continue
		}
		switch name {
		case "List":
			m, reason := inspectListMethod(getterName, resNamed.Obj().Name(), scope, sig)
			if reason != "" {
				listErr = reason
				surface.ExcludedMethods = append(surface.ExcludedMethods, ExcludedItem{
					Symbol:    symbol,
					Signature: sig.String(),
					Reason:    reason,
				})
			} else {
				candidateList = m
			}
		case "Get":
			m, reason := inspectGetMethod(getterName, resNamed.Obj().Name(), scope, sig)
			if reason != "" {
				getErr = reason
				surface.ExcludedMethods = append(surface.ExcludedMethods, ExcludedItem{
					Symbol:    symbol,
					Signature: sig.String(),
					Reason:    reason,
				})
			} else {
				candidateGet = m
			}
		default:
			surface.ExcludedMethods = append(surface.ExcludedMethods, ExcludedItem{
				Symbol:    symbol,
				Signature: sig.String(),
				Reason:    "method outside core List/Get scope",
			})
		}
	}

	if candidateList != nil && candidateGet != nil &&
		(candidateList.ObjectPkg != candidateGet.ObjectPkg || candidateList.ObjectName != candidateGet.ObjectName) {
		reason := fmt.Sprintf(
			"List item type %s.%s disagrees with Get result type %s.%s",
			candidateList.ObjectPkg, candidateList.ObjectName,
			candidateGet.ObjectPkg, candidateGet.ObjectName,
		)
		surface.ExcludedMethods = append(surface.ExcludedMethods,
			ExcludedItem{
				Symbol:    fmt.Sprintf("%s.%s.List", typedPkg, resNamed.Obj().Name()),
				Signature: candidateList.Signature,
				Reason:    reason,
			},
			ExcludedItem{
				Symbol:    fmt.Sprintf("%s.%s.Get", typedPkg, resNamed.Obj().Name()),
				Signature: candidateGet.Signature,
				Reason:    reason,
			},
		)
		return
	}

	_ = listErr
	_ = getErr
	if candidateList != nil {
		surface.Methods = append(surface.Methods, *candidateList)
	}
	if candidateGet != nil {
		surface.Methods = append(surface.Methods, *candidateGet)
	}
}

func inspectListMethod(getterName, ifaceName, scope string, sig *types.Signature) (*DiscoveredMethod, string) {
	if sig.Variadic() || sig.Params().Len() != 2 || sig.Results().Len() != 2 {
		return nil, "incompatible List signature arity"
	}
	if !matchesNamedType(sig.Params().At(0).Type(), "context", "Context") {
		return nil, "List param 0 is not context.Context"
	}
	if !matchesNamedType(sig.Params().At(1).Type(), MetaV1Pkg, "ListOptions") {
		return nil, "List param 1 is not metav1.ListOptions"
	}
	if !isErrorType(sig.Results().At(1).Type()) {
		return nil, "List result 1 is not error"
	}
	listNamed := unwrapPointerNamed(sig.Results().At(0).Type())
	if listNamed == nil {
		return nil, "List result 0 is not pointer to named struct"
	}
	objPkg, objName, reason := extractListItemType(listNamed)
	if reason != "" {
		return nil, reason
	}
	return &DiscoveredMethod{
		GetterName:    getterName,
		InterfaceName: ifaceName,
		Scope:         scope,
		MethodName:    "List",
		Action:        "list",
		Signature:     sig.String(),
		ObjectPkg:     objPkg,
		ObjectName:    objName,
		ListTypeName:  listNamed.Obj().Name(),
	}, ""
}

func inspectGetMethod(getterName, ifaceName, scope string, sig *types.Signature) (*DiscoveredMethod, string) {
	if sig.Variadic() || sig.Params().Len() != 3 || sig.Results().Len() != 2 {
		return nil, "incompatible Get signature arity"
	}
	if !matchesNamedType(sig.Params().At(0).Type(), "context", "Context") {
		return nil, "Get param 0 is not context.Context"
	}
	if !types.Identical(types.Unalias(sig.Params().At(1).Type()), types.Typ[types.String]) {
		return nil, "Get param 1 is not string"
	}
	if !matchesNamedType(sig.Params().At(2).Type(), MetaV1Pkg, "GetOptions") {
		return nil, "Get param 2 is not metav1.GetOptions"
	}
	if !isErrorType(sig.Results().At(1).Type()) {
		return nil, "Get result 1 is not error"
	}
	objNamed := unwrapPointerNamed(sig.Results().At(0).Type())
	if objNamed == nil || objNamed.Obj().Pkg() == nil {
		return nil, "Get result 0 is not pointer to named API object"
	}
	return &DiscoveredMethod{
		GetterName:    getterName,
		InterfaceName: ifaceName,
		Scope:         scope,
		MethodName:    "Get",
		Action:        "get",
		Signature:     sig.String(),
		ObjectPkg:     objNamed.Obj().Pkg().Path(),
		ObjectName:    objNamed.Obj().Name(),
	}, ""
}

func extractListItemType(listNamed *types.Named) (string, string, string) {
	st, ok := listNamed.Underlying().(*types.Struct)
	if !ok {
		return "", "", "List result is not a struct"
	}
	for i := 0; i < st.NumFields(); i++ {
		field := st.Field(i)
		if field.Name() != "Items" {
			continue
		}
		slice, ok := types.Unalias(field.Type()).(*types.Slice)
		if !ok {
			return "", "", "List Items field is not a slice"
		}
		elem := types.Unalias(slice.Elem())
		if ptr, isPtr := elem.(*types.Pointer); isPtr {
			elem = types.Unalias(ptr.Elem())
		}
		named, ok := elem.(*types.Named)
		if !ok || named.Obj().Pkg() == nil {
			return "", "", "List Items slice element is not a named API object"
		}
		return named.Obj().Pkg().Path(), named.Obj().Name(), ""
	}
	return "", "", "List struct has no Items field"
}

func unwrapNamedInterface(t types.Type, expectedPkg string) (*types.Named, *types.Interface) {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != expectedPkg {
		return nil, nil
	}
	iface, ok := named.Underlying().(*types.Interface)
	if !ok {
		return nil, nil
	}
	return named, iface
}

func unwrapPointerNamed(t types.Type) *types.Named {
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return nil
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return nil
	}
	return named
}

func matchesNamedType(t types.Type, pkgPath, name string) bool {
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == pkgPath && named.Obj().Name() == name
}

func isErrorType(t types.Type) bool {
	errType := types.Universe.Lookup("error").Type()
	return types.Identical(types.Unalias(t), errType)
}
