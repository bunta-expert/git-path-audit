package rules

import (
	"bytes"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

func analyze(values ...string) audit.Report {
	raw := make([][]byte, len(values))
	for i := range values {
		raw[i] = []byte(values[i])
	}
	return Analyzer().Analyze("stdin0", raw)
}

func ids(report audit.Report) []string {
	result := make([]string, len(report.Findings))
	for i, finding := range report.Findings {
		result[i] = finding.RuleID
	}
	return result
}

func hasID(report audit.Report, id string) bool {
	for _, finding := range report.Findings {
		if finding.RuleID == id {
			return true
		}
	}
	return false
}

func TestCatalogContainsEveryStableID(t *testing.T) {
	got := make([]string, 0, len(Catalog()))
	for _, item := range Catalog() {
		got = append(got, item.ID)
		if item.Name == "" || item.Description == "" || item.Help == "" || item.Reference == "" || item.Confidence == "" {
			t.Errorf("incomplete metadata: %#v", item)
		}
	}
	want := []string{"GPA001", "GPA002", "GPA101", "GPA102", "GPA103", "GPA104", "GPA105", "GPA106", "GPA201", "GPA202", "GPA203", "GPA204", "GPA205"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("catalog IDs = %v", got)
	}
}

func TestEveryRuleFindingHasHelpURI(t *testing.T) {
	raw := [][]byte{
		{0xff},
		{},
		[]byte("docs/한글.md"),
		[]byte("docs/한글.md"),
		[]byte("src/Foo.ts"),
		[]byte("src/foo.ts"),
		[]byte("Straße.txt"),
		[]byte("STRASSE.txt"),
		[]byte("bidi\u202ename"),
		[]byte("invisible\u200bname"),
		[]byte("bad?name"),
		[]byte("bad\x01name"),
		[]byte("CON.txt"),
		[]byte("trailing."),
		[]byte("windows/name"),
		[]byte("windows/NAME."),
	}
	report := Analyzer().Analyze("stdin0", raw)
	seen := make(map[string]bool)
	for _, finding := range report.Findings {
		seen[finding.RuleID] = true
		if finding.HelpURI == "" {
			t.Errorf("%s finding has no help URI", finding.RuleID)
		}
	}
	for _, metadata := range Catalog() {
		if !seen[metadata.ID] {
			t.Errorf("help URI corpus did not exercise %s", metadata.ID)
		}
	}
}

func TestInvalidUTF8AndStructure(t *testing.T) {
	for _, raw := range [][]byte{{0xff}, {'a', 0xc3, '('}, {'a', 0xe2, 0x82}} {
		report := Analyzer().Analyze("stdin0", [][]byte{raw})
		if !hasID(report, "GPA001") {
			t.Errorf("%x missing GPA001: %v", raw, ids(report))
		}
	}
	for _, value := range []string{"", "/a", "a/", "a//b", ".", "a/./b", "..", "a/../b"} {
		if report := analyze(value); !hasID(report, "GPA002") {
			t.Errorf("%q missing GPA002: %v", value, ids(report))
		}
	}
	if report := analyze("valid/path"); hasID(report, "GPA001") || hasID(report, "GPA002") {
		t.Fatalf("valid path flagged: %v", ids(report))
	}
}

func TestUTF8BoundaryMatrix(t *testing.T) {
	invalid := []struct {
		name string
		raw  []byte
	}{
		{"overlong-two-byte", []byte{0xc0, 0xaf}},
		{"overlong-three-byte", []byte{0xe0, 0x80, 0xaf}},
		{"overlong-four-byte", []byte{0xf0, 0x80, 0x80, 0xaf}},
		{"surrogate-low-boundary", []byte{0xed, 0xa0, 0x80}},
		{"surrogate-high-boundary", []byte{0xed, 0xbf, 0xbf}},
		{"above-unicode-maximum", []byte{0xf4, 0x90, 0x80, 0x80}},
		{"invalid-leading-byte", []byte{0xf5, 0x80, 0x80, 0x80}},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			report := Analyzer().Analyze("stdin0", [][]byte{test.raw})
			if !hasID(report, "GPA001") {
				t.Fatalf("%x missing GPA001: %v", test.raw, ids(report))
			}
			assertNoIDs(t, report, "GPA101", "GPA102", "GPA104", "GPA105", "GPA106")
		})
	}

	valid := []rune{0x0000, 0x007f, 0x0080, 0x07ff, 0x0800, 0xffff, 0x10000, 0x10ffff}
	for _, r := range valid {
		t.Run(fmt.Sprintf("U+%04X", r), func(t *testing.T) {
			report := analyze("prefix" + string(r) + "suffix")
			if hasID(report, "GPA001") {
				t.Fatalf("valid boundary U+%04X flagged: %v", r, ids(report))
			}
		})
	}
}

