package main

import (
	"github.com/gordonklaus/ineffassign/pkg/ineffassign"
	"github.com/timakin/bodyclose/passes/bodyclose"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/multichecker"
	"golang.org/x/tools/go/analysis/suite/vet"
	"honnef.co/go/tools/simple/s1002"
	"honnef.co/go/tools/staticcheck"
)

func main() {
	multichecker.Main(analyzers()...)
}

func analyzers() []*analysis.Analyzer {
	checks := append([]*analysis.Analyzer{}, vet.Suite...)
	for _, check := range staticcheck.Analyzers {
		checks = append(checks, check.Analyzer)
	}
	return append(checks, s1002.Analyzer, ineffassign.Analyzer, bodyclose.Analyzer, noExitAnalyzer)
}
