package rules

import (
	"sort"
	"strings"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type setRule struct {
	meta audit.Metadata
	fn   func([]pathmodel.Path, audit.Metadata) []audit.Finding
}

func (r setRule) Metadata() audit.Metadata { return r.meta }
func (r setRule) Analyze(paths []pathmodel.Path) []audit.Finding {
	return r.fn(paths, r.meta)
}

type keyFunc func(pathmodel.Path) (string, bool)

func groups(paths []pathmodel.Path, key keyFunc) [][]pathmodel.Path {
	byKey := make(map[string][]pathmodel.Path)
	for _, path := range paths {
		value, eligible := key(path)
		if eligible {
			byKey[value] = append(byKey[value], path)
		}
	}
	var result [][]pathmodel.Path
	for _, members := range byKey {
		if len(members) < 2 {
			continue
		}
		sort.Slice(members, func(i, j int) bool { return members[i].Identity() < members[j].Identity() })
		result = append(result, members)
	}
	sort.Slice(result, func(i, j int) bool { return memberSignature(result[i]) < memberSignature(result[j]) })
	return result
}

func groupFinding(meta audit.Metadata, members []pathmodel.Path, message string) audit.Finding {
	return audit.Finding{
		RuleID: meta.ID, Severity: meta.DefaultSeverity, Title: meta.Name, Message: message,
		HelpURI: meta.Reference, Primary: members[0], Related: append([]pathmodel.Path(nil), members[1:]...),
	}
}

func memberSignature(members []pathmodel.Path) string {
	parts := make([]string, len(members))
	for i := range members {
		parts[i] = members[i].Identity()
	}
	return strings.Join(parts, "\x00")
}

func normalizationCollisions(paths []pathmodel.Path, meta audit.Metadata) []audit.Finding {
	type merged struct {
		members []pathmodel.Path
		forms   map[string]bool
	}
	byMembers := make(map[string]*merged)
	forms := []struct {
		name string
		form norm.Form
	}{{"NFC", norm.NFC}, {"NFD", norm.NFD}}
	for _, item := range forms {
		for _, members := range groups(paths, func(path pathmodel.Path) (string, bool) {
			if !path.ValidUTF8() {
				return "", false
			}
			parts := path.Components()
			normalized := make([]string, len(parts))
			for i, component := range parts {
				normalized[i] = item.form.String(component.Raw)
			}
			return strings.Join(normalized, "/"), true
		}) {
			signature := memberSignature(members)
			if byMembers[signature] == nil {
				byMembers[signature] = &merged{members: members, forms: make(map[string]bool)}
			}
			byMembers[signature].forms[item.name] = true
		}
	}
	keys := make([]string, 0, len(byMembers))
	for key := range byMembers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	findings := make([]audit.Finding, 0, len(keys))
	for _, key := range keys {
		item := byMembers[key]
		form := "NFC"
		if item.forms["NFC"] && item.forms["NFD"] {
			form = "NFC and NFD"
		} else if item.forms["NFD"] {
			form = "NFD"
		}
		findings = append(findings, groupFinding(meta, item.members, "paths collide after Unicode "+form+" normalization"))
	}
	return findings
}

func asciiCaseGroups(paths []pathmodel.Path) [][]pathmodel.Path {
	return groups(paths, func(path pathmodel.Path) (string, bool) { return asciiFold(path.Identity()), true })
}

func asciiCaseCollisions(paths []pathmodel.Path, meta audit.Metadata) []audit.Finding {
	collisions := asciiCaseGroups(paths)
	findings := make([]audit.Finding, 0, len(collisions))
	for _, members := range collisions {
		findings = append(findings, groupFinding(meta, members, "paths collide after ASCII-only case folding"))
	}
	return findings
}

func unicodeCaseCollisions(paths []pathmodel.Path, meta audit.Metadata) []audit.Finding {
	asciiSignatures := make(map[string]bool)
	for _, members := range asciiCaseGroups(paths) {
		asciiSignatures[memberSignature(members)] = true
	}
	folder := cases.Fold()
	collisions := groups(paths, func(path pathmodel.Path) (string, bool) {
		if !path.ValidUTF8() {
			return "", false
		}
		return folder.String(norm.NFC.String(path.Identity())), true
	})
	var findings []audit.Finding
	for _, members := range collisions {
		if asciiSignatures[memberSignature(members)] {
			continue
		}
		findings = append(findings, groupFinding(meta, members, "paths may collide after NFC plus Unicode full case folding; filesystem behavior varies"))
	}
	return findings
}

func windowsCanonicalCollisions(paths []pathmodel.Path, meta audit.Metadata) []audit.Finding {
	asciiSignatures := make(map[string]bool)
	for _, members := range asciiCaseGroups(paths) {
		asciiSignatures[memberSignature(members)] = true
	}
	trimmedByPath := make(map[string]bool, len(paths))
	collisions := groups(paths, func(path pathmodel.Path) (string, bool) {
		parts := path.Components()
		canonical := make([]string, len(parts))
		trimmed := false
		for i, component := range parts {
			value := strings.TrimRight(component.Raw, " .")
			trimmed = trimmed || value != component.Raw
			canonical[i] = asciiFold(value)
		}
		trimmedByPath[path.Identity()] = trimmed
		return strings.Join(canonical, "/"), true
	})
	var findings []audit.Finding
	for _, members := range collisions {
		if asciiSignatures[memberSignature(members)] {
			continue
		}
		participates := false
		for _, member := range members {
			participates = participates || trimmedByPath[member.Identity()]
		}
		if !participates {
			continue
		}
		findings = append(findings, groupFinding(meta, members, "paths collide after trailing period/space trimming and ASCII case folding in the bounded Windows model"))
	}
	return findings
}