func TestInvalidUTF8SkipsEveryUnicodeRule(t *testing.T) {
	lossyNormalizationA := append([]byte("prefix/"), 0xff)
	lossyNormalizationA = append(lossyNormalizationA, []byte("Å")...)
	lossyNormalizationB := append([]byte("prefix/"), 0xfe)
	lossyNormalizationB = append(lossyNormalizationB, []byte("A\u030A")...)
	unsafeFormats := append([]byte("prefix/"), 0xfd)
	unsafeFormats = append(unsafeFormats, []byte("suffix\u202e\u200b")...)
	report := Analyzer().Analyze("stdin0", [][]byte{lossyNormalizationA, lossyNormalizationB, unsafeFormats})
	if !hasID(report, "GPA001") {
		t.Fatalf("missing GPA001: %v", ids(report))
	}
	assertNoIDs(t, report, "GPA101", "GPA102", "GPA104", "GPA105", "GPA106")
}

func TestNormalizationRules(t *testing.T) {
	for _, nfc := range []string{"docs/한글.md", "docs/é.md", "emoji/😀.md"} {
		if report := analyze(nfc); hasID(report, "GPA101") || hasID(report, "GPA102") {
			t.Errorf("NFC path %q flagged by normalization rules: %v", nfc, ids(report))
		}
	}

	composed := "docs/한글.md"
	decomposed := "docs/한글.md"
	report := analyze(composed, decomposed)
	if !hasID(report, "GPA101") || !hasID(report, "GPA102") {
		t.Fatalf("normalization IDs = %v", ids(report))
	}
	if findingCount(report, "GPA102") != 1 {
		t.Fatalf("expected one merged normalization collision: %#v", report.Findings)
	}
	three := analyze("x/Å", "x/A\u030A", "x/Å")
	finding := firstFinding(t, three, "GPA102")
	if len(finding.Related) != 2 {
		t.Fatalf("three-way related count = %d", len(finding.Related))
	}

	nested := analyze("root/section/Å/file", "root/section/A\u030A/file")
	if !hasID(nested, "GPA101") || !hasID(nested, "GPA102") {
		t.Fatalf("nested normalization IDs = %v", ids(nested))
	}
}

func TestCaseCollisionConfidenceIsSeparated(t *testing.T) {
	ascii := analyze("src/Foo.ts", "src/foo.ts", "src/FOO.ts")
	if !hasID(ascii, "GPA103") || hasID(ascii, "GPA104") {
		t.Fatalf("ASCII collision IDs = %v", ids(ascii))
	}
	unicode := analyze("Straße.txt", "STRASSE.txt")
	finding := firstFinding(t, unicode, "GPA104")
	if finding.Severity != audit.Warning || !strings.Contains(finding.Message, "may collide") {
		t.Fatalf("Unicode collision confidence: %#v", finding)
	}

	nestedASCII := analyze("root/Section/File.TXT", "root/section/file.txt")
	if !hasID(nestedASCII, "GPA103") || hasID(nestedASCII, "GPA104") {
		t.Fatalf("nested ASCII collision IDs = %v", ids(nestedASCII))
	}

	normalizationPlusCase := analyze("root/Å/File.txt", "root/a\u030A/file.TXT")
	if !hasID(normalizationPlusCase, "GPA101") || !hasID(normalizationPlusCase, "GPA104") {
		t.Fatalf("normalization-plus-case IDs = %v", ids(normalizationPlusCase))
	}
	assertNoIDs(t, normalizationPlusCase, "GPA102", "GPA103")
}

