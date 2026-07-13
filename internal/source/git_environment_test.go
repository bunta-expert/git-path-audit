package source

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type environmentRepositories struct {
	requested string
	hostile   string
}

type sourceExpectation struct {
	name   string
	source Source
	want   []string
}

type environmentEntry struct {
	name  string
	value string
}

func TestGitSourcesIgnoreInheritedGitDir(t *testing.T) {
	repositories := newEnvironmentRepositories(t)
	hostileGitDir := filepath.Join(repositories.hostile, ".git")

	for _, test := range normalSourceExpectations(repositories.requested) {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("GIT_DIR", hostileGitDir)
			paths, err := collect(t, test.source)
			assertEnvironmentEntry(t, environmentEntry{"GIT_DIR", hostileGitDir})
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, paths, test.want)
		})
	}
}

func TestGitSourcesIgnoreInheritedIndexFile(t *testing.T) {
	repositories := newEnvironmentRepositories(t)
	hostileIndex := filepath.Join(repositories.hostile, ".git", "index")

	for _, test := range normalSourceExpectations(repositories.requested) {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("GIT_INDEX_FILE", hostileIndex)
			paths, err := collect(t, test.source)
			assertEnvironmentEntry(t, environmentEntry{"GIT_INDEX_FILE", hostileIndex})
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, paths, test.want)
		})
	}
}

func TestGitSourcesIgnoreInheritedWorkTree(t *testing.T) {
	repositories := newEnvironmentRepositories(t)

	for _, test := range normalSourceExpectations(repositories.requested) {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("GIT_WORK_TREE", repositories.hostile)
			paths, err := collect(t, test.source)
			assertEnvironmentEntry(t, environmentEntry{"GIT_WORK_TREE", repositories.hostile})
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, paths, test.want)
		})
	}
}

func TestGitSourcesIgnoreInheritedDiscoveryEnvironmentFromSubdirectory(t *testing.T) {
	repository := newRepository(t)
	writeAndAdd(t, repository, "nested/only-a.txt", "A\n")
	commit(t, repository, "nested path")
	subdirectory := filepath.Join(repository, "nested")
	entries := []environmentEntry{
		{"GIT_CEILING_DIRECTORIES", repository},
		{"GIT_DISCOVERY_ACROSS_FILESYSTEM", "true"},
	}

	tests := []sourceExpectation{
		{"index", Index{Repository: subdirectory}, []string{"nested/only-a.txt"}},
		{"staged", Staged{Repository: subdirectory}, []string{}},
		{"tree", Tree{Repository: subdirectory, Revision: "HEAD"}, []string{"nested/only-a.txt"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setEnvironmentEntries(t, entries)
			paths, err := collect(t, test.source)
			assertEnvironmentEntries(t, entries)
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, paths, test.want)
		})
	}
}

func TestGitSourcesRemainCorrectInLinkedWorktree(t *testing.T) {
	primary := newRepository(t)
	writeAndAdd(t, primary, "tracked.txt", "tracked\n")
	writeAndAdd(t, primary, "nested/anchor.txt", "anchor\n")
	commit(t, primary, "initial")
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, primary, "worktree", "add", "-q", "-b", "linked-fixture", linked, "HEAD")
	writeAndAdd(t, linked, "linked-staged.txt", "staged\n")
	linkedNested := filepath.Join(linked, "nested")

	hostile := newEnvironmentRepositories(t).hostile
	entries := []environmentEntry{
		{"GIT_COMMON_DIR", filepath.Join(hostile, ".git")},
		{"GIT_INDEX_FILE", filepath.Join(hostile, ".git", "index")},
		{"GIT_WORK_TREE", hostile},
	}
	tests := []sourceExpectation{
		{"index", Index{Repository: linkedNested}, []string{"linked-staged.txt", "nested/anchor.txt", "tracked.txt"}},
		{"staged", Staged{Repository: linkedNested}, []string{"linked-staged.txt"}},
		{"tree", Tree{Repository: linkedNested, Revision: "HEAD"}, []string{"nested/anchor.txt", "tracked.txt"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setEnvironmentEntries(t, entries)
			paths, err := collect(t, test.source)
			assertEnvironmentEntries(t, entries)
			if err != nil {
				t.Fatal(err)
			}
			assertStrings(t, paths, test.want)
		})
	}
}

func TestTreeHonorsStandardReplacementDespiteInheritedControls(t *testing.T) {
	repositories := newEnvironmentRepositories(t)
	original := strings.TrimSpace(git(t, repositories.requested, "rev-parse", "HEAD"))
	git(t, repositories.requested, "fetch", "-q", "--no-tags", repositories.hostile, "HEAD:refs/fixture/replacement")
	replacement := strings.TrimSpace(git(t, repositories.requested, "rev-parse", "refs/fixture/replacement"))
	git(t, repositories.requested, "replace", original, replacement)

	entries := []environmentEntry{
		{"GIT_NO_REPLACE_OBJECTS", "1"},
		{"GIT_REPLACE_REF_BASE", "refs/hostile"},
		{"GIT_NAMESPACE", "hostile"},
	}
	setEnvironmentEntries(t, entries)
	paths, err := collect(t, Tree{Repository: repositories.requested, Revision: "HEAD"})
	assertEnvironmentEntries(t, entries)
	if err != nil {
		t.Fatal(err)
	}
	assertStrings(t, paths, []string{"Only-B.txt", "only-b.txt"})
}

