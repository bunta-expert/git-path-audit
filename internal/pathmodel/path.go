// Package pathmodel preserves Git path bytes without host filesystem interpretation.
package pathmodel

import "unicode/utf8"

// Path is an immutable repository-relative Git path byte sequence.
type Path struct {
	raw string
}

// New constructs a Path by copying raw bytes.
func New(raw []byte) Path {
	return Path{raw: string(raw)}
}

// Identity returns an immutable byte-preserving map/sort key.
func (p Path) Identity() string {
	return p.raw
}

// Raw returns an owned copy of the original bytes.
func (p Path) Raw() []byte {
	return []byte(p.raw)
}

// ValidUTF8 reports whether the complete path is valid UTF-8.
func (p Path) ValidUTF8() bool {
	return utf8.ValidString(p.raw)
}

// Component identifies one slash-separated raw path component.
type Component struct {
	Index int
	Start int
	Raw   string
}

// Components splits only on the Git separator byte '/'. Empty components are retained.
func (p Path) Components() []Component {
	components := make([]Component, 0, 4)
	start := 0
	index := 0
	for i := 0; i <= len(p.raw); i++ {
		if i != len(p.raw) && p.raw[i] != '/' {
			continue
		}
		components = append(components, Component{Index: index, Start: start, Raw: p.raw[start:i]})
		start = i + 1
		index++
	}
	return components
}
