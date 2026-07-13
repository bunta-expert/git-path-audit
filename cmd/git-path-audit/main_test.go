package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSubprocessExitCodesAndGitDiscovery(t *testing.T) {
	directory := t.TempDir()
	name := "git-path-audit"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(directory, name)
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, output)
	}

	command := exec.Command(binary, "version")
	if output, err := command.CombinedOutput(); err != nil || string(output) != "0.0.1\n" {
		t.Fatalf("version: %v: %q", err, output)
	}

	command = exec.Command(binary, "--stdin0")
	command.Stdin = bytes.NewReader([]byte{'x', 0xff, 0})
	if output, err := command.CombinedOutput(); exitCode(err) != 1 || !strings.Contains(string(output), "GPA001") {
		t.Fatalf("finding exit: code=%d output=%q", exitCode(err), output)
	}

	command = exec.Command(binary, "--stdin0", ".")
	if output, err := command.CombinedOutput(); exitCode(err) != 2 || !strings.Contains(string(output), "does not accept") {
		t.Fatalf("usage exit: code=%d output=%q", exitCode(err), output)
	}

	command = exec.Command("git", "path-audit", "version")
	command.Env = append(os.Environ(), "PATH="+directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	if output, err := command.CombinedOutput(); err != nil || string(output) != "0.0.1\n" {
		t.Fatalf("git discovery: %v: %q", err, output)
	}

	command = exec.Command("git", "path-audit", "scan", "--stdin0")
	command.Env = append(os.Environ(), "PATH="+directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	command.Stdin = bytes.NewReader([]byte("safe/path\x00"))
	if output, err := command.CombinedOutput(); err != nil || !strings.Contains(string(output), "Scanned 1 unique path(s)") {
		t.Fatalf("git scan discovery: %v: %q", err, output)
	}

	emptyPath := t.TempDir()
	command = exec.Command(binary, "scan", ".")
	command.Env = environmentWithPath(os.Environ(), emptyPath)
	output, err := command.CombinedOutput()
	if exitCode(err) != 2 || !strings.Contains(string(output), "git ls-files failed without diagnostic output") || strings.Count(string(output), "\n") != 1 {
		t.Fatalf("missing Git: code=%d output=%q", exitCode(err), output)
	}

	command = exec.Command(binary, "scan", "--stdin0")
	command.Env = environmentWithPath(os.Environ(), emptyPath)
	command.Stdin = bytes.NewReader([]byte("safe/path\x00"))
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil || !strings.Contains(stdout.String(), "Scanned 1 unique path(s)") || stderr.Len() != 0 {
		t.Fatalf("stdin0 without Git: %v stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
}

func TestRepositoryWideIndexScopeFromNestedDirectoryViaCLIAndGitSubcommand(t *testing.T) {
	directory := t.TempDir()
	name := "git-path-audit"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(directory, name)
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, output)
	}

	repository := t.TempDir()
	git(t, repository, "init", "-q", "-b", "main")
	nested := filepath.Join(repository, "nested")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	blob := gitWithInput(t, repository, []byte("fixture\n"), "hash-object", "-w", "--stdin")
	for _, path := range []string{"RootCase.txt", "rootcase.txt", "nested/safe.txt"} {
		git(t, repository, "update-index", "--add", "--cacheinfo", "100644", blob, path)
	}

	path := directory + string(os.PathListSeparator) + os.Getenv("PATH")
	cases := []struct {
		name        string
		directory   string
		executable  string
		args        []string
		environment []string
	}{
		{
			name:       "direct-root",
			directory:  repository,
			executable: binary,
			args:       []string{"scan", "--format=json"},
		},
		{
			name:       "direct-nested",
			directory:  nested,
			executable: binary,
			args:       []string{"scan", "--format=json"},
		},
		{
			name:        "git-subcommand-nested",
			directory:   nested,
			executable:  "git",
			args:        []string{"path-audit", "scan", "--format=json"},
			environment: environmentWithPath(os.Environ(), path),
		},
	}

	outputs := make(map[string][]byte, len(cases))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			command := exec.Command(tc.executable, tc.args...)
			command.Dir = tc.directory
			command.Env = tc.environment
			var stdout, stderr bytes.Buffer
			command.Stdout = &stdout
			command.Stderr = &stderr
			err := command.Run()
			outputs[tc.name] = append([]byte(nil), stdout.Bytes()...)

			if code := exitCode(err); code != 1 {
				t.Errorf("exit code = %d, want 1; stdout=%q stderr=%q", code, stdout.Bytes(), stderr.Bytes())
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.Bytes())
			}
			var report struct {
				Source struct {
					Kind string `json:"kind"`
				} `json:"source"`
				Summary struct {
					PathsScanned int `json:"paths_scanned"`
				} `json:"summary"`
				Findings []struct {
					RuleID string `json:"rule_id"`
				} `json:"findings"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatalf("invalid JSON: %v: %q", err, stdout.Bytes())
			}
			if report.Source.Kind != "index" {
				t.Errorf("source kind = %q, want index", report.Source.Kind)
			}
			if report.Summary.PathsScanned != 3 {
				t.Errorf("paths scanned = %d, want 3", report.Summary.PathsScanned)
			}
			foundGPA103 := false
			for _, finding := range report.Findings {
				if finding.RuleID == "GPA103" {
					foundGPA103 = true
					break
				}
			}
			if !foundGPA103 {
				t.Errorf("findings omit GPA103: %s", stdout.Bytes())
			}
		})
	}

	for _, name := range []string{"direct-nested", "git-subcommand-nested"} {
		if !bytes.Equal(outputs["direct-root"], outputs[name]) {
			t.Errorf("%s output differs from direct-root\ndirect-root: %s\n%s: %s", name, outputs["direct-root"], name, outputs[name])
		}
	}
}

func environmentWithPath(environment []string, path string) []string {
	result := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		name, _, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(name, "PATH") {
			continue
		}
		result = append(result, entry)
	}
	return append(result, "PATH="+path)
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if failure, ok := err.(*exec.ExitError); ok {
		return failure.ExitCode()
	}
	return -1
}

func git(t *testing.T, repo string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
}

func gitWithInput(t *testing.T, repo string, input []byte, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}
