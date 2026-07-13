package report

import (
	"io"

	"github.com/bunta-expert/git-path-audit/internal/audit"
)

type jsonReport struct {
	SchemaVersion int           `json:"schema_version"`
	Tool          jsonTool      `json:"tool"`
	Source        jsonSource    `json:"source"`
	Summary       jsonSummary   `json:"summary"`
	Findings      []jsonFinding `json:"findings"`
}

type jsonTool struct {
	Name    string      `json:"name"`
	Version asciiString `json:"version"`
}

type jsonSource struct {
	Kind asciiString `json:"kind"`
}

type jsonSummary struct {
	PathsScanned int `json:"paths_scanned"`
	Errors       int `json:"errors"`
	Warnings     int `json:"warnings"`
	Notes        int `json:"notes"`
}

type jsonFinding struct {
	RuleID         string         `json:"rule_id"`
	Severity       audit.Severity `json:"severity"`
	Title          asciiString    `json:"title"`
	Message        asciiString    `json:"message"`
	HelpURI        asciiString    `json:"help_uri"`
	Primary        pathDTO        `json:"primary"`
	Related        []pathDTO      `json:"related,omitempty"`
	ComponentIndex *int           `json:"component_index,omitempty"`
	Offset         *int           `json:"offset,omitempty"`
}

func writeJSON(w io.Writer, input audit.Report, toolVersion string) error {
	document := jsonReport{
		SchemaVersion: 1,
		Tool:          jsonTool{Name: "git-path-audit", Version: asciiString(toolVersion)},
		Source:        jsonSource{Kind: asciiString(input.SourceKind)},
		Summary: jsonSummary{
			PathsScanned: input.PathsScanned,
			Errors:       input.Count(audit.Error),
			Warnings:     input.Count(audit.Warning),
			Notes:        input.Count(audit.Note),
		},
		Findings: make([]jsonFinding, len(input.Findings)),
	}
	for i, finding := range input.Findings {
		item := jsonFinding{
			RuleID: finding.RuleID, Severity: finding.Severity, Title: asciiString(finding.Title),
			Message: asciiString(finding.Message), HelpURI: asciiString(finding.HelpURI), Primary: newPathDTO(finding.Primary),
			ComponentIndex: finding.ComponentIndex, Offset: finding.Offset,
		}
		for _, related := range finding.Related {
			item.Related = append(item.Related, newPathDTO(related))
		}
		document.Findings[i] = item
	}
	data, err := marshalDocument(document)
	if err != nil {
		return err
	}
	return writeDocument(w, data)
}
