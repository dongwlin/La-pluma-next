package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const modulePath = "github.com/dongwlin/La-pluma-next/apps/server"

type packageInfo struct {
	Dir        string   `json:"Dir"`
	ImportPath string   `json:"ImportPath"`
	GoFiles    []string `json:"GoFiles"`
	Imports    []string `json:"Imports"`
	Deps       []string `json:"Deps"`
	Error      *struct {
		Err string `json:"Err"`
	} `json:"Error"`
}

func main() {
	moduleDir, err := findModuleDir()
	if err != nil {
		fatal(err)
	}
	packages, err := listPackages(moduleDir)
	if err != nil {
		fatal(err)
	}
	violations := checkPackages(moduleDir, packages)
	if len(violations) > 0 {
		sort.Strings(violations)
		for _, violation := range violations {
			fmt.Fprintln(os.Stderr, violation)
		}
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "archcheck:", err)
	os.Exit(1)
}

func findModuleDir() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	current := cwd
	for {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			if _, err := os.Stat(filepath.Join(current, "internal", "archcheck", "main.go")); err == nil {
				return current, nil
			}
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	candidate := filepath.Join(cwd, "apps", "server")
	if _, err := os.Stat(filepath.Join(candidate, "go.mod")); err == nil {
		return candidate, nil
	}
	return "", errors.New("cannot locate apps/server module")
}

func listPackages(moduleDir string) ([]packageInfo, error) {
	cmd := exec.Command("go", "list", "-json", "./...")
	cmd.Dir = moduleDir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	decoder := json.NewDecoder(bytes.NewReader(output))
	packages := make([]packageInfo, 0)
	for {
		var info packageInfo
		if err := decoder.Decode(&info); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		if info.Error != nil {
			return nil, fmt.Errorf("%s: %s", info.ImportPath, info.Error.Err)
		}
		packages = append(packages, info)
	}
	return packages, nil
}

func internalPath(importPath string) string {
	if importPath == modulePath {
		return ""
	}
	if strings.HasPrefix(importPath, modulePath+"/") {
		return strings.TrimPrefix(importPath, modulePath+"/")
	}
	return ""
}

func packageClass(rel string) string {
	switch {
	case rel == "" || rel == "internal/archcheck":
		return "meta"
	case rel == "cmd/server":
		return "cmd"
	case rel == "internal/app":
		return "app"
	case rel == "internal/runtime":
		return "runtime"
	case rel == "internal/usecase":
		return "usecase" + "|" + rel
	case strings.HasPrefix(rel, "internal/usecase/"):
		return "usecase"
	case rel == "internal/httpapi" || strings.HasPrefix(rel, "internal/httpapi/"):
		return "httpapi"
	case strings.HasPrefix(rel, "internal/domain/"):
		return "domain"
	case strings.HasPrefix(rel, "internal/adapters/"):
		parts := strings.Split(rel, "/")
		if len(parts) >= 3 {
			return "adapter:" + parts[2]
		}
		return "adapters"
	case strings.HasPrefix(rel, "internal/infra/"):
		return "infra"
	default:
		return "unknown:" + rel
	}
}

func className(class string) string {
	if class == "unknown" || strings.HasPrefix(class, "unknown:") {
		return "unknown"
	}
	if strings.HasPrefix(class, "adapter") {
		return class
	}
	parts := strings.SplitN(class, "|", 2)
	return parts[0]
}

