// Package rules implements the bounded v0.0.1 portability rule catalog.
package rules

import (
	"github.com/bunta-expert/git-path-audit/internal/audit"
)

const catalogBase = "https://github.com/bunta-expert/git-path-audit/blob/main/docs/RULE_CATALOG.md#"

var catalog = []audit.Metadata{
	{ID: "GPA001", Name: "invalid-utf8", DefaultSeverity: audit.Error, Description: "Path bytes are not valid UTF-8", Help: "Use a valid UTF-8 repository path name.", Reference: catalogBase + "gpa001--invalid-utf8", Confidence: "definite"},
	{ID: "GPA002", Name: "invalid-relative-git-path", DefaultSeverity: audit.Error, Description: "Path is not a valid relative Git path shape", Help: "Use a non-empty repository-relative path without dot or empty components.", Reference: catalogBase + "gpa002--invalid-relative-git-path", Confidence: "definite"},
	{ID: "GPA101", Name: "non-nfc-path", DefaultSeverity: audit.Warning, Description: "Path is not Unicode NFC", Help: "Consider an NFC spelling while preserving intentional language semantics.", Reference: catalogBase + "gpa101--non-nfc-path", Confidence: "heuristic"},
	{ID: "GPA102", Name: "unicode-normalization-collision", DefaultSeverity: audit.Error, Description: "Paths collide after Unicode normalization", Help: "Rename one path so canonical normalization cannot make the names equal.", Reference: catalogBase + "gpa102--unicode-normalization-collision", SetWide: true, Confidence: "definite"},
	{ID: "GPA103", Name: "ascii-case-collision", DefaultSeverity: audit.Error, Description: "Paths collide after ASCII case folding", Help: "Choose names that differ by more than ASCII letter case.", Reference: catalogBase + "gpa103--ascii-case-collision", SetWide: true, Confidence: "definite"},
	{ID: "GPA104", Name: "unicode-casefold-collision", DefaultSeverity: audit.Warning, Description: "Paths may collide after Unicode case folding", Help: "Review non-ASCII case equivalents for target filesystems and tools.", Reference: catalogBase + "gpa104--unicode-casefold-collision", SetWide: true, Confidence: "heuristic"},
	{ID: "GPA105", Name: "bidi-control", DefaultSeverity: audit.Warning, Description: "Path contains a bidirectional control", Help: "Remove the control unless its display behavior is intentional and reviewed.", Reference: catalogBase + "gpa105--bidi-control", Confidence: "heuristic"},
	{ID: "GPA106", Name: "invisible-format-character", DefaultSeverity: audit.Warning, Description: "Path contains a selected invisible format character", Help: "Remove or explicitly review the invisible character; some uses are intentional.", Reference: catalogBase + "gpa106--invisible-format-character", Confidence: "heuristic"},
	{ID: "GPA201", Name: "windows-forbidden-character", DefaultSeverity: audit.Error, Description: "Path contains a Windows-forbidden character", Help: "Rename the component without Windows-forbidden punctuation.", Reference: catalogBase + "gpa201--windows-forbidden-character", Confidence: "definite"},
	{ID: "GPA202", Name: "windows-control-character", DefaultSeverity: audit.Error, Description: "Path contains an ASCII control character", Help: "Remove the control byte from the component.", Reference: catalogBase + "gpa202--windows-control-character", Confidence: "definite"},
	{ID: "GPA203", Name: "windows-reserved-device-name", DefaultSeverity: audit.Error, Description: "Path uses a Windows reserved device name", Help: "Rename the component so its stem is not a reserved device name.", Reference: catalogBase + "gpa203--windows-reserved-device-name", Confidence: "definite"},
	{ID: "GPA204", Name: "windows-trailing-dot-or-space", DefaultSeverity: audit.Error, Description: "Path component ends in a period or space", Help: "Remove trailing periods and spaces from the component.", Reference: catalogBase + "gpa204--windows-trailing-dot-or-space", Confidence: "definite"},
	{ID: "GPA205", Name: "windows-canonical-collision", DefaultSeverity: audit.Error, Description: "Paths collide after bounded Windows canonicalization", Help: "Choose names that remain distinct after trailing trim and ASCII case folding.", Reference: catalogBase + "gpa205--windows-canonical-collision", SetWide: true, Confidence: "definite"},
}

// Catalog returns a copy of the authoritative rule metadata.
func Catalog() []audit.Metadata {
	return append([]audit.Metadata(nil), catalog...)
}

// Analyzer constructs the complete v0.0.1 rule engine.
func Analyzer() audit.Analyzer {
	return audit.Analyzer{
		LocalRules: []audit.LocalRule{
			localRule{metadata("GPA001"), invalidUTF8},
			localRule{metadata("GPA002"), invalidStructure},
			localRule{metadata("GPA101"), nonNFC},
			localRule{metadata("GPA105"), bidiControls},
			localRule{metadata("GPA106"), invisibleFormats},
			localRule{metadata("GPA201"), windowsForbidden},
			localRule{metadata("GPA202"), windowsControls},
			localRule{metadata("GPA203"), windowsReserved},
			localRule{metadata("GPA204"), windowsTrailing},
		},
		SetRules: []audit.SetRule{
			setRule{metadata("GPA102"), normalizationCollisions},
			setRule{metadata("GPA103"), asciiCaseCollisions},
			setRule{metadata("GPA104"), unicodeCaseCollisions},
			setRule{metadata("GPA205"), windowsCanonicalCollisions},
		},
		Catalog: Catalog(),
	}
}

func metadata(id string) audit.Metadata {
	for _, item := range catalog {
		if item.ID == id {
			return item
		}
	}
	panic("unknown rule metadata: " + id)
}