func TestUnicodeTablesAreFrozenAtVersion15(t *testing.T) {
	if cases.UnicodeVersion != "15.0.0" {
		t.Fatalf("cases Unicode version = %q, want 15.0.0", cases.UnicodeVersion)
	}
	if norm.Version != "15.0.0" {
		t.Fatalf("normalization Unicode version = %q, want 15.0.0", norm.Version)
	}

	unicode17NormalizationPair := analyze(string(rune(0x105c9)), string(rune(0x105d2))+"\u0307")
	assertNoIDs(t, unicode17NormalizationPair, "GPA101", "GPA102", "GPA104")

	unicode16CasePair := analyze(string(rune(0x1c89)), string(rune(0x1c8a)))
	assertNoIDs(t, unicode16CasePair, "GPA104")
}

func TestEveryBidiAndInvisibleCodePoint(t *testing.T) {
	bidi := []rune{0x061c, 0x200e, 0x200f, 0x202a, 0x202b, 0x202c, 0x202d, 0x202e, 0x2066, 0x2067, 0x2068, 0x2069}
	invisible := []rune{0x00ad, 0x034f, 0x180e, 0x200b, 0x200c, 0x200d, 0x2060, 0x2061, 0x2062, 0x2063, 0x2064, 0xfeff}
	for _, test := range []struct {
		id    string
		runes []rune
	}{{"GPA105", bidi}, {"GPA106", invisible}} {
		for _, r := range test.runes {
			report := analyze("a" + string(r) + "b")
			finding := firstFinding(t, report, test.id)
			if !strings.Contains(finding.Message, fmt.Sprintf("U+%04X", r)) {
				t.Errorf("U+%04X message = %q", r, finding.Message)
			}
		}
	}
}

func TestEveryWindowsForbiddenAndControlByte(t *testing.T) {
	for _, char := range []byte(`<>:"\|?*`) {
		report := Analyzer().Analyze("stdin0", [][][]byte{{{'a', char, 'b'}}}[0])
		if !hasID(report, "GPA201") {
			t.Errorf("0x%02X missing GPA201: %v", char, ids(report))
		}
	}
	for value := byte(1); value <= 31; value++ {
		report := Analyzer().Analyze("stdin0", [][][]byte{{{'a', value, 'b'}}}[0])
		if !hasID(report, "GPA202") {
			t.Errorf("0x%02X missing GPA202: %v", value, ids(report))
		}
	}
}

func TestWindowsReservedNames(t *testing.T) {
	base := []string{"CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9", "COM¹", "COM²", "COM³", "LPT¹", "LPT²", "LPT³"}
	for _, name := range base {
		for _, value := range []string{name, strings.ToLower(name), "dir/" + name + ".txt", name + ".tar.gz", name + " ."} {
			if report := analyze(value); !hasID(report, "GPA203") {
				t.Errorf("%q missing GPA203: %v", value, ids(report))
			}
		}
	}
	for _, safe := range []string{"COM0", "COM10", "LPT0", "CONSOLE", ".git", "normal"} {
		if report := analyze(safe); hasID(report, "GPA203") {
			t.Errorf("%q unexpectedly reserved", safe)
		}
	}
	for _, mixed := range []string{"cOn", "pRn.txt", "aUx.tar.gz", "nUl", "cOm1.log", "lPt9.data", "CoM¹.json", "LpT³.cache"} {
		if report := analyze(mixed); !hasID(report, "GPA203") {
			t.Errorf("mixed-case reserved name %q missing GPA203: %v", mixed, ids(report))
		}
	}
}

