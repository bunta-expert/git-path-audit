package rules

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
	"golang.org/x/text/unicode/norm"
)

type localRule struct {
	meta audit.Metadata
	fn   func(pathmodel.Path, audit.Metadata) []audit.Finding
}

func (r localRule) Metadata() audit.Metadata { return r.meta }
func (r localRule) Analyze(path pathmodel.Path) []audit.Finding {
	return r.fn(path, r.meta)
}

func finding(meta audit.Metadata, path pathmodel.Path, message string) audit.Finding {
	return audit.Finding{
		RuleID: meta.ID, Severity: meta.DefaultSeverity, Title: meta.Name, Message: message,
		HelpURI: meta.Reference, Primary: path,
	}
}

func invalidUTF8(path pathmodel.Path, meta audit.Metadata) []audit.Finding {
	if path.ValidUTF8() {
		return nil
	}
	raw := path.Raw()
	offset := 0
	for offset < len(raw) {
		_, size := utf8.DecodeRune(raw[offset:])
		if size == 1 && raw[offset] >= utf8.RuneSelf {
			break
		}
		offset += size
	}
	result := finding(meta, path, fmt.Sprintf("path contains invalid UTF-8 at byte offset %d", offset))
	result.Offset = intPointer(offset)
	return []audit.Finding{result}
}

func invalidStructure(path pathmodel.Path, meta audit.Metadata) []audit.Finding {
	components := path.Components()
	var reason string
	component := 0
	switch {
	case len(path.Raw()) == 0:
		reason = "path is empty"
	case path.Raw()[0] == '/':
		reason = "path begins with '/'"
	case path.Raw()[len(path.Raw())-1] == '/':
		reason = "path ends with '/'"
		component = len(components) - 1
	default:
		for _, item := range components {
			switch item.Raw {
			case "":
				reason = "path contains an empty component"
				component = item.Index
			case ".":
				reason = "path contains a '.' component"
				component = item.Index
			case "..":
				reason = "path contains a '..' component"
				component = item.Index
			}
			if reason != "" {
				break
			}
		}
	}
	if reason == "" {
		return nil
	}
	result := finding(meta, path, reason)
	result.ComponentIndex = intPointer(component)
	return []audit.Finding{result}
}

func nonNFC(path pathmodel.Path, meta audit.Metadata) []audit.Finding {
	if !path.ValidUTF8() || norm.NFC.String(path.Identity()) == path.Identity() {
		return nil
	}
	var affected []string
	first := 0
	for _, component := range path.Components() {
		if norm.NFC.String(component.Raw) != component.Raw {
			if len(affected) == 0 {
				first = component.Index
			}
			affected = append(affected, fmt.Sprint(component.Index))
		}
	}
	result := finding(meta, path, "path is not NFC; affected component indexes: "+strings.Join(affected, ", "))
	result.ComponentIndex = intPointer(first)
	return []audit.Finding{result}
}

func intPointer(value int) *int { return &value }
