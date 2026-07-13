package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

const (
	fakeGitModeEnvironment       = "GPA_TEST_FAKE_GIT"
	fakeGitLogEnvironment        = "GPA_TEST_FAKE_GIT_LOG"
	fakeGitBlockEnvironment      = "GPA_TEST_FAKE_GIT_BLOCK"
	fakeGitReadyEnvironment      = "GPA_TEST_FAKE_GIT_READY"
	fakeGitDiagnosticEnvironment = "GPA_TEST_FAKE_GIT_DIAGNOSTIC"
	fakeGitExitEnvironment       = "GPA_TEST_FAKE_GIT_EXIT"
	fakeTreeOID                  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

type fakeGitInvocation struct {
	Args          []string `json:"args"`
	Environment   []string `json:"environment"`
	NoLazyFetch   []string `json:"no_lazy_fetch"`
	OptionalLocks []string `json:"optional_locks"`
}

func TestMain(m *testing.M) {
	if os.Getenv(fakeGitModeEnvironment) == "1" {
		os.Exit(runFakeGit())
	}
	os.Exit(m.Run())
}

func runFakeGit() int {
	invocation := fakeGitInvocation{
		Args:          append([]string(nil), os.Args[1:]...),
		Environment:   append([]string(nil), os.Environ()...),
		NoLazyFetch:   environmentValues("GIT_NO_LAZY_FETCH"),
		OptionalLocks: environmentValues("GIT_OPTIONAL_LOCKS"),
	}
	logFile, err := os.OpenFile(os.Getenv(fakeGitLogEnvironment), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 125
	}
	if err := json.NewEncoder(logFile).Encode(invocation); err != nil {
		_ = logFile.Close()
		fmt.Fprintln(os.Stderr, err)
		return 125
	}
	if err := logFile.Close(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 125
	}
	if len(invocation.Args) < 7 {
		fmt.Fprintln(os.Stderr, "fake Git received an incomplete safety prefix")
		return 125
	}
	if diagnostic := fakeGitDiagnostic(os.Getenv(fakeGitDiagnosticEnvironment)); len(diagnostic) > 0 {
		if _, err := os.Stderr.Write(diagnostic); err != nil {
			return 125
		}
	}
	if ready := os.Getenv(fakeGitReadyEnvironment); ready != "" {
		if err := os.WriteFile(ready, []byte("ready"), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 125
		}
	}
	if os.Getenv(fakeGitBlockEnvironment) == "1" {
		for {
			time.Sleep(time.Hour)
		}
	}
	if os.Getenv(fakeGitExitEnvironment) == "1" {
		return 1
	}
	switch invocation.Args[6] {
	case "rev-parse":
		_, err = io.WriteString(os.Stdout, fakeTreeOID+"\n")
	case "ls-files", "diff", "ls-tree":
		_, err = io.WriteString(os.Stdout, "safe/path\x00")
	default:
		fmt.Fprintf(os.Stderr, "fake Git received unknown subcommand %q\n", invocation.Args[6])
		return 125
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 125
	}
	return 0
}

func fakeGitDiagnostic(mode string) []byte {
	switch mode {
	case "hostile":
		return []byte{'f', 'a', 't', 'a', 'l', ':', ' ', 0x1b, '[', '3', '1', 'm', '\n', 's', 'e', 'c', 'o', 'n', 'd', '\r', 'l', 'i', 'n', 'e', '\t', 0xff}
	case "hostile-long":
		prefix := []byte{'f', 'a', 't', 'a', 'l', ':', ' ', 0x1b, '[', '3', '1', 'm', '\n', 's', 'e', 'c', 'o', 'n', 'd', '\r', 'l', 'i', 'n', 'e', '\t', 0xff}
		return append(prefix, bytes.Repeat([]byte{'x'}, maxGitStderr+1024)...)
	case "plain":
		return []byte("fatal: fake Git failure\n")
	default:
		return nil
	}
}

func environmentValues(wantName string) []string {
	return environmentValuesFrom(os.Environ(), wantName)
}

func environmentValuesFrom(environment []string, wantName string) []string {
	var values []string
	for _, entry := range environment {
		name, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(name, wantName) {
			values = append(values, value)
		}
	}
	return values
}

var strippedGitEnvironmentNamesForTest = []string{
	"GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_CONFIG",
	"GIT_CONFIG_PARAMETERS",
	"GIT_CONFIG_COUNT",
	"GIT_OBJECT_DIRECTORY",
	"GIT_DIR",
	"GIT_WORK_TREE",
	"GIT_IMPLICIT_WORK_TREE",
	"GIT_GRAFT_FILE",
	"GIT_INDEX_FILE",
	"GIT_NO_REPLACE_OBJECTS",
	"GIT_REPLACE_REF_BASE",
	"GIT_PREFIX",
	"GIT_SHALLOW_FILE",
	"GIT_COMMON_DIR",
	"GIT_NAMESPACE",
	"GIT_CEILING_DIRECTORIES",
	"GIT_DISCOVERY_ACROSS_FILESYSTEM",
	"GIT_QUARANTINE_PATH",
	"GIT_LITERAL_PATHSPECS",
	"GIT_GLOB_PATHSPECS",
	"GIT_NOGLOB_PATHSPECS",
	"GIT_ICASE_PATHSPECS",
}

func hasCaseInsensitivePrefix(value, prefix string) bool {
	return len(value) >= len(prefix) && strings.EqualFold(value[:len(prefix)], prefix)
}

func collect(t *testing.T, source Source) ([][]byte, error) {
	t.Helper()
	var got [][]byte
	err := source.Read(context.Background(), func(raw []byte) error {
		got = append(got, append([]byte(nil), raw...))
		return nil
	})
	return got, err
}

func TestStdin0Records(t *testing.T) {
	long := bytes.Repeat([]byte{'x'}, 128*1024)
	cases := []struct {
		name  string
		input []byte
		want  [][]byte
	}{
		{"empty", nil, nil},
		{"terminated", []byte("a\x00b\x00"), [][]byte{[]byte("a"), []byte("b")}},
		{"unterminated", []byte("a\x00b"), [][]byte{[]byte("a"), []byte("b")}},
		{"empty-record", []byte("\x00"), [][]byte{nil}},
		{"invalid-utf8", []byte{'a', 0xff, 0}, [][]byte{{'a', 0xff}}},
		{"long", append(long, 0), [][]byte{long}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := collect(t, Stdin0{Reader: bytes.NewReader(tc.input)})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

type brokenReader struct{ done bool }

func (r *brokenReader) Read(p []byte) (int, error) {
	if !r.done {
		r.done = true
		copy(p, "partial")
		return len("partial"), errors.New("broken")
	}
	return 0, io.EOF
}

func TestStdin0ReadAndEmitErrors(t *testing.T) {
	_, err := collect(t, Stdin0{Reader: &brokenReader{}})
	if err == nil || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("expected reader error, got %v", err)
	}
	want := errors.New("emit")
	err = (Stdin0{Reader: strings.NewReader("a\x00")}).Read(context.Background(), func([]byte) error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("expected emit error, got %v", err)
	}
}

func TestHardenedGitEnvironmentStripsRepositoryRoutingAndReplacesControls(t *testing.T) {
	input := []string{
		"PATH=/bin",
		"KEEP=first",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=/hostile/alternates",
		"GIT_CONFIG=/hostile/config",
		"GIT_CONFIG_PARAMETERS='core.bare'='true'",
		"GIT_CONFIG_COUNT=bogus",
		"GIT_OBJECT_DIRECTORY=/hostile/objects",
		"GIT_DIR=/hostile/gitdir",
		"GIT_WORK_TREE=/hostile/worktree",
		"GIT_IMPLICIT_WORK_TREE=0",
		"GIT_GRAFT_FILE=/hostile/grafts",
		"GIT_INDEX_FILE=/hostile/index",
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_REPLACE_REF_BASE=refs/hostile/",
		"GIT_PREFIX=hostile/",
		"GIT_SHALLOW_FILE=/hostile/shallow",
		"GIT_COMMON_DIR=/hostile/common",
		"GIT_NAMESPACE=hostile",
		"GIT_CEILING_DIRECTORIES=/hostile/ceiling",
		"GIT_DISCOVERY_ACROSS_FILESYSTEM=1",
		"GIT_QUARANTINE_PATH=/hostile/quarantine",
		"GIT_LITERAL_PATHSPECS=1",
		"GIT_GLOB_PATHSPECS=1",
		"GIT_NOGLOB_PATHSPECS=1",
		"GIT_ICASE_PATHSPECS=1",
		"git_literal_pathspecs=lowercase-duplicate",
		"GIT_CONFIG_KEY_0=core.worktree",
		"GIT_CONFIG_VALUE_0=/hostile/worktree",
		"git_config_key_not-a-number=core.bare",
		"git_config_value_not-a-number=true",
		"git_dir=hostile-duplicate",
		"GIT_NO_LAZY_FETCH=0",
		"GIT_OPTIONAL_LOCKS=1",
		"GIT_NO_LAZY_FETCH=unexpected-duplicate",
		"git_no_lazy_fetch=lowercase-duplicate",
		"git_optional_locks=lowercase-duplicate",
		"GIT_OPTIONAL_LOCKS_EXTRA=preserved",
		"GIT_CONFIG_GLOBAL=/trusted/global-config",
		"GIT_TRACE=1",
		"GIT_CONFIG_KEY=preserved-no-companion-suffix",
		"MALFORMED",
		"=C:=C:\\safe",
		"KEEP=last",
	}
	want := []string{
		"PATH=/bin",
		"KEEP=first",
		"GIT_OPTIONAL_LOCKS_EXTRA=preserved",
		"GIT_CONFIG_GLOBAL=/trusted/global-config",
		"GIT_TRACE=1",
		"GIT_CONFIG_KEY=preserved-no-companion-suffix",
		"MALFORMED",
		"=C:=C:\\safe",
		"KEEP=last",
		"GIT_NO_LAZY_FETCH=1",
		"GIT_OPTIONAL_LOCKS=0",
	}
	before := append([]string(nil), input...)
	got := hardenedGitEnvironment(input)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environment = %q, want %q", got, want)
	}
	if !reflect.DeepEqual(input, before) {
		t.Fatalf("input environment was mutated: %q", input)
	}
}

func TestGitBackedSourcesUseExactHardenedRunner(t *testing.T) {
	fakeDirectory := installFakeGit(t)
	logPath := filepath.Join(t.TempDir(), "invocations.jsonl")
	t.Setenv("PATH", fakeDirectory)
	t.Setenv(fakeGitModeEnvironment, "1")
	t.Setenv(fakeGitLogEnvironment, logPath)
	for _, name := range strippedGitEnvironmentNamesForTest {
		t.Setenv(name, "hostile-"+name)
	}
	t.Setenv("GIT_CONFIG_KEY_0", "core.worktree")
	t.Setenv("GIT_CONFIG_VALUE_0", "/hostile/worktree")
	t.Setenv("git_config_key_not-a-number", "core.bare")
	t.Setenv("git_config_value_not-a-number", "true")
	t.Setenv("GIT_NO_LAZY_FETCH", "0")
	t.Setenv("GIT_OPTIONAL_LOCKS", "1")
	t.Setenv("GPA_TEST_UNRELATED", "preserved")

	repository := filepath.Join(t.TempDir(), "repository with spaces")
	for _, input := range []Source{
		Index{Repository: repository},
		Staged{Repository: repository},
		Tree{Repository: repository, Revision: "HEAD"},
	} {
		paths, err := collect(t, input)
		if err != nil {
			t.Fatalf("%s source: %v", input.Kind(), err)
		}
		assertStrings(t, paths, []string{"safe/path"})
	}

	prefix := []string{
		"--no-lazy-fetch",
		"--no-optional-locks",
		"-C", repository,
		"-c", "core.fsmonitor=false",
	}
	expected := [][]string{
		append(append([]string(nil), prefix...), "ls-files", "-z", "--cached", "--full-name", "--", ":(top)"),
		append(append([]string(nil), prefix...), "diff", "--cached", "--name-only", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--diff-filter=AM", "--ignore-submodules=none", "--no-relative", "--", ":(top)"),
		append(append([]string(nil), prefix...), "rev-parse", "--verify", "--end-of-options", "HEAD^{tree}"),
		append(append([]string(nil), prefix...), "ls-tree", "-r", "-z", "--full-tree", "--name-only", fakeTreeOID),
	}
	invocations := readFakeGitInvocations(t, logPath)
	if len(invocations) != len(expected) {
		t.Fatalf("recorded %d Git invocation(s), want %d: %#v", len(invocations), len(expected), invocations)
	}
	for i, invocation := range invocations {
		if !reflect.DeepEqual(invocation.Args, expected[i]) {
			t.Errorf("invocation %d args = %q, want %q", i, invocation.Args, expected[i])
		}
		if !reflect.DeepEqual(invocation.NoLazyFetch, []string{"1"}) {
			t.Errorf("invocation %d GIT_NO_LAZY_FETCH values = %q, want [1]", i, invocation.NoLazyFetch)
		}
		if !reflect.DeepEqual(invocation.OptionalLocks, []string{"0"}) {
			t.Errorf("invocation %d GIT_OPTIONAL_LOCKS values = %q, want [0]", i, invocation.OptionalLocks)
		}
		for _, name := range strippedGitEnvironmentNamesForTest {
			if values := environmentValuesFrom(invocation.Environment, name); len(values) != 0 {
				t.Errorf("invocation %d retained %s=%q", i, name, values)
			}
		}
		for _, entry := range invocation.Environment {
			name, _, ok := strings.Cut(entry, "=")
			if ok && (hasCaseInsensitivePrefix(name, "GIT_CONFIG_KEY_") || hasCaseInsensitivePrefix(name, "GIT_CONFIG_VALUE_")) {
				t.Errorf("invocation %d retained config companion %q", i, entry)
			}
		}
		if values := environmentValuesFrom(invocation.Environment, "PATH"); !reflect.DeepEqual(values, []string{fakeDirectory}) {
			t.Errorf("invocation %d PATH values = %q, want [%q]", i, values, fakeDirectory)
		}
		if values := environmentValuesFrom(invocation.Environment, "GPA_TEST_UNRELATED"); !reflect.DeepEqual(values, []string{"preserved"}) {
			t.Errorf("invocation %d unrelated values = %q, want [preserved]", i, values)
		}
	}
	if got := os.Getenv("GIT_DIR"); got != "hostile-GIT_DIR" {
		t.Fatalf("parent GIT_DIR was mutated: %q", got)
	}
	if got := os.Getenv("GIT_NO_LAZY_FETCH"); got != "0" {
		t.Fatalf("parent GIT_NO_LAZY_FETCH was mutated: %q", got)
	}
}

func TestGitRunnerPreservesMissingExecutableError(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := collect(t, Index{Repository: "."})
	if err == nil {
		t.Fatal("missing Git unexpectedly succeeded")
	}
	var executableError *exec.Error
	if !errors.As(err, &executableError) {
		t.Fatalf("error does not preserve *exec.Error: %T: %v", err, err)
	}
	if !strings.Contains(err.Error(), "git ls-files failed without diagnostic output") {
		t.Fatalf("error omits stable Git context: %v", err)
	}
}

func TestGitRunnerPreservesOrdinaryExitDiagnostic(t *testing.T) {
	configureFakeGit(t)
	t.Setenv(fakeGitDiagnosticEnvironment, "plain")
	t.Setenv(fakeGitExitEnvironment, "1")
	_, err := (gitRunner{repository: "."}).output(context.Background(), "ls-files", "-z", "--cached", "--")
	if err == nil || !strings.Contains(err.Error(), "git ls-files failed: fatal: fake Git failure") {
		t.Fatalf("ordinary Git failure lost its diagnostic: %q", err)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ordinary Git failure acquired a context cause: %q", err)
	}
}

func TestGitRunnerPreservesContextCancellation(t *testing.T) {
	t.Run("before launch", func(t *testing.T) {
		configureFakeGit(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := (gitRunner{repository: "."}).output(ctx, "ls-files", "-z", "--cached", "--")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("pre-launch cancellation cause lost: %T: %q", err, err)
		}
	})

	for _, tc := range []struct {
		name       string
		diagnostic string
	}{
		{name: "while running without stderr"},
		{name: "while running with stderr", diagnostic: "plain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			result := startBlockingFakeGit(t, ctx, tc.diagnostic)
			cancel()
			err := awaitFakeGitError(t, result)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("running cancellation cause lost: %T: %q", err, err)
			}
			if tc.diagnostic == "" {
				if !strings.Contains(err.Error(), "without diagnostic output") {
					t.Fatalf("running cancellation lacks stable context: %q", err)
				}
				return
			}
			if !strings.Contains(err.Error(), "fatal: fake Git failure") {
				t.Fatalf("running cancellation lost Git diagnostic: %q", err)
			}
		})
	}
}

func TestGitRunnerPreservesDeadlineWithAndWithoutDiagnostic(t *testing.T) {
	for _, tc := range []struct {
		name       string
		diagnostic string
	}{
		{name: "without stderr"},
		{name: "with bounded hostile stderr", diagnostic: "hostile-long"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			result := startBlockingFakeGit(t, ctx, tc.diagnostic)
			err := awaitFakeGitError(t, result)
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("deadline cause lost: %T: %q", err, err)
			}
			if !strings.Contains(err.Error(), context.DeadlineExceeded.Error()) {
				t.Fatalf("deadline is not actionable: %q", err)
			}
			if tc.diagnostic == "" {
				if !strings.Contains(err.Error(), "without diagnostic output") {
					t.Fatalf("empty diagnostic context lost: %q", err)
				}
				return
			}
			if !strings.Contains(err.Error(), "fatal:") || !strings.Contains(err.Error(), "[truncated]") {
				t.Fatalf("bounded Git diagnostic lost: %q", err.Error())
			}
			if len(err.Error()) > maxGitStderr+256 {
				t.Fatalf("context error is not bounded: %d bytes", len(err.Error()))
			}
		})
	}
}

