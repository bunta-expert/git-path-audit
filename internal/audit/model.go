// Package audit defines deterministic rule execution and report models.
package audit

import "github.com/bunta-expert/git-path-audit/internal/pathmodel"

// Severity is the stable finding severity vocabulary.
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
	Note    Severity = "note"
)

// Metadata is the authoritative reporter-facing rule description.
type Metadata struct {
	ID              string
	Name            string
	DefaultSeverity Severity
	Description     string
	Help            string
	Reference       string
	SetWide         bool
	Confidence      string
}

// Finding identifies one path-local issue or one deterministic collision group.
type Finding struct {
	RuleID         string
	Severity       Severity
	Title          string
	Message        string
	HelpURI        string
	Primary        pathmodel.Path
	Related        []pathmodel.Path
	ComponentIndex *int
	Offset         *int
}

// Report is the immutable result consumed by reporters.
type Report struct {
	SourceKind   string
	PathsScanned int
	Findings     []Finding
	Catalog      []Metadata
}

// Count returns the number of findings at severity.
func (r Report) Count(severity Severity) int {
	count := 0
	for _, finding := range r.Findings {
		if finding.Severity == severity {
			count++
		}
	}
	return count
}
