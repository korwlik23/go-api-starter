package app

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
)

// optionalImportViolations lists Go files outside optional modules (and outside
// internal/app, which wires them) that import an optional module package.
// One optional module may import another; it then declares it as a dependency.
func optionalImportViolations(root string, module string, optional map[string]bool) ([]string, error) {
	modulesPrefix := module + "/internal/modules/"
	violations := []string{}
	for _, area := range []string{"internal/modules", "internal/platform", "internal/modular"} {
		base := filepath.Join(root, filepath.FromSlash(area))
		err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
			if errors.Is(walkErr, fs.ErrNotExist) {
				return filepath.SkipDir
			}
			if walkErr != nil || entry.IsDir() || filepath.Ext(path) != ".go" {
				return walkErr
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			relative = filepath.ToSlash(relative)
			if owner := ownerModule(relative); optional[owner] {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil || !strings.HasPrefix(imported, modulesPrefix) {
					continue
				}
				target, _, _ := strings.Cut(strings.TrimPrefix(imported, modulesPrefix), "/")
				if optional[target] {
					violations = append(violations, fmt.Sprintf("%s imports optional module %s", relative, target))
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return violations, nil
}

func ownerModule(relative string) string {
	rest, found := strings.CutPrefix(relative, "internal/modules/")
	if !found {
		return ""
	}
	owner, _, _ := strings.Cut(rest, "/")
	return owner
}

func goModulePath(goMod []byte) (string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(goMod))
	for scanner.Scan() {
		if path, found := strings.CutPrefix(strings.TrimSpace(scanner.Text()), "module "); found {
			return strings.TrimSpace(path), nil
		}
	}
	return "", errors.New("go.mod has no module line")
}