func configureFakeGit(t *testing.T) string {
	t.Helper()
	directory := installFakeGit(t)
	t.Setenv("PATH", directory)
	t.Setenv(fakeGitModeEnvironment, "1")
	t.Setenv(fakeGitLogEnvironment, filepath.Join(t.TempDir(), "invocations.jsonl"))
	return directory
}

func startBlockingFakeGit(t *testing.T, ctx context.Context, diagnostic string) <-chan error {
	t.Helper()
	configureFakeGit(t)
	ready := filepath.Join(t.TempDir(), "ready")
	t.Setenv(fakeGitReadyEnvironment, ready)
	t.Setenv(fakeGitBlockEnvironment, "1")
	t.Setenv(fakeGitDiagnosticEnvironment, diagnostic)
	result := make(chan error, 1)
	go func() {
		_, err := (gitRunner{repository: "."}).output(ctx, "ls-files", "-z", "--cached", "--")
		result <- err
	}()
	waitForFile(t, ready, 5*time.Second)
	return result
}

func awaitFakeGitError(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("fake Git unexpectedly succeeded")
		}
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for fake Git to stop")
		return nil
	}
}

func waitForFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func installFakeGit(t *testing.T) string {
	t.Helper()
	testExecutable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(testExecutable)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	name := "git"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(directory, name), contents, 0o700); err != nil {
		t.Fatal(err)
	}
	return directory
}

