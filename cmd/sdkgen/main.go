package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bitrix24/b24gosdk/internal/sdkgen"
)

type scopeGroup struct {
	GoScope string
	Methods []*sdkgen.MethodInfo
}

type serviceGroup struct {
	GoService string
	Methods   []*sdkgen.MethodInfo
}

func main() {
	listPath := flag.String("list", "methods.list", "methods list path")
	outDir := flag.String("out", ".", "output directory")
	flag.Parse()

	var goRoots []string

	methods, err := sdkgen.CollectMethods(goRoots, *listPath)
	if err != nil {
		fatal("collect methods: %v", err)
	}

	groups := groupByScope(methods)
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal("mkdir %s: %v", *outDir, err)
	}

	for _, scope := range groups {
		code, err := renderScope(scope)
		if err != nil {
			fatal("render %s: %v", scope.GoScope, err)
		}
		outPath := filepath.Join(*outDir, fmt.Sprintf("zz_generated_%s.go", strings.ToLower(scope.GoScope)))
		if err := os.WriteFile(outPath, code, 0o644); err != nil {
			fatal("write %s: %v", outPath, err)
		}
	}
}

func groupByScope(methods map[string]*sdkgen.MethodInfo) []scopeGroup {
	byScope := make(map[string][]*sdkgen.MethodInfo)
	for _, m := range methods {
		byScope[m.GoScope] = append(byScope[m.GoScope], m)
	}

	var scopes []string
	for scope := range byScope {
		scopes = append(scopes, scope)
	}
	sort.Strings(scopes)

	groups := make([]scopeGroup, 0, len(scopes))
	for _, scope := range scopes {
		methods := byScope[scope]
		sort.Slice(methods, func(i, j int) bool {
			if methods[i].GoService == methods[j].GoService {
				return methods[i].GoMethod < methods[j].GoMethod
			}
			return methods[i].GoService < methods[j].GoService
		})
		groups = append(groups, scopeGroup{GoScope: scope, Methods: methods})
	}
	return groups
}

func renderScope(scope scopeGroup) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("package b24gosdk\n\n")

	imports := map[string]bool{
		"context":       true,
		"encoding/json": true,
	}
	if scopeHasMultipart(scope) {
		imports["io"] = true
	}
	writeImports(&buf, imports)

	scopeName := scope.GoScope + "Scope"
	buf.WriteString(fmt.Sprintf("type %s struct {\n", scopeName))
	buf.WriteString("\tcore *Core\n")

	services := groupByService(scope.Methods)
	for _, svc := range services {
		if svc.GoService == "" {
			continue
		}
		buf.WriteString(fmt.Sprintf("\t%s *%s\n", lowerFirst(svc.GoService), serviceTypeName(scope.GoScope, svc.GoService)))
	}
	buf.WriteString("}\n\n")

	buf.WriteString(fmt.Sprintf("func new%[1]sScope(core *Core) *%[1]sScope {\n", scope.GoScope))
	buf.WriteString(fmt.Sprintf("\ts := &%sScope{core: core}\n", scope.GoScope))
	for _, svc := range services {
		if svc.GoService == "" {
			continue
		}
		buf.WriteString(fmt.Sprintf("\ts.%s = &%s{core: core}\n", lowerFirst(svc.GoService), serviceTypeName(scope.GoScope, svc.GoService)))
	}
	buf.WriteString("\treturn s\n")
	buf.WriteString("}\n\n")

	for _, svc := range services {
		if svc.GoService == "" {
			continue
		}
		buf.WriteString(fmt.Sprintf("func (s *%sScope) %s() *%s {\n", scope.GoScope, svc.GoService, serviceTypeName(scope.GoScope, svc.GoService)))
		buf.WriteString(fmt.Sprintf("\treturn s.%s\n", lowerFirst(svc.GoService)))
		buf.WriteString("}\n\n")
	}

	// scope-level methods
	for _, m := range scope.Methods {
		if m.HasService {
			continue
		}
		buf.WriteString(renderMethod(scopeName, m, "s.core"))
	}

	// services and methods
	for _, svc := range services {
		if svc.GoService == "" {
			continue
		}
		buf.WriteString(fmt.Sprintf("type %s struct {\n\tcore *Core\n}\n\n", serviceTypeName(scope.GoScope, svc.GoService)))
		for _, m := range svc.Methods {
			buf.WriteString(renderMethod(serviceTypeName(scope.GoScope, svc.GoService), m, "s.core"))
		}
	}

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, err
	}
	return formatted, nil
}

func scopeHasMultipart(scope scopeGroup) bool {
	for _, m := range scope.Methods {
		if m.Multipart {
			return true
		}
	}
	return false
}

func groupByService(methods []*sdkgen.MethodInfo) []serviceGroup {
	byService := make(map[string][]*sdkgen.MethodInfo)
	for _, m := range methods {
		byService[m.GoService] = append(byService[m.GoService], m)
	}

	var services []string
	for svc := range byService {
		services = append(services, svc)
	}
	sort.Strings(services)

	groups := make([]serviceGroup, 0, len(services))
	for _, svc := range services {
		items := byService[svc]
		sort.Slice(items, func(i, j int) bool { return items[i].GoMethod < items[j].GoMethod })
		groups = append(groups, serviceGroup{GoService: svc, Methods: items})
	}
	return groups
}

func renderMethod(receiver string, m *sdkgen.MethodInfo, coreExpr string) string {
	var buf strings.Builder
	if m.Multipart {
		buf.WriteString(fmt.Sprintf("func (s *%s) %s(ctx context.Context, params map[string]string, files map[string]io.Reader) (json.RawMessage, error) {\n", receiver, m.GoMethod))
		buf.WriteString(fmt.Sprintf("\treturn %s.CallMultipart(ctx, \"%s\", params, files)\n", coreExpr, m.Method))
		buf.WriteString("}\n\n")
		return buf.String()
	}
	buf.WriteString(fmt.Sprintf("func (s *%s) %s(ctx context.Context, params any) (json.RawMessage, error) {\n", receiver, m.GoMethod))
	buf.WriteString(fmt.Sprintf("\treturn %s.CallJSON(ctx, \"%s\", params)\n", coreExpr, m.Method))
	buf.WriteString("}\n\n")
	return buf.String()
}

func serviceTypeName(scope, service string) string {
	return fmt.Sprintf("%s%sService", scope, service)
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] >= 'A' && r[0] <= 'Z' {
		r[0] = r[0] - 'A' + 'a'
	}
	return string(r)
}

func writeImports(buf *bytes.Buffer, imports map[string]bool) {
	var list []string
	for imp := range imports {
		list = append(list, imp)
	}
	sort.Strings(list)
	buf.WriteString("import (\n")
	for _, imp := range list {
		buf.WriteString(fmt.Sprintf("\t\"%s\"\n", imp))
	}
	buf.WriteString(")\n\n")
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
