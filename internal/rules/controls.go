package rules

import (
	"fmt"
	"unicode/utf8"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
)

func bidiControls(path pathmodel.Path, meta audit.Metadata) []audit.Finding {
	return runeFindings(path, meta, pathmodel.IsBidiControl, "bidirectional control", "")
}

func invisibleFormats(path pathmodel.Path, meta audit.Metadata) []audit.Finding {
	return runeFindings(
		path,
		meta,
		pathmodel.IsInvisibleFormat,
		"selected invisible format character",
		"; intentional linguistic or emoji use is possible",
	)
}

func runeFindings(path pathmodel.Path, meta audit.Metadata, match func(rune) bool, explanation, caveat string) []audit.Finding {
	if !path.ValidUTF8() {
		return nil
	}
	count := 0
	affectedComponents := 0
	firstComponent := 0
	firstOffset := 0
	var firstRune rune
	for _, component := range path.Components() {
		componentMatches := 0
		scalarOffset := 0
		for byteOffset := 0; byteOffset < len(component.Raw); {
			r, size := utf8.DecodeRuneInString(component.Raw[byteOffset:])
			if match(r) {
				if count == 0 {
					firstComponent = component.Index
					firstOffset = scalarOffset
					firstRune = r
				}
				count++
				componentMatches++
			}
			byteOffset += size
			scalarOffset++
		}
		if componentMatches > 0 {
			affectedComponents++
		}
	}
	if count == 0 {
		return nil
	}
	message := fmt.Sprintf(
		"path contains %d %s occurrence(s) across %d affected component(s); first is U+%04X %s at scalar offset %d",
		count, explanation, affectedComponents, firstRune, unicodeName(firstRune), firstOffset,
	) + caveat
	result := finding(meta, path, message)
	result.ComponentIndex = intPointer(firstComponent)
	result.Offset = intPointer(firstOffset)
	return []audit.Finding{result}
}

var unicodeNames = map[rune]string{
	0x00ad: "SOFT HYPHEN", 0x034f: "COMBINING GRAPHEME JOINER", 0x061c: "ARABIC LETTER MARK",
	0x180e: "MONGOLIAN VOWEL SEPARATOR", 0x200b: "ZERO WIDTH SPACE", 0x200c: "ZERO WIDTH NON-JOINER",
	0x200d: "ZERO WIDTH JOINER", 0x200e: "LEFT-TO-RIGHT MARK", 0x200f: "RIGHT-TO-LEFT MARK",
	0x202a: "LEFT-TO-RIGHT EMBEDDING", 0x202b: "RIGHT-TO-LEFT EMBEDDING", 0x202c: "POP DIRECTIONAL FORMATTING",
	0x202d: "LEFT-TO-RIGHT OVERRIDE", 0x202e: "RIGHT-TO-LEFT OVERRIDE", 0x2060: "WORD JOINER",
	0x2061: "FUNCTION APPLICATION", 0x2062: "INVISIBLE TIMES", 0x2063: "INVISIBLE SEPARATOR",
	0x2064: "INVISIBLE PLUS", 0x2066: "LEFT-TO-RIGHT ISOLATE", 0x2067: "RIGHT-TO-LEFT ISOLATE",
	0x2068: "FIRST STRONG ISOLATE", 0x2069: "POP DIRECTIONAL ISOLATE", 0xfeff: "ZERO WIDTH NO-BREAK SPACE",
}

func unicodeName(r rune) string {
	if name, ok := unicodeNames[r]; ok {
		return name
	}
	return "UNKNOWN"
}