func readFakeGitInvocations(t *testing.T, path string) []fakeGitInvocation {
	t.Helper()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	var invocations []fakeGitInvocation
	for {
		var invocation fakeGitInvocation
		if err := decoder.Decode(&invocation); errors.Is(err, io.EOF) {
			return invocations
		} else if err != nil {
			t.Fatal(err)
		}
		invocations = append(invocations, invocation)
	}
}

func TestGitDiagnosticTrimsOneTerminalLineEndingAndPreservesRawBytes(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
		want string
	}{
		{name: "LF", raw: []byte("fatal: failed\n"), want: "fatal: failed"},
		{name: "CRLF", raw: []byte("fatal: failed\r\n"), want: "fatal: failed"},
		{name: "one ending only", raw: []byte("first\nsecond\n\n"), want: "first\nsecond\n"},
		{name: "bare CR preserved", raw: []byte("fatal\r"), want: "fatal\r"},
		{name: "unsafe byte", raw: []byte{'x', 0xff, '\n'}, want: string([]byte{'x', 0xff})},
		{name: "empty after ending", raw: []byte("\n"), want: "no diagnostic output"},
		{name: "empty", raw: nil, want: "no diagnostic output"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := gitDiagnostic(tc.raw); got != tc.want {
				t.Fatalf("gitDiagnostic(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestGitSources(t *testing.T) {
	repo := newRepository(t)
	writeAndAdd(t, repo, "tracked.txt", "one")
	writeAndAdd(t, repo, "nested/file.txt", "nested")
	writeAndAdd(t, repo, "-leading-dash.txt", "dash")
	writeAndAdd(t, repo, "deleted.txt", "delete")
	commit(t, repo, "initial")
	first := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD"))

	writeAndAdd(t, repo, "added file.txt", "added")
	writeAndAdd(t, repo, "tracked.txt", "two")
	writeAndAdd(t, repo, "untracked.txt", "not staged")
	git(t, repo, "reset", "--", "untracked.txt")
	git(t, repo, "mv", "nested/file.txt", "nested/current.txt")
	git(t, repo, "rm", "--", "deleted.txt")

	index, err := collect(t, Index{Repository: repo})
	if err != nil {
		t.Fatal(err)
	}
	assertStrings(t, index, []string{"-leading-dash.txt", "added file.txt", "nested/current.txt", "tracked.txt"})

	staged, err := collect(t, Staged{Repository: repo})
	if err != nil {
		t.Fatal(err)
	}
	assertStrings(t, staged, []string{"added file.txt", "nested/current.txt", "tracked.txt"})

	oldTree, err := collect(t, Tree{Repository: repo, Revision: first})
	if err != nil {
		t.Fatal(err)
	}
	assertStrings(t, oldTree, []string{"-leading-dash.txt", "deleted.txt", "nested/file.txt", "tracked.txt"})

	if _, err := collect(t, Tree{Repository: repo, Revision: "--definitely-invalid"}); err == nil {
		t.Fatal("invalid option-looking revision unexpectedly succeeded")
	}
}

func TestGitRunnerDisablesRepositoryFSMonitor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test fixture uses a POSIX fsmonitor hook")
	}
	repo := newRepository(t)
	writeAndAdd(t, repo, "tracked.txt", "one")
	commit(t, repo, "initial")
	writeAndAdd(t, repo, "tracked.txt", "two")

	marker := filepath.Join(t.TempDir(), "fsmonitor-invoked")
	hook := filepath.Join(t.TempDir(), "fsmonitor-hook")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\n: > \"$GPA_TEST_FSMONITOR_MARKER\"\nprintf 'token\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GPA_TEST_FSMONITOR_MARKER", marker)
	git(t, repo, "config", "core.fsmonitor", hook)

	git(t, repo, "ls-files", "-z", "--cached", "--")
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("fixture did not execute configured fsmonitor: %v", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}

	for _, item := range []Source{Index{Repository: repo}, Staged{Repository: repo}} {
		if _, err := collect(t, item); err != nil {
			t.Fatalf("%s source: %v", item.Kind(), err)
		}
		if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s source executed configured fsmonitor", item.Kind())
		}
	}
}