func checkPackages(moduleDir string, packages []packageInfo) []string {
	violations := make([]string, 0)
	governed := make([]packageInfo, 0, len(packages))
	for _, pkg := range packages {
		rel := internalPath(pkg.ImportPath)
		if strings.HasPrefix(rel, "tmp") || rel == "" {
			continue
		}
		governed = append(governed, pkg)
	}
	classByPath := map[string]string{}
	for _, pkg := range governed {
		rel := internalPath(pkg.ImportPath)
		classByPath[rel] = packageClass(rel)
	}
	for _, pkg := range governed {
		rel := internalPath(pkg.ImportPath)
		class := className(classByPath[rel])
		for _, imported := range pkg.Imports {
			importedRel := internalPath(imported)
			if importedRel != "" {
				importedClass := className(packageClass(importedRel))
				if violation := checkDirectImport(rel, class, importedRel, importedClass); violation != "" {
					violations = append(violations, fmt.Sprintf("%s: %s", pkg.ImportPath, violation))
				}
			} else {
				if violation := checkExternalImport(rel, class, imported); violation != "" {
					violations = append(violations, fmt.Sprintf("%s: %s", pkg.ImportPath, violation))
				}
			}
		}
		for _, dep := range pkg.Deps {
			depRel := internalPath(dep)
			if depRel == "" {
				continue
			}
			depClass := className(packageClass(depRel))
			if violation := checkTransitive(rel, class, depRel, depClass); violation != "" {
				violations = append(violations, fmt.Sprintf("%s: transitive %s", pkg.ImportPath, violation))
				break
			}
		}
		for _, goFile := range pkg.GoFiles {
			path := filepath.Join(pkg.Dir, goFile)
			if strings.HasSuffix(goFile, "_test.go") {
				violations = append(violations, fmt.Sprintf("%s: test files are not allowed", path))
				continue
			}
			lines, envErr := inspectFile(path, rel, class)
			violations = append(violations, envErr...)
			if lines > 500 {
				fmt.Fprintf(os.Stderr, "warning: %s: %d lines exceeds soft limit 500\n", rel+"/"+goFile, lines)
			}
		}
	}
	return violations
}

func classAllowed(consClass, importedClass string) bool {
	switch consClass {
	case "cmd":
		return importedClass == "app" || importedClass == "meta"
	case "app":
		return true
	case "runtime":
		return importedClass == "infra"
	case "httpapi":
		return importedClass == "usecase" || importedClass == "infra" || importedClass == "meta"
	case "usecase":
		return importedClass == "domain" || importedClass == "infra" || importedClass == "usecase" || importedClass == "meta"
	case "domain":
		return importedClass == "domain" || importedClass == "infra"
	case "infra":
		return importedClass == "infra"
	case "adapters", "adapter":
		return importedClass == "usecase" || importedClass == "domain" || importedClass == "infra" || importedClass == "meta"
	default:
		if strings.HasPrefix(consClass, "adapter") {
			return importedClass == "usecase" || importedClass == "domain" || importedClass == "infra" || importedClass == "meta"
		}
		return false
	}
}

func checkDirectImport(rel, class, importedRel, importedClass string) string {
	if strings.HasPrefix(class, "adapter") {
		if strings.HasPrefix(importedClass, "adapter") {
			if familyOf(class) != familyOf(importedClass) {
				return "adapter packages must not import each other: " + importedRel
			}
			return ""
		}
	}
	if class == "domain" {
		if strings.HasPrefix(importedRel, "internal/infra/") {
			infraName := strings.TrimPrefix(importedRel, "internal/infra/")
			if stringIndexByte(infraName, '/') >= 0 {
				infraName = infraName[:stringIndexByte(infraName, '/')]
			}
			switch infraName {
			case "clock", "id", "fault":
			default:
				return "domain may import only infra/clock, infra/id, infra/fault: " + importedRel
			}
			return ""
		}
	}
	if !classAllowed(class, importedClass) {
		return fmt.Sprintf("layer violation: %s must not import %s (%s)", rel, importedRel, class)
	}
	return ""
}

func familyOf(class string) string {
	if strings.HasPrefix(class, "adapter:") {
		return "adapter:" + strings.SplitN(strings.TrimPrefix(class, "adapter:"), "/", 2)[0]
	}
	return class
}

