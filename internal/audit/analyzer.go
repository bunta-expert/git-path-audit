package audit

import (
	"bytes"
	"sort"

	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
)

// LocalRule analyzes one path without shared mutable state.
type LocalRule interface {
	Metadata() Metadata
	Analyze(pathmodel.Path) []Finding
}

// SetRule analyzes the complete sorted unique path set.
type SetRule interface {
	Metadata() Metadata
	Analyze([]pathmodel.Path) []Finding
}

// Analyzer aggregates registered rules deterministically.
type Analyzer struct {
	LocalRules []LocalRule
	SetRules   []SetRule
	Catalog    []Metadata
}

// Analyze deduplicates raw identities, runs rules, and sorts findings.
func (a Analyzer) Analyze(sourceKind string, rawPaths [][]byte) Report {
	unique := make(map[string]pathmodel.Path, len(rawPaths))
	for _, raw := range rawPaths {
		path := pathmodel.New(raw)
		unique[path.Identity()] = path
	}
	paths := make([]pathmodel.Path, 0, len(unique))
	for _, path := range unique {
		paths = append(paths, path)
	}
	sort.Slice(paths, func(i, j int) bool {
		return bytes.Compare(paths[i].Raw(), paths[j].Raw()) < 0
	})

	var findings []Finding
	for _, path := range paths {
		for _, rule := range a.LocalRules {
			findings = append(findings, rule.Analyze(path)...)
		}
	}
	for _, rule := range a.SetRules {
		findings = append(findings, rule.Analyze(paths)...)
	}
	SortFindings(findings)
	catalog := append([]Metadata(nil), a.Catalog...)
	sort.Slice(catalog, func(i, j int) bool { return catalog[i].ID < catalog[j].ID })
	return Report{SourceKind: sourceKind, PathsScanned: len(paths), Findings: findings, Catalog: catalog}
}