func TestStagedDisablesExternalDiffAndTextconv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test fixture uses a POSIX diff helper")
	}
	repo := newRepository(t)
	writeAndAdd(t, repo, ".gitattributes", "*.txt diff=hostile\n")
	writeAndAdd(t, repo, "tracked.txt", "one")
	commit(t, repo, "initial")
	writeAndAdd(t, repo, "tracked.txt", "two")

	marker := filepath.Join(t.TempDir(), "diff-helper-invoked")
	helper := filepath.Join(t.TempDir(), "diff-helper")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\n: > \"$GPA_TEST_DIFF_MARKER\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GPA_TEST_DIFF_MARKER", marker)
	git(t, repo, "config", "diff.external", helper)
	git(t, repo, "config", "diff.hostile.textconv", helper)

	git(t, repo, "diff", "--cached", "--ext-diff", "--")
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("fixture did not execute configured external diff: %v", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "config", "--unset", "diff.external")
	git(t, repo, "diff", "--cached", "--textconv", "--")
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("fixture did not execute configured textconv: %v", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "config", "diff.external", helper)

	paths, err := collect(t, Staged{Repository: repo})
	if err != nil {
		t.Fatal(err)
	}
	assertStrings(t, paths, []string{"tracked.txt"})
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("staged source executed a configured external diff or textconv")
	}
}