func TestTreeRejectsRevisionAvailableOnlyThroughInheritedQuarantineObjects(t *testing.T) {
	repositories := newEnvironmentRepositories(t)
	hostileRevision := strings.TrimSpace(git(t, repositories.hostile, "rev-parse", "HEAD"))
	hostileTree := strings.TrimSpace(git(t, repositories.hostile, "rev-parse", "HEAD^{tree}"))
	entries := []environmentEntry{
		{"GIT_OBJECT_DIRECTORY", filepath.Join(repositories.hostile, ".git", "objects")},
		{"GIT_ALTERNATE_OBJECT_DIRECTORIES", filepath.Join(repositories.requested, ".git", "objects")},
		{"GIT_QUARANTINE_PATH", filepath.Join(repositories.hostile, ".git", "objects")},
	}
	setEnvironmentEntries(t, entries)
	if got := strings.TrimSpace(git(t, repositories.requested, "rev-parse", "--verify", "--end-of-options", hostileRevision+"^{tree}")); got != hostileTree {
		t.Fatalf("quarantine fixture resolved tree %q, want %q", got, hostileTree)
	}
	paths, err := collect(t, Tree{Repository: repositories.requested, Revision: hostileRevision})
	assertEnvironmentEntries(t, entries)
	if err == nil {
		t.Fatalf("quarantine-only revision unexpectedly produced paths %q", paths)
	}
	if !strings.Contains(err.Error(), "git rev-parse failed:") {
		t.Fatalf("quarantine-only revision returned an unstable error: %q", err)
	}
}

func TestGitEnvironmentIsolationDoesNotMutateParent(t *testing.T) {
	repositories := newEnvironmentRepositories(t)
	entries := []environmentEntry{
		{"GIT_DIR", filepath.Join(repositories.hostile, ".git")},
		{"GIT_WORK_TREE", repositories.hostile},
		{"GIT_INDEX_FILE", filepath.Join(repositories.hostile, ".git", "index")},
		{"GIT_CEILING_DIRECTORIES", repositories.requested},
		{"GIT_DISCOVERY_ACROSS_FILESYSTEM", "true"},
		{"GIT_NAMESPACE", "hostile"},
		{"GIT_NO_LAZY_FETCH", "0"},
		{"GIT_OPTIONAL_LOCKS", "1"},
	}
	setEnvironmentEntries(t, entries)
	paths, err := collect(t, Index{Repository: repositories.requested})
	assertEnvironmentEntries(t, entries)
	if err != nil {
		t.Fatal(err)
	}
	assertStrings(t, paths, []string{"only-a.txt"})
}

func newEnvironmentRepositories(t *testing.T) environmentRepositories {
	t.Helper()
	requested := newRepository(t)
	writeAndAdd(t, requested, "only-a.txt", "A\n")
	commit(t, requested, "requested repository")

	hostile := newRepository(t)
	git(t, hostile, "config", "core.ignorecase", "false")
	git(t, hostile, "config", "core.autocrlf", "true")
	oldBlob := hashFixtureBlob(t, hostile, "B old\n")
	git(t, hostile, "update-index", "--add", "--cacheinfo", "100644", oldBlob, "Only-B.txt")
	git(t, hostile, "update-index", "--add", "--cacheinfo", "100644", oldBlob, "only-b.txt")
	tree := strings.TrimSpace(git(t, hostile, "write-tree"))
	commitID := strings.TrimSpace(git(t, hostile, "commit-tree", tree, "-m", "hostile collision"))
	git(t, hostile, "update-ref", "HEAD", commitID)
	newBlob := hashFixtureBlob(t, hostile, "B new\n")
	git(t, hostile, "update-index", "--cacheinfo", "100644", newBlob, "Only-B.txt")
	git(t, hostile, "update-index", "--cacheinfo", "100644", newBlob, "only-b.txt")

	if got := hashFixtureBlob(t, requested, "B old\n"); got != oldBlob {
		t.Fatalf("copied old blob = %s, want %s", got, oldBlob)
	}
	if got := hashFixtureBlob(t, requested, "B new\n"); got != newBlob {
		t.Fatalf("copied new blob = %s, want %s", got, newBlob)
	}
	return environmentRepositories{requested: requested, hostile: hostile}
}

func hashFixtureBlob(t *testing.T, repository, content string) string {
	t.Helper()
	// Keep the object ID on stdout separate from line-ending warnings, and do
	// not depend on a worktree file surviving platform-specific conversion.
	cmd := exec.Command("git", "-C", repository, "hash-object", "-w", "--stdin")
	cmd.Stdin = strings.NewReader(content)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("git hash-object --stdin: %v: %s", err, stderr.String())
	}
	return strings.TrimSpace(string(output))
}

func normalSourceExpectations(repository string) []sourceExpectation {
	return []sourceExpectation{
		{"index", Index{Repository: repository}, []string{"only-a.txt"}},
		{"staged", Staged{Repository: repository}, []string{}},
		{"tree", Tree{Repository: repository, Revision: "HEAD"}, []string{"only-a.txt"}},
	}
}

func setEnvironmentEntries(t *testing.T, entries []environmentEntry) {
	t.Helper()
	for _, entry := range entries {
		t.Setenv(entry.name, entry.value)
	}
}

func assertEnvironmentEntries(t *testing.T, entries []environmentEntry) {
	t.Helper()
	for _, entry := range entries {
		assertEnvironmentEntry(t, entry)
	}
}

func assertEnvironmentEntry(t *testing.T, entry environmentEntry) {
	t.Helper()
	value, ok := os.LookupEnv(entry.name)
	if !ok || value != entry.value {
		t.Errorf("parent %s = %q, present=%t; want %q", entry.name, value, ok, entry.value)
	}
}
