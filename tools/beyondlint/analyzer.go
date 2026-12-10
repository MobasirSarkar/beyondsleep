package main

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

var Analyzer = &analysis.Analyzer{
	Name:     "beyondlint",
	Doc:      "checks the Beyond Sleep rules that other linters cannot see",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

var domainPackages = []string{"engine", "mission", "id", "repo", "money", "clock"}

func run(pass *analysis.Pass) (any, error) {
	walker := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	domain := isDomain(pass.Pkg.Path())
	walker.WithStack([]ast.Node{(*ast.GoStmt)(nil), (*ast.Field)(nil)}, func(node ast.Node, entering bool, stack []ast.Node) bool {
		if !entering || isTestFile(pass, node) {
			return true
		}
		switch n := node.(type) {
		case *ast.GoStmt:
			pass.Reportf(n.Pos(), "start goroutines through a WaitGroup.Go or errgroup, not a bare go statement")
		case *ast.Field:
			if domain && !isResultOrTypeParam(stack) {
				checkDomainField(pass, n)
			}
		}
		return true
	})
	return nil, nil
}

func checkDomainField(pass *analysis.Pass, field *ast.Field) {
	fieldType := pass.TypesInfo.TypeOf(field.Type)
	if fieldType == nil {
		return
	}
	if basic, isBasic := fieldType.(*types.Basic); isBasic && basic.Kind() == types.Bool {
		pass.Reportf(field.Pos(), "use a sum type instead of a bool field or parameter in domain code")
	}
	if holdsAny(fieldType) {
		pass.Reportf(field.Pos(), "use a typed value instead of any in domain code")
	}
}

func holdsAny(t types.Type) bool {
	switch typed := t.(type) {
	case *types.Interface:
		return typed.Empty()
	case *types.Alias:
		return holdsAny(types.Unalias(typed))
	case *types.Map:
		return holdsAny(typed.Key()) || holdsAny(typed.Elem())
	case *types.Slice:
		return holdsAny(typed.Elem())
	case *types.Pointer:
		return holdsAny(typed.Elem())
	}
	return false
}

func isResultOrTypeParam(stack []ast.Node) bool {
	if len(stack) < 3 {
		return false
	}
	list, inList := stack[len(stack)-2].(*ast.FieldList)
	if !inList {
		return false
	}
	switch parent := stack[len(stack)-3].(type) {
	case *ast.FuncType:
		return parent.Results == list || parent.TypeParams == list
	case *ast.TypeSpec:
		return parent.TypeParams == list
	}
	return false
}

func isDomain(path string) bool {
	last := path[strings.LastIndex(path, "/")+1:]
	return (strings.Contains(path, "/internal/") || strings.Contains(path, "/pkg/")) && slices.Contains(domainPackages, last)
}

func isTestFile(pass *analysis.Pass, node ast.Node) bool {
	return strings.HasSuffix(pass.Fset.Position(node.Pos()).Filename, "_test.go")
}