func stringIndexByte(value string, ch byte) int {
	for i := 0; i < len(value); i++ {
		if value[i] == ch {
			return i
		}
	}
	return -1
}

func checkExternalImport(rel, class, imported string) string {
	if imported == "os/exec" {
		if !strings.HasPrefix(class, "adapter") && class != "meta" {
			return "os/exec is only allowed in adapters: " + rel
		}
	}
	if class == "domain" {
		switch imported {
		case "net/http", "database/sql", "os/exec":
			return "domain must not import " + imported
		}
		if strings.HasPrefix(imported, "github.com/uptrace/bun") {
			return "domain must not import bun"
		}
	}
	if class == "usecase" {
		switch imported {
		case "net/http", "database/sql", "os/exec":
			return "usecase must not import " + imported
		}
		if strings.HasPrefix(imported, "github.com/uptrace/bun") {
			return "usecase must not import bun"
		}
	}
	if class == "httpapi" {
		switch imported {
		case "database/sql", "os/exec":
			return "httpapi must not import " + imported
		}
		if strings.HasPrefix(imported, "github.com/uptrace/bun") {
			return "httpapi must not import bun"
		}
		if strings.HasPrefix(imported, "github.com/dongwlin/La-pluma-next/packages/maa-go") {
			return "httpapi must not import maa-go directly"
		}
	}
	if class == "infra" {
		switch imported {
		case "database/sql", "os/exec":
			return "infra must not import " + imported
		}
	}
	return ""
}

func checkTransitive(rel, class, depRel, depClass string) string {
	switch class {
	case "domain":
		if depClass == "app" || depClass == "runtime" || depClass == "httpapi" || depClass == "usecase" ||
			strings.HasPrefix(depClass, "adapter") || depClass == "adapters" {
			return fmt.Sprintf("domain depends transitively on %s", depRel)
		}
	case "usecase":
		if depClass == "app" || depClass == "runtime" || depClass == "httpapi" ||
			strings.HasPrefix(depClass, "adapter") || depClass == "adapters" {
			return fmt.Sprintf("usecase depends transitively on %s", depRel)
		}
	case "httpapi":
		if depClass == "app" || depClass == "runtime" ||
			strings.HasPrefix(depClass, "adapter") || depClass == "adapters" {
			return fmt.Sprintf("httpapi depends transitively on %s", depRel)
		}
	case "infra":
		if depClass != "infra" && depClass != "meta" {
			return fmt.Sprintf("infra depends transitively on %s", depRel)
		}
	case "runtime":
		if depClass != "infra" && depClass != "runtime" && depClass != "meta" {
			return fmt.Sprintf("runtime depends transitively on %s", depRel)
		}
	}
	return ""
}

func inspectFile(path, rel, class string) (int, []string) {
	source, err := os.ReadFile(path)
	if err != nil {
		return 0, []string{fmt.Sprintf("%s: %v", path, err)}
	}
	lineCount := bytes.Count(source, []byte("\n"))
	if len(source) > 0 && source[len(source)-1] != '\n' {
		lineCount++
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, source, parser.ParseComments)
	if err != nil {
		return lineCount, []string{fmt.Sprintf("%s: parse error: %v", path, err)}
	}
	violations := make([]string, 0)
	if rel != "internal/infra/config" && rel != "internal/archcheck" {
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := selector.X.(*ast.Ident)
			if !ok || ident.Name != "os" {
				return true
			}
			if selector.Sel.Name == "Getenv" || selector.Sel.Name == "LookupEnv" || selector.Sel.Name == "Environ" {
				violations = append(violations, fmt.Sprintf("%s: os.%s is only allowed in internal/infra/config", rel, selector.Sel.Name))
			}
			return true
		})
	}
	if strings.HasSuffix(rel, "/test") || strings.Contains(rel, "/tmp") {
		violations = append(violations, fmt.Sprintf("%s: temporary packages are not allowed", rel))
	}
	return lineCount, violations
}
