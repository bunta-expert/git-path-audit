package audit

import (
	"reflect"
	"testing"

	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
)

type testLocalRule struct{ meta Metadata }

func (r testLocalRule) Metadata() Metadata { return r.meta }
func (r testLocalRule) Analyze(path pathmodel.Path) []Finding {
	return []Finding{{RuleID: r.meta.ID, Severity: r.meta.DefaultSeverity, Primary: path}}
}

type testSetRule struct{ meta Metadata }

func (r testSetRule) Metadata() Metadata { return r.meta }
func (r testSetRule) Analyze(paths []pathmodel.Path) []Finding {
	if len(paths) < 2 {
		return nil
	}
	return []Finding{{RuleID: r.meta.ID, Severity: r.meta.DefaultSeverity, Primary: paths[0], Related: paths[1:]}}
}

func TestAnalyzerDeduplicatesSortsAndCopiesCatalog(t *testing.T) {
	localMeta := Metadata{ID: "LOCAL", DefaultSeverity: Warning}
	setMeta := Metadata{ID: "SET", DefaultSeverity: Error}
	analyzer := Analyzer{
		LocalRules: []LocalRule{testLocalRule{localMeta}},
		SetRules:   []SetRule{testSetRule{setMeta}},
		Catalog:    []Metadata{localMeta, setMeta},
	}
	report := analyzer.Analyze("test", [][]byte{[]byte("z"), []byte("a"), []byte("z")})
	if report.PathsScanned != 2 || report.SourceKind != "test" {
		t.Fatalf("report summary = %#v", report)
	}
	if got := []string{report.Findings[0].RuleID, report.Findings[1].Primary.Identity(), report.Findings[2].Primary.Identity()}; !reflect.DeepEqual(got, []string{"SET", "a", "z"}) {
		t.Fatalf("finding order = %v", got)
	}
	report.Catalog[0].ID = "changed"
	if analyzer.Catalog[0].ID == "changed" {
		t.Fatal("report did not copy catalog")
	}
	if report.Count(Error) != 1 || report.Count(Warning) != 2 || report.Count(Note) != 0 {
		t.Fatalf("unexpected counts: %#v", report)
	}
}

func TestSortFindingsUsesEveryTieBreaker(t *testing.T) {
	integer := func(value int) *int { return &value }
	path := func(value string) pathmodel.Path { return pathmodel.New([]byte(value)) }
	findings := []Finding{
		{RuleID: "B", Severity: Note, Primary: path("z")},
		{RuleID: "A", Severity: Warning, Primary: path("z")},
		{RuleID: "B", Severity: Error, Primary: path("z")},
		{RuleID: "A", Severity: Error, Primary: path("b")},
		{RuleID: "A", Severity: Error, Primary: path("a"), Related: []pathmodel.Path{path("d"), path("c")}, ComponentIndex: integer(2), Offset: integer(3)},
		{RuleID: "A", Severity: Error, Primary: path("a"), Related: []pathmodel.Path{path("c")}, ComponentIndex: integer(9)},
		{RuleID: "A", Severity: Error, Primary: path("a"), Related: []pathmodel.Path{path("c"), path("d")}, ComponentIndex: integer(2), Offset: integer(1)},
	}
	SortFindings(findings)
	want := []string{
		"error/A/a/c", "error/A/a/c,d@2:1", "error/A/a/c,d@2:3", "error/A/b/", "error/B/z/", "warning/A/z/", "note/B/z/",
	}
	got := make([]string, len(findings))
	for i, item := range findings {
		related := ""
		for j, member := range item.Related {
			if j > 0 {
				related += ","
			}
			related += member.Identity()
		}
		got[i] = string(item.Severity) + "/" + item.RuleID + "/" + item.Primary.Identity() + "/" + related
		if item.ComponentIndex != nil && item.Offset != nil {
			got[i] += "@" + string(rune('0'+*item.ComponentIndex)) + ":" + string(rune('0'+*item.Offset))
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sort order:\n got %v\nwant %v", got, want)
	}
}
