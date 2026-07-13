package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bunta-expert/git-path-audit/internal/audit"
)

func run(args []string, input []byte) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(args, bytes.NewReader(input), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestHelpAndVersion(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"--help"}, {"-h"}, {"scan", "--help"}} {
		code, stdout, stderr := run(args, nil)
		if code != 0 || !strings.Contains(stdout, "--stdin0") || stderr != "" {
			t.Fatalf("%v -> %d %q %q", args, code, stdout, stderr)
		}
		for _, invocation := range []string{"git-path-audit help", "git-path-audit --help", "git-path-audit -h", "git-path-audit --version"} {
			if !strings.Contains(stdout, invocation) {
				t.Errorf("%v help omits %q", args, invocation)
			}
		}
	}
	for _, args := range [][]string{{"version"}, {"--version"}} {
		code, stdout, stderr := run(args, nil)
		if code != 0 || stdout != "0.0.1\n" || stderr != "" {
			t.Fatalf("%v -> %d %q %q", args, code, stdout, stderr)
		}
	}
	if code, _, _ := run([]string{"version", "extra"}, nil); code != 2 {
		t.Fatalf("version extra exit = %d", code)
	}
}

func TestHelpAndVersionWriteFailuresExitTwo(t *testing.T) {
	cases := []struct {
		args []string
		name string
	}{
		{[]string{"help"}, "help"},
		{[]string{"--help"}, "help"},
		{[]string{"-h"}, "help"},
		{[]string{"scan", "--help"}, "help"},
		{[]string{"version"}, "version"},
		{[]string{"--version"}, "version"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, "_"), func(t *testing.T) {
			var stderr bytes.Buffer
			code := Run(tc.args, bytes.NewReader(nil), failingWriter{}, &stderr)
			if code != 2 || !strings.Contains(stderr.String(), "write "+tc.name) {
				t.Fatalf("%v -> %d %q", tc.args, code, stderr.String())
			}
		})
	}
}

func TestUsageErrorsExitTwoWithoutReport(t *testing.T) {
	cases := [][]string{
		{"--staged", "--stdin0"}, {"--tree", "HEAD", "--staged"}, {"--tree"}, {"--tree="},
		{"--stdin0", "."}, {"--format", "yaml", "--stdin0"}, {"--format"}, {"--unknown"},
		{"one", "two"},
	}
	for _, args := range cases {
		code, stdout, stderr := run(args, nil)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "git-path-audit:") {
			t.Errorf("%v -> %d %q %q", args, code, stdout, stderr)
		}
	}
}

func TestUsageErrorsEncodeHostileArgumentsExactlyOnce(t *testing.T) {
	const suffix = "\nRun 'git-path-audit help' for usage.\n"
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "unknown-flag-raw-escape",
			args: []string{"--bad\x1b[31m"},
			want: "git-path-audit: unknown flag --bad\\x1B[31m" + suffix,
		},
		{
			name: "unknown-flag-literal-escape",
			args: []string{`--bad\x1B`},
			want: "git-path-audit: unknown flag --bad\\\\x1B" + suffix,
		},
		{
			name: "format-raw-escape",
			args: []string{"--format", "bad\x1b[31m"},
			want: "git-path-audit: invalid format bad\\x1B[31m (want text, json, or sarif)" + suffix,
		},
		{
			name: "format-literal-escape",
			args: []string{"--format", `bad\x1B`},
			want: "git-path-audit: invalid format bad\\\\x1B (want text, json, or sarif)" + suffix,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := run(tc.args, nil)
			if code != 2 || stdout != "" || stderr != tc.want {
				t.Fatalf("%v -> code=%d stdout=%q stderr=%q, want %q", tc.args, code, stdout, stderr, tc.want)
			}
		})
	}
}

func TestOperationalErrorsEncodeHostileTextExactlyOnce(t *testing.T) {
	var stderr bytes.Buffer
	err := errors.New("source failed: line\nquote\"slash\\x1B and esc \x1b[31m")
	code := operationalError(&stderr, err)
	want := "git-path-audit: source failed: line\\x0Aquote\\\"slash\\\\x1B and esc \\x1B[31m\n"
	if code != 2 || stderr.String() != want {
		t.Fatalf("operational error -> code=%d stderr=%q, want %q", code, stderr.String(), want)
	}
	if strings.Count(stderr.String(), "\n") != 1 || strings.ContainsAny(stderr.String(), "\x1b\r\t") {
		t.Fatalf("operational error forged terminal output: %q", stderr.String())
	}
}