func TestStagedDoesNotReadBlobContents(t *testing.T) {
	repo := newRepository(t)
	original := strings.Repeat("unchanged content line\n", 512)
	writeAndAdd(t, repo, "old.txt", original)
	commit(t, repo, "initial")
	oldBlob := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD:old.txt"))

	git(t, repo, "mv", "old.txt", "new.txt")
	modified := "changed content line\n" + original[len("unchanged content line\n"):]
	if err := os.WriteFile(filepath.Join(repo, "new.txt"), []byte(modified), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "--", "new.txt")
	newBlob := strings.TrimSpace(git(t, repo, "rev-parse", ":new.txt"))
	status := git(t, repo, "diff", "--cached", "--name-status", "--find-renames=90%", "--")
	if !strings.HasPrefix(status, "R") {
		t.Fatalf("fixture did not produce a similarity rename: %q", status)
	}

	hideLooseObject(t, repo, oldBlob)
	hideLooseObject(t, repo, newBlob)
	paths, err := collect(t, Staged{Repository: repo})
	if err != nil {
		t.Fatalf("metadata-only staged source failed with unavailable blobs: %v", err)
	}
	assertStrings(t, paths, []string{"new.txt"})
}

func TestStagedOverridesGitlinkIgnoreConfiguration(t *testing.T) {
	for _, key := range []string{"diff.ignoreSubmodules", "submodule.sub.ignore"} {
		t.Run(key, func(t *testing.T) {
			repo := newRepositoryWithStagedGitlinkChange(t)
			git(t, repo, "config", key, "all")
			ignored := git(t, repo, "diff", "--cached", "--name-only", "-z", "--no-renames", "--diff-filter=AM", "--")
			if ignored != "" {
				t.Fatalf("fixture config did not suppress gitlink: %q", ignored)
			}

			paths, err := collect(t, Staged{Repository: repo})
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, paths, []string{"sub"})
		})
	}
}

