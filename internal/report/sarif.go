package report

import (
	"fmt"
	"io"
	"sort"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
)

type sarifLog struct {
	Version string     `json:"version"`
	Schema  string     `json:"$schema"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name            string                `json:"name"`
	SemanticVersion asciiString           `json:"semanticVersion"`
	Rules           []sarifRuleDescriptor `json:"rules"`
}

type sarifRuleDescriptor struct {
	ID                   string                    `json:"id"`
	Name                 asciiString               `json:"name"`
	ShortDescription     sarifMessage              `json:"shortDescription"`
	FullDescription      sarifMessage              `json:"fullDescription"`
	HelpURI              asciiString               `json:"helpUri"`
	DefaultConfiguration sarifDefaultConfiguration `json:"defaultConfiguration"`
	Properties           sarifRuleProperties       `json:"properties"`
}

type sarifDefaultConfiguration struct {
	Level audit.Severity `json:"level"`
}

type sarifRuleProperties struct {
	Confidence asciiString `json:"confidence"`
}

type sarifResult struct {
	RuleID           string              `json:"ruleId"`
	Level            audit.Severity      `json:"level"`
	Message          sarifMessage        `json:"message"`
	Locations        []sarifLocation     `json:"locations"`
	RelatedLocations []sarifLocation     `json:"relatedLocations,omitempty"`
	Properties       sarifPathProperties `json:"properties"`
}

type sarifMessage struct {
	Text asciiString `json:"text"`
}

type sarifLocation struct {
	ID               int                   `json:"id,omitempty"`
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
	Message          *sarifMessage         `json:"message,omitempty"`
	Properties       *sarifPathProperties  `json:"properties,omitempty"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
}

type sarifArtifactLocation struct {
	URI asciiString `json:"uri"`
}

type sarifPathProperties struct {
	RawPathBase64  string      `json:"raw_path_base64"`
	DisplayPath    asciiString `json:"display_path"`
	ComponentIndex *int        `json:"component_index,omitempty"`
	Offset         *int        `json:"offset,omitempty"`
}

func writeSARIF(w io.Writer, input audit.Report, toolVersion string) error {
	byID := make(map[string]audit.Metadata, len(input.Catalog))
	for _, item := range input.Catalog {
		byID[item.ID] = item
	}
	emitted := make(map[string]bool)
	for _, finding := range input.Findings {
		if _, ok := byID[finding.RuleID]; !ok {
			return fmt.Errorf("missing rule descriptor for %s", finding.RuleID)
		}
		emitted[finding.RuleID] = true
	}
	ids := make([]string, 0, len(emitted))
	for id := range emitted {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	descriptors := make([]sarifRuleDescriptor, 0, len(ids))
	for _, id := range ids {
		item := byID[id]
		descriptors = append(descriptors, sarifRuleDescriptor{
			ID: item.ID, Name: asciiString(item.Name), ShortDescription: sarifMessage{asciiString(item.Description)},
			FullDescription: sarifMessage{asciiString(item.Help)}, HelpURI: asciiString(item.Reference),
			DefaultConfiguration: sarifDefaultConfiguration{Level: item.DefaultSeverity},
			Properties:           sarifRuleProperties{Confidence: asciiString(item.Confidence)},
		})
	}
	results := make([]sarifResult, len(input.Findings))
	for i, finding := range input.Findings {
		primaryProperties := pathProperties(finding.Primary, finding.ComponentIndex, finding.Offset)
		item := sarifResult{
			RuleID: finding.RuleID, Level: finding.Severity, Message: sarifMessage{asciiString(finding.Message)},
			Locations: []sarifLocation{location(finding.Primary)}, Properties: primaryProperties,
		}
		for relatedIndex, related := range finding.Related {
			message := sarifMessage{Text: asciiString("collision peer " + pathmodel.Display(related.Raw()))}
			properties := pathProperties(related, nil, nil)
			relatedLocation := location(related)
			relatedLocation.ID = relatedIndex + 1
			relatedLocation.Message = &message
			relatedLocation.Properties = &properties
			item.RelatedLocations = append(item.RelatedLocations, relatedLocation)
		}
		results[i] = item
	}
	document := sarifLog{
		Version: "2.1.0",
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Runs: []sarifRun{{
			Tool:    sarifTool{Driver: sarifDriver{Name: "git-path-audit", SemanticVersion: asciiString(toolVersion), Rules: descriptors}},
			Results: results,
		}},
	}
	data, err := marshalDocument(document)
	if err != nil {
		return err
	}
	return writeDocument(w, data)
}

func location(path pathmodel.Path) sarifLocation {
	return sarifLocation{PhysicalLocation: sarifPhysicalLocation{ArtifactLocation: sarifArtifactLocation{URI: asciiString(pathmodel.ArtifactURI(path.Raw()))}}}
}

func pathProperties(path pathmodel.Path, componentIndex, offset *int) sarifPathProperties {
	dto := newPathDTO(path)
	return sarifPathProperties{RawPathBase64: dto.RawPathBase64, DisplayPath: dto.DisplayPath, ComponentIndex: componentIndex, Offset: offset}
}
