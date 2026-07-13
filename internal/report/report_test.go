package report

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
	"github.com/bunta-expert/git-path-audit/internal/rules"
)

func hostileReport() audit.Report {
	return rules.Analyzer().Analyze("stdin0", [][]byte{
		[]byte("src/Foo.ts"), []byte("src/foo.ts"),
		[]byte("docs/한글.md"), []byte("docs/한글.md"),
		[]byte("line\nbreak"), []byte("rtl/ab\u202ecd"),
		[]byte("ansi\x1b[31m"),
		{'b', 'a', 'd', '/', 0xff},
	})
}

func TestTextOutputIsOneSafeLinePerFinding(t *testing.T) {
	input := hostileReport()
	var output bytes.Buffer
	if err := Write(&output, Text, input, "0.0.1"); err != nil {
		t.Fatal(err)
	}
	value := output.String()
	if !utf8.ValidString(value) || !strings.Contains(value, `\x0A`) || !strings.Contains(value, `\xFF`) || !strings.Contains(value, `\u{202E}`) {
		t.Fatalf("unsafe cases not visibly encoded: %q", value)
	}
	if lines := strings.Count(value, "\n"); lines != len(input.Findings)+1 {
		t.Fatalf("physical lines = %d, want %d", lines, len(input.Findings)+1)
	}
	assertNoRawUnsafe(t, output.Bytes(), true)
}