func TestDotGitDoesNotExpandTheBoundedWindowsRules(t *testing.T) {
	report := analyze(".git", "nested/.GIT/config", "ordinary/git/path")
	assertNoIDs(t, report, "GPA201", "GPA202", "GPA203", "GPA204", "GPA205")
}

func TestWindowsTrailingAndCanonicalCollision(t *testing.T) {
	for _, value := range []string{"name.", "name ", "dir./file", "a...", "a . "} {
		if report := analyze(value); !hasID(report, "GPA204") {
			t.Errorf("%q missing GPA204: %v", value, ids(report))
		}
	}
	report := analyze("assets/name", "assets/NAME.", "assets/name ")
	finding := firstFinding(t, report, "GPA205")
	if len(finding.Related) != 2 {
		t.Fatalf("canonical group related = %d", len(finding.Related))
	}
	pureCase := analyze("readme", "README")
	if !hasID(pureCase, "GPA103") || hasID(pureCase, "GPA205") {
		t.Fatalf("pure case suppression IDs = %v", ids(pureCase))
	}

	for _, values := range [][]string{
		{"foo.", "FOO."},
		{"foo.", "FOO.", "FoO."},
	} {
		redundantTrim := analyze(values...)
		if !hasID(redundantTrim, "GPA103") || hasID(redundantTrim, "GPA205") {
			t.Fatalf("complete ASCII group %q duplicated by GPA205: %v", values, ids(redundantTrim))
		}
	}

	trimAddedGroup := analyze("foo", "FOO", "foo.")
	trimAddedFinding := firstFinding(t, trimAddedGroup, "GPA205")
	if len(trimAddedFinding.Related) != 2 {
		t.Fatalf("trim-added canonical group related = %d", len(trimAddedFinding.Related))
	}
}

func TestLocalRuleFindingsAreBoundedPerPath(t *testing.T) {
	manyReserved := strings.TrimSuffix(strings.Repeat("CON/", 4096), "/")
	manyTrailing := strings.TrimSuffix(strings.Repeat("x./", 4096), "/")
	tests := []struct {
		name          string
		id            string
		value         string
		wantCountText string
		wantPartsText string
		wantOffset    *int
	}{
		{"bidi", "GPA105", strings.Repeat("\u202e", 4096) + "/" + strings.Repeat("\u2066", 2048), "6144", "2 affected component(s)", intPointer(0)},
		{"invisible", "GPA106", strings.Repeat("\u200b", 4096) + "/" + strings.Repeat("\ufeff", 2048), "6144", "2 affected component(s)", intPointer(0)},
		{"forbidden", "GPA201", strings.Repeat("*", 4096) + "/" + strings.Repeat("?", 2048), "6144", "2 affected component(s)", intPointer(0)},
		{"control", "GPA202", strings.Repeat("\x01", 4096) + "/" + strings.Repeat("\x1f", 2048), "6144", "2 affected component(s)", intPointer(0)},
		{"reserved", "GPA203", manyReserved, "4096", "4096 affected component(s)", nil},
		{"trailing", "GPA204", manyTrailing, "4096", "4096 affected component(s)", intPointer(1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			report := analyze(test.value)
			if got := findingCount(report, test.id); got != 1 {
				t.Fatalf("%s finding count = %d, want 1", test.id, got)
			}
			finding := firstFinding(t, report, test.id)
			if finding.ComponentIndex == nil || *finding.ComponentIndex != 0 {
				t.Fatalf("%s first component = %v, want 0", test.id, finding.ComponentIndex)
			}
			if !reflect.DeepEqual(finding.Offset, test.wantOffset) {
				t.Fatalf("%s first offset = %v, want %v", test.id, finding.Offset, test.wantOffset)
			}
			if !strings.Contains(finding.Message, test.wantCountText) || !strings.Contains(finding.Message, test.wantPartsText) {
				t.Fatalf("%s summary message = %q", test.id, finding.Message)
			}
		})
	}
}

