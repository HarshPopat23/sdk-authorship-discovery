package chaindiscover

import (
	"fmt"
	"go/format"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

type ImportSpec struct {
	Alias string
	Path  string
}

type ImportManager struct {
	targetPkg string
	reserved  map[string]bool
	byPath    map[string]string
	usedNames map[string]bool
}

func NewImportManager(targetPkg string, reserved ...string) *ImportManager {
	res := map[string]bool{
		"ctx":    true,
		"config": true,
		"res":    true,
		"err":    true,
	}
	for _, r := range reserved {
		res[r] = true
	}
	return &ImportManager{
		targetPkg: targetPkg,
		reserved:  res,
		byPath:    map[string]string{},
		usedNames: map[string]bool{},
	}
}

func (im *ImportManager) Qualifier(pkgPath, preferredName string) string {
	if pkgPath == "" || pkgPath == im.targetPkg {
		return ""
	}
	if alias, ok := im.byPath[pkgPath]; ok {
		return alias
	}
	base := sanitizeIdent(preferredName)
	if base == "" {
		base = "pkg"
	}
	candidate := base
	n := 2
	for im.reserved[candidate] || im.usedNames[candidate] {
		candidate = fmt.Sprintf("%s%d", base, n)
		n++
	}
	im.byPath[pkgPath] = candidate
	im.usedNames[candidate] = true
	return candidate
}

func (im *ImportManager) Imports() []ImportSpec {
	paths := make([]string, 0, len(im.byPath))
	for p := range im.byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	out := make([]ImportSpec, 0, len(paths))
	for _, p := range paths {
		alias := im.byPath[p]
		defaultName := p
		if idx := strings.LastIndex(p, "/"); idx >= 0 {
			defaultName = p[idx+1:]
		}
		if alias == defaultName {
			out = append(out, ImportSpec{Path: p})
		} else {
			out = append(out, ImportSpec{Alias: alias, Path: p})
		}
	}
	return out
}

func FormatImports(specs []ImportSpec) string {
	if len(specs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("import (\n")
	for _, s := range specs {
		if s.Alias != "" {
			b.WriteString(fmt.Sprintf("\t%s %s\n", s.Alias, strconv.Quote(s.Path)))
		} else {
			b.WriteString(fmt.Sprintf("\t%s\n", strconv.Quote(s.Path)))
		}
	}
	b.WriteString(")")
	formatted, err := format.Source([]byte("package p\n" + b.String()))
	if err != nil {
		return b.String()
	}
	return strings.TrimSpace(strings.TrimPrefix(string(formatted), "package p\n"))
}

func sanitizeIdent(s string) string {
	var b strings.Builder
	for i, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if !token.IsIdentifier(out) {
		return ""
	}
	return out
}