func TestReportersEscapePrimaryAndRelatedPathBoundaries(t *testing.T) {
	const helpURI = "https://example.invalid/rules#gpa103"
	input := audit.Report{
		SourceKind:   "stdin0",
		PathsScanned: 2,
		Catalog:      rules.Catalog(),
		Findings: []audit.Finding{{
			RuleID: "GPA103", Severity: audit.Error, Title: "ascii-case-collision",
			Message: "boundary test", HelpURI: helpURI,
			Primary: pathmodel.New([]byte(`p"\x0A`)),
			Related: []pathmodel.Path{pathmodel.New([]byte("r\n"))},
		}},
	}

	var textOutput bytes.Buffer
	if err := Write(&textOutput, Text, input, "0.0.1"); err != nil {
		t.Fatal(err)
	}
	textValue := textOutput.String()
	for _, want := range []string{`: "p\"\\x0A"`, `related=["r\x0A"]`, `[help=` + helpURI + `]`} {
		if !strings.Contains(textValue, want) {
			t.Errorf("text output missing %q: %q", want, textValue)
		}
	}
	if lines := strings.Count(textValue, "\n"); lines != 2 {
		t.Fatalf("text output has %d physical lines: %q", lines, textValue)
	}

	var jsonOutput bytes.Buffer
	if err := Write(&jsonOutput, JSON, input, "0.0.1"); err != nil {
		t.Fatal(err)
	}
	var parsedJSON struct {
		Findings []struct {
			HelpURI string `json:"help_uri"`
			Primary struct {
				Display string `json:"display_path"`
			} `json:"primary"`
			Related []struct {
				Display string `json:"display_path"`
			} `json:"related"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(jsonOutput.Bytes(), &parsedJSON); err != nil {
		t.Fatal(err)
	}
	if len(parsedJSON.Findings) != 1 || parsedJSON.Findings[0].HelpURI != helpURI ||
		parsedJSON.Findings[0].Primary.Display != `p\"\\x0A` ||
		len(parsedJSON.Findings[0].Related) != 1 || parsedJSON.Findings[0].Related[0].Display != `r\x0A` {
		t.Fatalf("unexpected JSON boundaries: %#v", parsedJSON.Findings)
	}

	var sarifOutput bytes.Buffer
	if err := Write(&sarifOutput, SARIF, input, "0.0.1"); err != nil {
		t.Fatal(err)
	}
	var parsedSARIF struct {
		Runs []struct {
			Results []struct {
				Properties struct {
					Display string `json:"display_path"`
				} `json:"properties"`
				Related []struct {
					Message struct {
						Text string `json:"text"`
					} `json:"message"`
					Properties struct {
						Display string `json:"display_path"`
					} `json:"properties"`
				} `json:"relatedLocations"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(sarifOutput.Bytes(), &parsedSARIF); err != nil {
		t.Fatal(err)
	}
	result := parsedSARIF.Runs[0].Results[0]
	if result.Properties.Display != `p\"\\x0A` || len(result.Related) != 1 ||
		result.Related[0].Properties.Display != `r\x0A` ||
		result.Related[0].Message.Text != `collision peer r\x0A` {
		t.Fatalf("unexpected SARIF boundaries: %#v", result)
	}
}

func TestJSONContractAndLosslessRawPath(t *testing.T) {
	input := hostileReport()
	var first, second bytes.Buffer
	if err := Write(&first, JSON, input, "0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := Write(&second, JSON, input, "0.0.1"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("JSON output is not deterministic")
	}
	assertASCIIJSON(t, first.Bytes())
	var parsed struct {
		SchemaVersion int `json:"schema_version"`
		Tool          struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"tool"`
		Source struct {
			Kind string `json:"kind"`
		} `json:"source"`
		Summary struct {
			PathsScanned int `json:"paths_scanned"`
			Errors       int `json:"errors"`
		} `json:"summary"`
		Findings []struct {
			Primary struct {
				Raw  string  `json:"raw_path_base64"`
				Path *string `json:"path"`
			} `json:"primary"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(first.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.SchemaVersion != 1 || parsed.Tool.Name != "git-path-audit" || parsed.Tool.Version != "0.0.1" || parsed.Source.Kind != "stdin0" || parsed.Summary.PathsScanned != 8 || parsed.Summary.Errors == 0 {
		t.Fatalf("unexpected JSON contract: %#v", parsed)
	}
	foundInvalid := false
	for _, finding := range parsed.Findings {
		raw, err := base64.StdEncoding.DecodeString(finding.Primary.Raw)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte{0xff}) {
			foundInvalid = true
			if finding.Primary.Path != nil {
				t.Fatal("invalid UTF-8 convenience path must be omitted")
			}
		}
	}
	if !foundInvalid {
		t.Fatal("invalid raw path was not preserved")
	}
}

func TestMachineReportsEscapeDELAndPreserveCollisionPaths(t *testing.T) {
	input := rules.Analyzer().Analyze("stdin0", [][]byte{{'A', 0x7f}, {'a', 0x7f}})
	if len(input.Findings) != 1 || input.Findings[0].RuleID != "GPA103" {
		t.Fatalf("DEL collision findings = %#v", input.Findings)
	}

	outputs := make(map[Format][]byte, 2)
	for _, format := range []Format{JSON, SARIF} {
		var first, second bytes.Buffer
		if err := Write(&first, format, input, "0.0.1"); err != nil {
			t.Fatal(err)
		}
		if err := Write(&second, format, input, "0.0.1"); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first.Bytes(), second.Bytes()) {
			t.Fatalf("%s output is not deterministic", format)
		}
		assertASCIIJSON(t, first.Bytes())
		if bytes.Contains(first.Bytes(), []byte{0x7f}) {
			t.Fatalf("%s contains raw DEL: %q", format, first.Bytes())
		}
		outputs[format] = append([]byte(nil), first.Bytes()...)
	}
	if !bytes.Contains(outputs[JSON], []byte(`\u007F`)) {
		t.Fatalf("JSON does not contain an escaped DEL: %s", outputs[JSON])
	}

	type decodedPath struct {
		Raw  string  `json:"raw_path_base64"`
		Path *string `json:"path"`
	}
	var parsedJSON struct {
		Findings []struct {
			Primary decodedPath   `json:"primary"`
			Related []decodedPath `json:"related"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(outputs[JSON], &parsedJSON); err != nil {
		t.Fatal(err)
	}
	if len(parsedJSON.Findings) != 1 || len(parsedJSON.Findings[0].Related) != 1 {
		t.Fatalf("unexpected JSON collision shape: %#v", parsedJSON.Findings)
	}
	assertPath := func(label string, got decodedPath, want []byte) {
		t.Helper()
		decoded, err := base64.StdEncoding.DecodeString(got.Raw)
		if err != nil || !bytes.Equal(decoded, want) {
			t.Fatalf("%s base64 = %q -> %x (%v), want %x", label, got.Raw, decoded, err, want)
		}
		if got.Path == nil || !bytes.Equal([]byte(*got.Path), want) {
			t.Fatalf("%s convenience path = %v, want %q", label, got.Path, want)
		}
	}
	assertPath("primary", parsedJSON.Findings[0].Primary, []byte{'A', 0x7f})
	assertPath("related", parsedJSON.Findings[0].Related[0], []byte{'a', 0x7f})

	var parsedSARIF struct {
		Runs []struct {
			Results []struct {
				Properties struct {
					Raw string `json:"raw_path_base64"`
				} `json:"properties"`
				Related []struct {
					Properties struct {
						Raw string `json:"raw_path_base64"`
					} `json:"properties"`
				} `json:"relatedLocations"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(outputs[SARIF], &parsedSARIF); err != nil {
		t.Fatal(err)
	}
	if len(parsedSARIF.Runs) != 1 || len(parsedSARIF.Runs[0].Results) != 1 ||
		len(parsedSARIF.Runs[0].Results[0].Related) != 1 {
		t.Fatalf("unexpected SARIF collision shape: %#v", parsedSARIF.Runs)
	}
	primaryRaw, err := base64.StdEncoding.DecodeString(parsedSARIF.Runs[0].Results[0].Properties.Raw)
	if err != nil || !bytes.Equal(primaryRaw, []byte{'A', 0x7f}) {
		t.Fatalf("SARIF primary raw = %x (%v)", primaryRaw, err)
	}
	relatedRaw, err := base64.StdEncoding.DecodeString(parsedSARIF.Runs[0].Results[0].Related[0].Properties.Raw)
	if err != nil || !bytes.Equal(relatedRaw, []byte{'a', 0x7f}) {
		t.Fatalf("SARIF related raw = %x (%v)", relatedRaw, err)
	}
}

func TestSARIFContractDescriptorsLocationsAndRoundTrip(t *testing.T) {
	input := hostileReport()
	var output bytes.Buffer
	if err := Write(&output, SARIF, input, "0.0.1"); err != nil {
		t.Fatal(err)
	}
	assertASCIIJSON(t, output.Bytes())
	var parsed struct {
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name  string `json:"name"`
					Rules []struct {
						ID string `json:"id"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID    string `json:"ruleId"`
				Locations []struct {
					Physical struct {
						Artifact struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
					} `json:"physicalLocation"`
				} `json:"locations"`
				Related []struct {
					ID int `json:"id"`
				} `json:"relatedLocations"`
				Properties struct {
					Raw string `json:"raw_path_base64"`
				} `json:"properties"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(output.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Version != "2.1.0" || len(parsed.Runs) != 1 || parsed.Runs[0].Tool.Driver.Name != "git-path-audit" || len(parsed.Runs[0].Tool.Driver.Rules) == 0 {
		t.Fatalf("unexpected SARIF header: %#v", parsed)
	}
	foundCollision := false
	for _, result := range parsed.Runs[0].Results {
		if len(result.Locations) != 1 {
			t.Fatalf("result has %d primary locations", len(result.Locations))
		}
		raw, err := base64.StdEncoding.DecodeString(result.Properties.Raw)
		if err != nil {
			t.Fatal(err)
		}
		decodedURI, err := url.PathUnescape(result.Locations[0].Physical.Artifact.URI)
		if err != nil || !bytes.Equal([]byte(decodedURI), raw) {
			t.Fatalf("URI/raw mismatch: %q %x %v", result.Locations[0].Physical.Artifact.URI, raw, err)
		}
		if result.RuleID == "GPA103" {
			foundCollision = len(result.Related) > 0 && result.Related[0].ID == 1
		}
	}
	if !foundCollision {
		t.Fatal("SARIF collision lacks deterministic related location")
	}
}

func TestReportBytesAreStableAcrossInputPermutations(t *testing.T) {
	forward := rules.Analyzer().Analyze("stdin0", [][]byte{
		[]byte("Foo"), []byte("foo"), []byte("name"), []byte("NAME."), []byte("Foo"),
	})
	reverse := rules.Analyzer().Analyze("stdin0", [][]byte{
		[]byte("NAME."), []byte("name"), []byte("foo"), []byte("Foo"),
	})
	for _, format := range []Format{Text, JSON, SARIF} {
		var first, second bytes.Buffer
		if err := Write(&first, format, forward, "0.0.1"); err != nil {
			t.Fatal(err)
		}
		if err := Write(&second, format, reverse, "0.0.1"); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first.Bytes(), second.Bytes()) {
			t.Errorf("%s report depends on input order", format)
		}
	}
}

func TestRepeatedLocalMatchesHaveLinearReportGrowth(t *testing.T) {
	render := func(t *testing.T, format Format, size int) int {
		t.Helper()
		raw := bytes.Repeat([]byte{'*'}, size)
		input := rules.Analyzer().Analyze("stdin0", [][]byte{raw})
		if len(input.Findings) != 1 || input.Findings[0].RuleID != "GPA201" {
			t.Fatalf("size %d findings = %#v", size, input.Findings)
		}
		var output bytes.Buffer
		if err := Write(&output, format, input, "0.0.1"); err != nil {
			t.Fatal(err)
		}
		return output.Len()
	}

	for _, format := range []Format{Text, JSON, SARIF} {
		t.Run(string(format), func(t *testing.T) {
			small := render(t, format, 512)
			large := render(t, format, 4096)
			if large > small*12 {
				t.Fatalf("report grew superlinearly: 512 bytes -> %d output bytes, 4096 bytes -> %d", small, large)
			}
		})
	}
}

func TestEmptyReportsAndWriterFailures(t *testing.T) {
	empty := rules.Analyzer().Analyze("index", nil)
	for _, format := range []Format{Text, JSON, SARIF} {
		t.Run(string(format), func(t *testing.T) {
			var output bytes.Buffer
			if err := Write(&output, format, empty, "0.0.1"); err != nil || output.Len() == 0 {
				t.Fatalf("empty report: len=%d err=%v", output.Len(), err)
			}
			if err := Write(failingWriter{}, format, empty, "0.0.1"); err == nil {
				t.Fatal("expected writer error")
			}
		})
	}
	if err := Write(&bytes.Buffer{}, Format("xml"), empty, "0.0.1"); err == nil {
		t.Fatal("unsupported format unexpectedly succeeded")
	}
	bad := audit.Report{Findings: []audit.Finding{{RuleID: "UNKNOWN", Primary: pathmodel.New([]byte("x"))}}}
	if err := Write(&bytes.Buffer{}, SARIF, bad, "0.0.1"); err == nil {
		t.Fatal("missing SARIF descriptor unexpectedly succeeded")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func assertASCIIJSON(t *testing.T, data []byte) {
	t.Helper()
	if !json.Valid(data) {
		t.Fatal("output is not valid JSON")
	}
	for _, value := range data {
		if value >= utf8.RuneSelf {
			t.Fatalf("raw non-ASCII byte 0x%02X in machine output", value)
		}
	}
	assertNoRawUnsafe(t, data, true)
}

func assertNoRawUnsafe(t *testing.T, data []byte, allowNewline bool) {
	t.Helper()
	for _, value := range data {
		if value < 0x20 && !(allowNewline && value == '\n') || value == 0x7f {
			t.Fatalf("raw control 0x%02X in output", value)
		}
	}
	for _, r := range string(data) {
		if pathmodel.IsUnsafeFormatRune(r) {
			t.Fatalf("raw unsafe rune U+%04X in output", r)
		}
	}
}

func TestPathDTOValidUTF8ConvenienceValue(t *testing.T) {
	dto := newPathDTO(pathmodel.New([]byte("한글.md")))
	if dto.Path == nil || string(*dto.Path) != "한글.md" || dto.RawPathBase64 == "" {
		t.Fatalf("path DTO = %#v", dto)
	}
	if got := fmt.Sprint(dto.DisplayPath); got != "한글.md" {
		t.Fatalf("display = %q", got)
	}
}

func TestASCIIJSONStringUsesValidJSONEscapesAndSurrogatePairs(t *testing.T) {
	data, err := json.Marshal(struct {
		Value asciiString `json:"value"`
	}{Value: asciiString("ESC:\x1b DEL:\x7f emoji:😀 bidi:\u202e")})
	if err != nil || !json.Valid(data) {
		t.Fatalf("marshal = %q, %v", data, err)
	}
	if bytes.Contains(data, []byte(`\x1b`)) || !bytes.Contains(data, []byte(`\u007F`)) ||
		!bytes.Contains(data, []byte(`\ud83d\ude00`)) && !bytes.Contains(data, []byte(`\uD83D\uDE00`)) {
		t.Fatalf("unexpected escapes: %s", data)
	}
	assertASCIIJSON(t, data)
}

func FuzzJSONRawPathBase64RoundTrip(f *testing.F) {
	f.Add([]byte("safe/한글.md"))
	f.Add([]byte{'x', '/', 0xff, 0x1b})
	f.Add([]byte{'A', 0x7f})
	f.Fuzz(func(t *testing.T, raw []byte) {
		input := audit.Report{
			SourceKind: "fuzz", PathsScanned: 1,
			Findings: []audit.Finding{{
				RuleID: "GPA001", Severity: audit.Error, Title: "fuzz", Message: "fuzz",
				Primary: pathmodel.New(raw),
			}},
		}
		var output bytes.Buffer
		if err := Write(&output, JSON, input, "0.0.1"); err != nil {
			t.Fatal(err)
		}
		assertASCIIJSON(t, output.Bytes())
		var parsed struct {
			Findings []struct {
				Primary struct {
					Raw  string  `json:"raw_path_base64"`
					Path *string `json:"path"`
				} `json:"primary"`
			} `json:"findings"`
		}
		if err := json.Unmarshal(output.Bytes(), &parsed); err != nil {
			t.Fatal(err)
		}
		if len(parsed.Findings) != 1 {
			t.Fatalf("findings = %d, want 1", len(parsed.Findings))
		}
		primary := parsed.Findings[0].Primary
		decoded, err := base64.StdEncoding.DecodeString(primary.Raw)
		if err != nil || !bytes.Equal(decoded, raw) {
			t.Fatalf("raw path did not round-trip: %x -> %x (%v)", raw, decoded, err)
		}
		if utf8.Valid(raw) {
			if primary.Path == nil || !bytes.Equal([]byte(*primary.Path), raw) {
				t.Fatalf("valid UTF-8 convenience path did not round-trip: %x -> %v", raw, primary.Path)
			}
		} else if primary.Path != nil {
			t.Fatalf("invalid UTF-8 path has convenience value %q", *primary.Path)
		}
	})
}