func TestInvalidUTF8StillGetsByteSafeWindowsRules(t *testing.T) {
	report := Analyzer().Analyze("stdin0", [][]byte{{'C', 'O', 'N', '.', 0xff}, {'a', '?', 0xff}})
	for _, id := range []string{"GPA001", "GPA201", "GPA203"} {
		if !hasID(report, id) {
			t.Errorf("missing %s: %v", id, ids(report))
		}
	}
}

func TestAnalysisIsDeterministicAndDeduplicates(t *testing.T) {
	inputs := []string{"Foo", "foo", "한글", "한글", "name.", "name", "Foo"}
	forward := analyze(inputs...)
	for i, j := 0, len(inputs)-1; i < j; i, j = i+1, j-1 {
		inputs[i], inputs[j] = inputs[j], inputs[i]
	}
	reverse := analyze(inputs...)
	if forward.PathsScanned != 6 || !reflect.DeepEqual(forward, reverse) {
		t.Fatalf("nondeterministic reports:\n%#v\n%#v", forward, reverse)
	}
	severities := make([]audit.Severity, len(forward.Findings))
	for i := range forward.Findings {
		severities[i] = forward.Findings[i].Severity
	}
	if !sort.SliceIsSorted(severities, func(i, j int) bool { return severityTestRank(severities[i]) < severityTestRank(severities[j]) }) {
		t.Fatalf("findings not severity-sorted: %v", severities)
	}
	for _, finding := range forward.Findings {
		if finding.HelpURI == "" {
			t.Errorf("%s finding has no help URI", finding.RuleID)
		}
	}
}

func findingCount(report audit.Report, id string) int {
	count := 0
	for _, finding := range report.Findings {
		if finding.RuleID == id {
			count++
		}
	}
	return count
}

func firstFinding(t *testing.T, report audit.Report, id string) audit.Finding {
	t.Helper()
	for _, finding := range report.Findings {
		if finding.RuleID == id {
			return finding
		}
	}
	t.Fatalf("missing %s in %v", id, ids(report))
	return audit.Finding{}
}

func assertNoIDs(t *testing.T, report audit.Report, unwanted ...string) {
	t.Helper()
	for _, id := range unwanted {
		if hasID(report, id) {
			t.Errorf("unexpected %s in %v", id, ids(report))
		}
	}
}

func severityTestRank(value audit.Severity) int {
	switch value {
	case audit.Error:
		return 0
	case audit.Warning:
		return 1
	default:
		return 2
	}
}

func FuzzAnalyzerPermutationInvariant(f *testing.F) {
	f.Add([]byte("Foo"), []byte("foo"), []byte("name."))
	f.Add([]byte("한글"), []byte("한글"), []byte{0xff})
	f.Fuzz(func(t *testing.T, a, b, c []byte) {
		forward := Analyzer().Analyze("stdin0", [][]byte{a, b, c, a})
		reverse := Analyzer().Analyze("stdin0", [][]byte{c, b, a})
		if !reflect.DeepEqual(forward, reverse) {
			t.Fatalf("analysis depends on input order")
		}
		for _, finding := range forward.Findings {
			for _, related := range finding.Related {
				if bytes.Equal(related.Raw(), finding.Primary.Raw()) {
					t.Fatal("collision contains its primary as a related member")
				}
			}
		}
	})
}

var benchmarkReport audit.Report

func BenchmarkAnalyzer100KASCII(b *testing.B) {
	paths := make([][]byte, 100_000)
	for i := range paths {
		paths[i] = []byte(fmt.Sprintf("packages/pkg%06d/file.go", i))
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkReport = Analyzer().Analyze("stdin0", paths)
	}
}

func BenchmarkAnalyzer100KUnicode(b *testing.B) {
	paths := make([][]byte, 100_000)
	for i := range paths {
		paths[i] = []byte(fmt.Sprintf("패키지/모듈%06d/파일.go", i))
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkReport = Analyzer().Analyze("stdin0", paths)
	}
}