func TestGitRunnerDisablesLazyFetchInPartialClone(t *testing.T) {
	remote := newRepository(t)
	writeAndAdd(t, remote, "tracked.txt", "content")
	commit(t, remote, "initial")
	git(t, remote, "config", "uploadpack.allowFilter", "true")

	partial := filepath.Join(t.TempDir(), "partial")
	clone := exec.Command("git", "clone", "-q", "--filter=tree:0", "--no-checkout", "--no-local", remote, partial)
	if output, err := clone.CombinedOutput(); err != nil {
		t.Fatalf("partial clone: %v: %s", err, output)
	}
	probe := exec.Command("git", "--no-lazy-fetch", "--no-optional-locks", "-C", partial, "cat-file", "-e", "HEAD^{tree}")
	probe.Env = hardenedGitEnvironment(os.Environ())
	if err := probe.Run(); err == nil {
		t.Skip("installed Git did not leave the tree object absent")
	}

	before := git(t, partial, "count-objects", "-v")
	t.Setenv("GIT_NO_LAZY_FETCH", "0")
	if _, err := collect(t, Tree{Repository: partial, Revision: "HEAD"}); err == nil {
		t.Fatal("tree source unexpectedly fetched a missing object")
	}
	after := git(t, partial, "count-objects", "-v")
	if after != before {
		t.Fatalf("object inventory changed during offline tree read\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func FuzzStdin0ParserDoesNotPanic(f *testing.F) {
	f.Add([]byte("a\x00b\x00"))
	f.Add([]byte("\x00\xff\x00unterminated"))
	f.Fuzz(func(t *testing.T, data []byte) {
		count := 0
		err := (Stdin0{Reader: bytes.NewReader(data)}).Read(context.Background(), func([]byte) error {
			count++
			return nil
		})
		if err != nil || count > len(data)+1 {
			t.Fatalf("count=%d err=%v", count, err)
		}
	})
}

func TestIndexExcludesUntrackedAndHandlesUnbornHead(t *testing.T) {
	repo := newRepository(t)
	writeAndAdd(t, repo, "staged.txt", "x")
	if err := os.WriteFile(filepath.Join(repo, "untracked.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	index, err := collect(t, Index{Repository: repo})
	if err != nil {
		t.Fatal(err)
	}
	assertStrings(t, index, []string{"staged.txt"})
	staged, err := collect(t, Staged{Repository: repo})
	if err != nil {
		t.Fatal(err)
	}
	assertStrings(t, staged, []string{"staged.txt"})
}

func TestEmptyRepositorySources(t *testing.T) {
	repo := newRepository(t)
	for _, item := range []Source{Index{Repository: repo}, Staged{Repository: repo}} {
		paths, err := collect(t, item)
		if err != nil || len(paths) != 0 {
			t.Fatalf("%s empty repository: paths=%q err=%v", item.Kind(), paths, err)
		}
	}
}

func TestTreeReadsBareRepository(t *testing.T) {
	repo := newRepository(t)
	writeAndAdd(t, repo, "bare-safe.txt", "content")
	commit(t, repo, "initial")
	bare := filepath.Join(t.TempDir(), "repository.git")
	command := exec.Command("git", "clone", "-q", "--bare", repo, bare)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("clone bare: %v: %s", err, output)
	}
	paths, err := collect(t, Tree{Repository: bare, Revision: "HEAD"})
	if err != nil {
		t.Fatal(err)
	}
	assertStrings(t, paths, []string{"bare-safe.txt"})
}

func newRepository(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	git(t, repo, "config", "user.name", "test")
	git(t, repo, "config", "user.email", "test@example.invalid")
	return repo
}

func writeAndAdd(t *testing.T, repo, name, content string) {
	t.Helper()
	path := filepath.Join(repo, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "--", name)
}

func commit(t *testing.T, repo, message string) {
	t.Helper()
	git(t, repo, "commit", "-q", "-m", message)
}

func hideLooseObject(t *testing.T, repo, objectID string) {
	t.Helper()
	if len(objectID) < 3 {
		t.Fatalf("invalid object ID %q", objectID)
	}
	path := filepath.Join(repo, ".git", "objects", objectID[:2], objectID[2:])
	if err := os.Rename(path, path+".hidden"); err != nil {
		t.Fatalf("hide loose object %s: %v", objectID, err)
	}
}

func newRepositoryWithStagedGitlinkChange(t *testing.T) string {
	t.Helper()
	repo := newRepository(t)
	writeAndAdd(t, repo, "tracked.txt", "one")
	writeAndAdd(t, repo, ".gitmodules", "[submodule \"sub\"]\n\tpath = sub\n\turl = ./unused\n")
	commit(t, repo, "first target")
	firstTarget := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD"))
	git(t, repo, "update-index", "--add", "--cacheinfo", "160000", firstTarget, "sub")
	commit(t, repo, "record gitlink")
	secondTarget := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD"))
	git(t, repo, "update-index", "--cacheinfo", "160000", secondTarget, "sub")
	return repo
}

func git(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

func assertStrings(t *testing.T, got [][]byte, want []string) {
	t.Helper()
	values := make([]string, len(got))
	for i := range got {
		values[i] = string(got[i])
	}
	sort.Strings(values)
	sort.Strings(want)
	if !reflect.DeepEqual(values, want) {
		t.Fatalf("got %q, want %q", values, want)
	}
}
