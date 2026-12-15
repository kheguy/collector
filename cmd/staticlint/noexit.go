package main

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

var noExitAnalyzer = &analysis.Analyzer{
	Name: "noexit",
	Doc:  "запрещает прямой вызов os.Exit в функции main пакета main",
	Run:  runNoExit,
}

func runNoExit(pass *analysis.Pass) (interface{}, error) {
	if pass.Pkg.Name() != "main" {
		return nil, nil
	}
	for _, file := range pass.Files {
		if ast.IsGenerated(file) && strings.HasSuffix(pass.Pkg.Path(), ".test") {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "main" || fn.Recv != nil || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok && isOSExit(pass, call.Fun) {
					pass.Reportf(call.Pos(), "прямой вызов os.Exit в функции main запрещён")
				}
				return true
			})
		}
	}
	return nil, nil
}

func isOSExit(pass *analysis.Pass, expr ast.Expr) bool {
	var object types.Object
	switch expr := expr.(type) {
	case *ast.ParenExpr:
		return isOSExit(pass, expr.X)
	case *ast.Ident:
		object = pass.TypesInfo.Uses[expr]
	case *ast.SelectorExpr:
		object = pass.TypesInfo.Uses[expr.Sel]
	}
	fn, ok := object.(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == "os" && fn.Name() == "Exit"
}
