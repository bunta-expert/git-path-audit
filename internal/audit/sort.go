package audit

import (
	"bytes"
	"sort"
)

// SortFindings applies the normative stable finding order.
func SortFindings(findings []Finding) {
	for i := range findings {
		sort.Slice(findings[i].Related, func(a, b int) bool {
			return bytes.Compare(findings[i].Related[a].Raw(), findings[i].Related[b].Raw()) < 0
		})
	}
	sort.SliceStable(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if severityRank(a.Severity) != severityRank(b.Severity) {
			return severityRank(a.Severity) < severityRank(b.Severity)
		}
		if a.RuleID != b.RuleID {
			return a.RuleID < b.RuleID
		}
		if cmp := bytes.Compare(a.Primary.Raw(), b.Primary.Raw()); cmp != 0 {
			return cmp < 0
		}
		if cmp := compareRelated(a, b); cmp != 0 {
			return cmp < 0
		}
		if pointerValue(a.ComponentIndex) != pointerValue(b.ComponentIndex) {
			return pointerValue(a.ComponentIndex) < pointerValue(b.ComponentIndex)
		}
		return pointerValue(a.Offset) < pointerValue(b.Offset)
	})
}

func severityRank(severity Severity) int {
	switch severity {
	case Error:
		return 0
	case Warning:
		return 1
	default:
		return 2
	}
}

func pointerValue(value *int) int {
	if value == nil {
		return int(^uint(0) >> 1)
	}
	return *value
}

func compareRelated(a, b Finding) int {
	limit := len(a.Related)
	if len(b.Related) < limit {
		limit = len(b.Related)
	}
	for i := 0; i < limit; i++ {
		if cmp := bytes.Compare(a.Related[i].Raw(), b.Related[i].Raw()); cmp != 0 {
			return cmp
		}
	}
	switch {
	case len(a.Related) < len(b.Related):
		return -1
	case len(a.Related) > len(b.Related):
		return 1
	default:
		return 0
	}
}