func TestOperationalErrorSafelyPresentsBoundedContextDiagnostic(t *testing.T) {
	const capturedDiagnosticBytes = 8192
	hostileUnit := []byte{'\x1b', '\n', '\r', '\t', 0xff}
	rawDiagnostic := bytes.Repeat(hostileUnit, capturedDiagnosticBytes/len(hostileUnit)+1)
	rawDiagnostic = rawDiagnostic[:capturedDiagnosticBytes]
	err := fmt.Errorf("git ls-files failed: %s [truncated]: %w", rawDiagnostic, context.DeadlineExceeded)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("context cause lost before presentation: %T: %q", err, err)
	}

	var stderr bytes.Buffer
	code := operationalError(&stderr, err)
	got := stderr.Bytes()
	if code != 2 {
		t.Fatalf("operational error exit = %d, want 2", code)
	}
	if len(got) == 0 || got[len(got)-1] != '\n' || bytes.Count(got, []byte{'\n'}) != 1 {
		t.Fatalf("operational error is not exactly one physical line: %q", got)
	}
	for _, unsafe := range []byte{'\x1b', '\r', '\t', 0xff} {
		if bytes.Contains(got, []byte{unsafe}) {
			t.Fatalf("operational error contains raw hostile byte 0x%02X", unsafe)
		}
	}
	for _, escaped := range []string{`\x1B`, `\x0A`, `\x0D`, `\x09`, `\xFF`} {
		if !bytes.Contains(got, []byte(escaped)) {
			t.Errorf("operational error omits safe escape %q", escaped)
		}
	}
	if bytes.Count(got, []byte("[truncated]")) != 1 ||
		!bytes.Contains(got, []byte(context.DeadlineExceeded.Error())) {
		t.Fatalf("operational error lost truncation or context detail: %q", got)
	}
	if max := 4*capturedDiagnosticBytes + 256; len(got) > max {
		t.Fatalf("operational error grew beyond presentation bound: %d > %d", len(got), max)
	}
}

func TestStdin0ExitPolicyAndFormats(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	code, stdout, stderr := run([]string{"--stdin0"}, []byte("safe/path\x00"))
	if code != 0 || !strings.Contains(stdout, "Scanned 1 unique path") || strings.Contains(stdout, "\x1b") || stderr != "" {
		t.Fatalf("clean -> %d %q %q", code, stdout, stderr)
	}
	warning := []byte("docs/한글.md\x00")
	if code, _, _ := run([]string{"--stdin0"}, warning); code != 0 {
		t.Fatalf("warning exit = %d", code)
	}
	if code, _, _ := run([]string{"--stdin0", "--strict"}, warning); code != 1 {
		t.Fatalf("strict warning exit = %d", code)
	}
	errorInput := []byte("Foo\x00foo\x00")
	code, stdout, stderr = run([]string{"--stdin0", "--format=json", "--no-color"}, errorInput)
	if code != 1 || stderr != "" || !json.Valid([]byte(stdout)) || strings.Contains(stdout, "\x1b") {
		t.Fatalf("JSON error -> %d valid=%v stderr=%q", code, json.Valid([]byte(stdout)), stderr)
	}
	code, stdout, stderr = run([]string{"scan", "--stdin0", "--format", "sarif"}, errorInput)
	if code != 1 || stderr != "" || !json.Valid([]byte(stdout)) || !strings.Contains(stdout, `"version": "2.1.0"`) {
		t.Fatalf("SARIF error -> %d %q %q", code, stdout, stderr)
	}
}

func TestFindingExitSeverityContract(t *testing.T) {
	cases := []struct {
		name        string
		findings    []audit.Finding
		wantDefault int
		wantStrict  int
	}{
		{name: "none", wantDefault: 0, wantStrict: 0},
		{name: "note-only", findings: []audit.Finding{{Severity: audit.Note}}, wantDefault: 0, wantStrict: 0},
		{name: "warning-only", findings: []audit.Finding{{Severity: audit.Warning}}, wantDefault: 0, wantStrict: 1},
		{name: "error-present", findings: []audit.Finding{{Severity: audit.Error}}, wantDefault: 1, wantStrict: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := audit.Report{Findings: tc.findings}
			if got := findingExit(result, false); got != tc.wantDefault {
				t.Errorf("default exit = %d, want %d", got, tc.wantDefault)
			}
			if got := findingExit(result, true); got != tc.wantStrict {
				t.Errorf("strict exit = %d, want %d", got, tc.wantStrict)
			}
		})
	}
}

func TestGitBackedModesAndFlagsAfterRepository(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	git(t, repo, "config", "user.name", "test")
	git(t, repo, "config", "user.email", "test@example.invalid")
	if err := os.WriteFile(filepath.Join(repo, "safe.txt"), []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "safe.txt")
	git(t, repo, "commit", "-q", "-m", "initial")
	for _, args := range [][]string{
		{repo, "--format=json"}, {"scan", repo, "--staged"}, {"--tree=HEAD", repo},
	} {
		code, stdout, stderr := run(args, nil)
		if code != 0 || stdout == "" || stderr != "" {
			t.Errorf("%v -> %d %q %q", args, code, stdout, stderr)
		}
	}
}

