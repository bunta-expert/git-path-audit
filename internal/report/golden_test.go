package report

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"github.com/bunta-expert/git-path-audit/internal/rules"
)

func TestGoldenReports(t *testing.T) {
	invalid := rules.Analyzer().Analyze("stdin0", [][]byte{{'b', 'a', 'd', '/', 0xff}})
	collision := rules.Analyzer().Analyze("stdin0", [][]byte{[]byte("Foo"), []byte("foo")})
	hostile := rules.Analyzer().Analyze("stdin0", [][]byte{
		[]byte("line\nbreak"), []byte("rtl/ab\u202ecd"), {'x', '/', 0xff},
	})
	mixed := rules.Analyzer().Analyze("stdin0", [][]byte{
		[]byte("docs/한글.md"), []byte("docs/한글.md"), []byte("Foo"), []byte("foo"),
	})
	empty := rules.Analyzer().Analyze("index", nil)

	cases := map[string]struct {
		format Format
		report audit.Report
	}{
		"clean.txt":         {Text, rules.Analyzer().Analyze("stdin0", [][]byte{[]byte("safe/path.txt")})},
		"mixed.txt":         {Text, mixed},
		"hostile.txt":       {Text, hostile},
		"invalid.json":      {JSON, invalid},
		"collision.json":    {JSON, collision},
		"all-levels.sarif":  {SARIF, hostileReport()},
		"collision.sarif":   {SARIF, collision},
		"empty-report.json": {JSON, empty},
	}
	names := make([]string, 0, len(cases))
	for name := range cases {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			var got bytes.Buffer
			item := cases[name]
			if err := Write(&got, item.format, item.report, "0.0.1"); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("..", "..", "testdata", "golden", name)
			if os.Getenv("UPDATE_GOLDEN") == "1" {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, got.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Fatalf("golden mismatch for %s; review and run UPDATE_GOLDEN=1 go test ./internal/report", name)
			}
		})
	}
}
