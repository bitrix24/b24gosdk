package sdkgen

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type MethodInfo struct {
	Method          string
	Scope           string
	ServiceSegments []string
	MethodSegment   string
	GoScope         string
	GoService       string
	GoMethod        string
	HasService      bool
	Multipart       bool
}

func CollectMethods(goRoots []string, methodsListPath string) (map[string]*MethodInfo, error) {
	methods := make(map[string]bool)
	multipart := make(map[string]bool)

	for _, root := range goRoots {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "vendor" || strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}

			fileMethods, fileMultipart, err := scanGoFile(path)
			if err != nil {
				return fmt.Errorf("scan %s: %w", path, err)
			}
			for m := range fileMethods {
				methods[m] = true
			}
			for m := range fileMultipart {
				multipart[m] = true
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	if methodsListPath != "" {
		listMethods, listMultipart, err := readMethodsList(methodsListPath)
		if err != nil {
			return nil, err
		}
		for m := range listMethods {
			methods[m] = true
		}
		for m := range listMultipart {
			multipart[m] = true
		}
	}

	out := make(map[string]*MethodInfo)
	for method := range methods {
		info, err := ParseMethod(method)
		if err != nil {
			return nil, err
		}
		if multipart[method] {
			info.Multipart = true
		}
		out[method] = info
	}
	return out, nil
}

func ParseMethod(method string) (*MethodInfo, error) {
	method = strings.TrimSpace(method)
	if method == "" {
		return nil, fmt.Errorf("empty method")
	}
	parts := strings.Split(method, ".")
	if len(parts) < 2 {
		return nil, fmt.Errorf("method must contain scope and name: %s", method)
	}

	scope := parts[0]
	serviceSegments := parts[1 : len(parts)-1]
	methodSegment := parts[len(parts)-1]

	goScope := scopeName(scope)
	goService := ""
	for _, seg := range serviceSegments {
		goService += toGoName(seg)
	}
	goMethod := toGoName(methodSegment)

	return &MethodInfo{
		Method:          method,
		Scope:           scope,
		ServiceSegments: serviceSegments,
		MethodSegment:   methodSegment,
		GoScope:         goScope,
		GoService:       goService,
		GoMethod:        goMethod,
		HasService:      len(serviceSegments) > 0,
	}, nil
}

func scanGoFile(path string) (map[string]bool, map[string]bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, nil, err
	}

	methods := make(map[string]bool)
	multipart := make(map[string]bool)

	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		name := sel.Sel.Name
		if name != "CallJSON" && name != "CallMultipart" {
			return true
		}
		if len(call.Args) < 2 {
			return true
		}
		lit, ok := call.Args[1].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		method, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		methods[method] = true
		if name == "CallMultipart" {
			multipart[method] = true
		}
		return true
	})

	return methods, multipart, nil
}

func readMethodsList(path string) (map[string]bool, map[string]bool, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]bool{}, map[string]bool{}, nil
		}
		return nil, nil, err
	}
	defer file.Close()

	methods := make(map[string]bool)
	multipart := make(map[string]bool)

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		method := fields[0]
		methods[method] = true
		if len(fields) > 1 && strings.EqualFold(fields[1], "multipart") {
			multipart[method] = true
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, err
	}
	return methods, multipart, nil
}

func scopeName(scope string) string {
	switch strings.ToLower(scope) {
	case "crm":
		return "CRM"
	case "ai":
		return "AI"
	case "bizproc":
		return "Bizproc"
	case "biconnector":
		return "Biconnector"
	case "booking":
		return "Booking"
	case "calendar":
		return "Calendar"
	case "catalog":
		return "Catalog"
	case "user":
		return "User"
	case "app":
		return "App"
	default:
		return toGoName(scope)
	}
}

var segmentOverrides = map[string]string{
	"calllist":           "CallList",
	"getbyid":            "GetByID",
	"statuslist":         "StatusList",
	"getorderownertypes": "GetOrderOwnerTypes",
	"ownertype":          "OwnerType",
	"addresstype":        "AddressType",
	"activitydirection":  "ActivityDirection",
	"activitynotifytype": "ActivityNotifyType",
	"activitypriority":   "ActivityPriority",
	"activitystatus":     "ActivityStatus",
	"activitytype":       "ActivityType",
	"automatedsolution":  "AutomatedSolution",
	"clienttype":         "ClientType",
	"contenttype":        "ContentType",
	"waitlist":           "WaitList",
	"waitList":           "WaitList",
	"multifield":         "MultiField",
}

func toGoName(segment string) string {
	if segment == "" {
		return ""
	}
	if v, ok := segmentOverrides[segment]; ok {
		return v
	}
	if v, ok := segmentOverrides[strings.ToLower(segment)]; ok {
		return v
	}
	if isVPrefix(segment) {
		return strings.ToUpper(segment)
	}
	parts := splitSegment(segment)
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		if v, ok := segmentOverrides[p]; ok {
			b.WriteString(v)
			continue
		}
		if v, ok := segmentOverrides[strings.ToLower(p)]; ok {
			b.WriteString(v)
			continue
		}
		r := []rune(p)
		r[0] = toUpper(r[0])
		b.WriteString(string(r))
	}
	return b.String()
}

func splitSegment(segment string) []string {
	segment = strings.ReplaceAll(segment, "-", "_")
	return strings.Split(segment, "_")
}

func isVPrefix(segment string) bool {
	if len(segment) < 2 {
		return false
	}
	if segment[0] != 'v' && segment[0] != 'V' {
		return false
	}
	for i := 1; i < len(segment); i++ {
		if segment[i] < '0' || segment[i] > '9' {
			return false
		}
	}
	return true
}

func toUpper(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r - 'a' + 'A'
	}
	return r
}