func TestGitBackedReportsAreRepositoryWideFromSubdirectory(t *testing.T) {
	repo, nested := repositoryWideScopeFixture(t)

	modes := []struct {
		name string
		args []string
	}{
		{name: "index"},
		{name: "staged", args: []string{"--staged"}},
		{name: "tree", args: []string{"--tree=HEAD"}},
	}
	formats := []string{"json", "sarif"}

	for _, mode := range modes {
		for _, format := range formats {
			t.Run(mode.name+"_"+format, func(t *testing.T) {
				rootArgs := append([]string{repo}, mode.args...)
				rootArgs = append(rootArgs, "--format="+format, "--no-color")
				nestedArgs := append([]string{nested}, mode.args...)
				nestedArgs = append(nestedArgs, "--format="+format, "--no-color")

				rootCode, rootStdout, rootStderr := run(rootArgs, nil)
				nestedCode, nestedStdout, nestedStderr := run(nestedArgs, nil)
				for repository, result := range map[string]struct {
					code   int
					stdout string
					stderr string
				}{
					"root":   {rootCode, rootStdout, rootStderr},
					"nested": {nestedCode, nestedStdout, nestedStderr},
				} {
					if result.code != 1 {
						t.Errorf("%s invocation exit = %d, want 1; stdout=%q stderr=%q", repository, result.code, result.stdout, result.stderr)
					}
					if result.stderr != "" {
						t.Errorf("%s invocation stderr = %q, want empty", repository, result.stderr)
					}
					if !json.Valid([]byte(result.stdout)) {
						t.Errorf("%s invocation emitted invalid %s: %q", repository, format, result.stdout)
					}
					if !strings.Contains(result.stdout, "GPA103") {
						t.Errorf("%s invocation omits GPA103: %q", repository, result.stdout)
					}
				}
				if nestedStdout != rootStdout {
					t.Errorf("nested report differs from repository-root report\nroot:   %q\nnested: %q", rootStdout, nestedStdout)
				}
			})
		}
	}
}

func TestSourceAndOutputFailuresExitTwo(t *testing.T) {
	code, stdout, stderr := run([]string{"/definitely/missing/repository"}, nil)
	if code != 2 || stdout != "" || stderr == "" {
		t.Fatalf("source failure -> %d %q %q", code, stdout, stderr)
	}
	hostileRepository := filepath.Join(t.TempDir(), "missing\nquote\"literal\\x1B")
	code, stdout, stderr = run([]string{hostileRepository}, nil)
	if code != 2 || stdout != "" || strings.Count(stderr, "\n") != 1 ||
		!strings.Contains(stderr, `missing\x0Aquote\"literal\\x1B`) ||
		strings.ContainsAny(stderr, "\x1b\r\t") {
		t.Fatalf("hostile source failure -> %d %q %q", code, stdout, stderr)
	}
	var stderrBuffer bytes.Buffer
	code = Run([]string{"--stdin0"}, bytes.NewReader(nil), failingWriter{}, &stderrBuffer)
	if code != 2 || !strings.Contains(stderrBuffer.String(), "write report") {
		t.Fatalf("writer failure -> %d %q", code, stderrBuffer.String())
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func repositoryWideScopeFixture(t *testing.T) (string, string) {
	t.Helper()
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	git(t, repo, "config", "user.name", "test")
	git(t, repo, "config", "user.email", "test@example.invalid")
	nested := filepath.Join(repo, "nested")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}

	original := hashObject(t, repo, []byte("original\n"))
	safe := hashObject(t, repo, []byte("safe\n"))
	git(t, repo, "update-index", "--add", "--cacheinfo", "100644", original, "RootCase.txt")
	git(t, repo, "update-index", "--add", "--cacheinfo", "100644", original, "rootcase.txt")
	git(t, repo, "update-index", "--add", "--cacheinfo", "100644", safe, "nested/safe.txt")
	git(t, repo, "commit", "-q", "-m", "initial")

	changedUpper := hashObject(t, repo, []byte("changed upper\n"))
	changedLower := hashObject(t, repo, []byte("changed lower\n"))
	git(t, repo, "update-index", "--cacheinfo", "100644", changedUpper, "RootCase.txt")
	git(t, repo, "update-index", "--cacheinfo", "100644", changedLower, "rootcase.txt")
	git(t, repo, "config", "diff.relative", "true")
	return repo, nested
}

func hashObject(t *testing.T, repo string, content []byte) string {
	t.Helper()
	cmd := exec.Command("git", "-C", repo, "hash-object", "-w", "--stdin")
	cmd.Stdin = bytes.NewReader(content)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git hash-object: %v: %s", err, output)
	}
	return strings.TrimSpace(string(output))
}

func git(t *testing.T, repo string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
}
