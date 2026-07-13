package rules

import (
	"fmt"
	"strings"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
)

func windowsForbidden(path pathmodel.Path, meta audit.Metadata) []audit.Finding {
	const forbidden = `<>:"\|?*`
	count := 0
	affectedComponents := 0
	firstComponent := 0
	firstOffset := 0
	var firstByte byte
	for _, component := range path.Components() {
		componentMatches := 0
		for offset := 0; offset < len(component.Raw); offset++ {
			if !strings.ContainsRune(forbidden, rune(component.Raw[offset])) {
				continue
			}
			if count == 0 {
				firstComponent = component.Index
				firstOffset = offset
				firstByte = component.Raw[offset]
			}
			count++
			componentMatches++
		}
		if componentMatches > 0 {
			affectedComponents++
		}
	}
	if count == 0 {
		return nil
	}
	result := finding(meta, path, fmt.Sprintf(
		"path contains %d Windows-forbidden byte occurrence(s) across %d affected component(s); first is byte 0x%02X",
		count, affectedComponents, firstByte,
	))
	result.ComponentIndex = intPointer(firstComponent)
	result.Offset = intPointer(firstOffset)
	return []audit.Finding{result}
}

func windowsControls(path pathmodel.Path, meta audit.Metadata) []audit.Finding {
	count := 0
	affectedComponents := 0
	firstComponent := 0
	firstOffset := 0
	var firstByte byte
	for _, component := range path.Components() {
		componentMatches := 0
		for offset := 0; offset < len(component.Raw); offset++ {
			value := component.Raw[offset]
			if value < 0x01 || value > 0x1f {
				continue
			}
			if count == 0 {
				firstComponent = component.Index
				firstOffset = offset
				firstByte = value
			}
			count++
			componentMatches++
		}
		if componentMatches > 0 {
			affectedComponents++
		}
	}
	if count == 0 {
		return nil
	}
	result := finding(meta, path, fmt.Sprintf(
		"path contains %d Windows-forbidden ASCII control byte occurrence(s) across %d affected component(s); first is byte 0x%02X",
		count, affectedComponents, firstByte,
	))
	result.ComponentIndex = intPointer(firstComponent)
	result.Offset = intPointer(firstOffset)
	return []audit.Finding{result}
}

var reservedNames = func() map[string]struct{} {
	values := []string{"con", "prn", "aux", "nul"}
	for prefix := 1; prefix <= 9; prefix++ {
		values = append(values, fmt.Sprintf("com%d", prefix), fmt.Sprintf("lpt%d", prefix))
	}
	values = append(values, "com¹", "com²", "com³", "lpt¹", "lpt²", "lpt³")
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}()

func windowsReserved(path pathmodel.Path, meta audit.Metadata) []audit.Finding {
	count := 0
	firstComponent := 0
	for _, component := range path.Components() {
		trimmed := strings.TrimRight(component.Raw, " .")
		stem, _, _ := strings.Cut(trimmed, ".")
		if _, ok := reservedNames[asciiFold(stem)]; !ok {
			continue
		}
		if count == 0 {
			firstComponent = component.Index
		}
		count++
	}
	if count == 0 {
		return nil
	}
	result := finding(meta, path, fmt.Sprintf(
		"path contains %d Windows reserved device-name occurrence(s) across %d affected component(s)",
		count, count,
	))
	result.ComponentIndex = intPointer(firstComponent)
	return []audit.Finding{result}
}

func windowsTrailing(path pathmodel.Path, meta audit.Metadata) []audit.Finding {
	count := 0
	affectedComponents := 0
	firstComponent := 0
	firstOffset := 0
	firstComponentCount := 0
	for _, component := range path.Components() {
		if component.Raw == "" || !strings.ContainsRune(" .", rune(component.Raw[len(component.Raw)-1])) {
			continue
		}
		componentCount := len(component.Raw) - len(strings.TrimRight(component.Raw, " ."))
		if affectedComponents == 0 {
			firstComponent = component.Index
			firstOffset = len(component.Raw) - componentCount
			firstComponentCount = componentCount
		}
		count += componentCount
		affectedComponents++
	}
	if count == 0 {
		return nil
	}
	result := finding(meta, path, fmt.Sprintf(
		"path contains %d trailing period/space byte occurrence(s) across %d affected component(s); first affected component has %d trailing byte(s)",
		count, affectedComponents, firstComponentCount,
	))
	result.ComponentIndex = intPointer(firstComponent)
	result.Offset = intPointer(firstOffset)
	return []audit.Finding{result}
}

func asciiFold(value string) string {
	buffer := []byte(value)
	for i, b := range buffer {
		if b >= 'A' && b <= 'Z' {
			buffer[i] = b + ('a' - 'A')
		}
	}
	return string(buffer)
}
