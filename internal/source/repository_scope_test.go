package source

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type repositoryScopeFixture struct {
	root   string
	nested string
}

func TestGitSourcesAreRepositoryWideFromSubdirectory(t *testing.T) {
	fixture := newRepositoryScopeFixture(t)
	tests := []struct {
		name   string
		root   Source
		nested Source
		want   []string
	}{
		{
			name:   "index",
			root:   Index{Repository: fixture.root},
			nested: Index{Repository: fixture.nested},
			want:   []string{"RootCase.txt", "nested/ok.txt", "rootcase.txt"},
		},
		{
			name:   "staged with repository diff.relative",
			root:   Staged{Repository: fixture.root},
			nested: Staged{Repository: fixture.nested},
			want:   []string{"RootCase.txt", "rootcase.txt"},
		},
		{
			name:   "tree",
			root:   Tree{Repository: fixture.root, Revision: "HEAD"},
			nested: Tree{Repository: fixture.nested, Revision: "HEAD"},
			want:   []string{"RootCase.txt", "nested/ok.txt", "rootcase.txt"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rootPaths, err := collect(t, test.root)
			if err != nil {
				t.Fatalf("root source: %v", err)
			}
			nestedPaths, err := collect(t, test.nested)
			if err != nil {
				t.Fatalf("nested source: %v", err)
			}
			if !reflect.DeepEqual(nestedPaths, rootPaths) {
				t.Fatalf("nested raw paths = %q, root raw paths = %q", nestedPaths, rootPaths)
			}
			assertStrings(t, nestedPaths, test.want)
			assertRepositoryRootRelative(t, nestedPaths)
		})
	}
}

func TestStagedFromSubdirectoryIgnoresGlobalDiffRelative(t *testing.T) {
	fixture := newRepositoryScopeFixture(t)
	git(t, fixture.root, "config", "--unset", "diff.relative")
	globalConfig := filepath.Join(t.TempDir(), "global.gitconfig")
	if err := os.WriteFile(globalConfig, []byte("[diff]\n\trelative = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	rootPaths, err := collect(t, Staged{Repository: fixture.root})
	if err != nil {
		t.Fatal(err)
	}
	nestedPaths, err := collect(t, Staged{Repository: fixture.nested})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(nestedPaths, rootPaths) {
		t.Fatalf("nested raw paths = %q, root raw paths = %q", nestedPaths, rootPaths)
	}
	assertStrings(t, nestedPaths, []string{"RootCase.txt", "rootcase.txt"})
	assertRepositoryRootRelative(t, nestedPaths)
}

func TestGitSourcesIgnoreInheritedPathspecEnvironment(t *testing.T) {
	fixture := newRepositoryScopeFixture(t)
	tests := []struct {
		name        string
		environment map[string]string
	}{
		{
			name:        "literal pathspecs",
			environment: map[string]string{"GIT_LITERAL_PATHSPECS": "1"},
		},
		{
			name: "conflicting glob controls",
			environment: map[string]string{
				"GIT_GLOB_PATHSPECS":   "1",
				"GIT_NOGLOB_PATHSPECS": "1",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for name, value := range test.environment {
				t.Setenv(name, value)
			}
			for _, source := range []Source{
				Index{Repository: fixture.nested},
				Staged{Repository: fixture.nested},
				Tree{Repository: fixture.nested, Revision: "HEAD"},
			} {
				paths, err := collect(t, source)
				if err != nil {
					t.Fatalf("%s source: %v", source.Kind(), err)
				}
				want := []string{"RootCase.txt", "rootcase.txt"}
				if source.Kind() != "staged" {
					want = []string{"RootCase.txt", "nested/ok.txt", "rootcase.txt"}
				}
				assertStrings(t, paths, want)
			}
		})
	}
}

func TestUnbornIndexAndStagedAreRepositoryWideFromSubdirectory(t *testing.T) {
	repository := newRepository(t)
	nested := filepath.Join(repository, "nested")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	git(t, repository, "config", "core.ignorecase", "false")
	git(t, repository, "config", "diff.relative", "true")
	blob := hashFixtureBlob(t, repository, "unborn\n")
	git(t, repository, "update-index", "--add", "--cacheinfo", "100644", blob, "RootCase.txt")
	git(t, repository, "update-index", "--add", "--cacheinfo", "100644", blob, "rootcase.txt")

	for _, test := range []struct {
		name   string
		root   Source
		nested Source
	}{
		{"index", Index{Repository: repository}, Index{Repository: nested}},
		{"staged", Staged{Repository: repository}, Staged{Repository: nested}},
	} {
		t.Run(test.name, func(t *testing.T) {
			rootPaths, err := collect(t, test.root)
			if err != nil {
				t.Fatal(err)
			}
			nestedPaths, err := collect(t, test.nested)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(nestedPaths, rootPaths) {
				t.Fatalf("nested raw paths = %q, root raw paths = %q", nestedPaths, rootPaths)
			}
			assertStrings(t, nestedPaths, []string{"RootCase.txt", "rootcase.txt"})
			assertRepositoryRootRelative(t, nestedPaths)
		})
	}
}

func newRepositoryScopeFixture(t *testing.T) repositoryScopeFixture {
	t.Helper()
	repository := newRepository(t)
	git(t, repository, "config", "core.ignorecase", "false")
	nested := filepath.Join(repository, "nested")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}

	committedBlob := hashFixtureBlob(t, repository, "committed\n")
	nestedBlob := hashFixtureBlob(t, repository, "nested\n")
	git(t, repository, "update-index", "--add", "--cacheinfo", "100644", committedBlob, "RootCase.txt")
	git(t, repository, "update-index", "--add", "--cacheinfo", "100644", committedBlob, "rootcase.txt")
	git(t, repository, "update-index", "--add", "--cacheinfo", "100644", nestedBlob, "nested/ok.txt")
	tree := gitOutput(t, repository, "write-tree")
	commitID := gitOutput(t, repository, "commit-tree", tree, "-m", "repository scope fixture")
	git(t, repository, "update-ref", "HEAD", commitID)

	stagedBlob := hashFixtureBlob(t, repository, "staged\n")
	git(t, repository, "update-index", "--cacheinfo", "100644", stagedBlob, "RootCase.txt")
	git(t, repository, "update-index", "--cacheinfo", "100644", stagedBlob, "rootcase.txt")
	git(t, repository, "config", "diff.relative", "true")
	return repositoryScopeFixture{root: repository, nested: nested}
}

func assertRepositoryRootRelative(t *testing.T, paths [][]byte) {
	t.Helper()
	for _, path := range paths {
		if bytes.HasPrefix(path, []byte("../")) || bytes.Equal(path, []byte("ok.txt")) {
			t.Errorf("path is not repository-root-relative: %q", path)
		}
	}
}

func gitOutput(t *testing.T, repository string, args ...string) string {
	t.Helper()
	return string(bytes.TrimSpace([]byte(git(t, repository, args...))))
}
