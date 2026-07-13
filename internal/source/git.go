package source

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const maxGitStderr = 8192

var repositoryRoutingGitEnvironment = []string{
	// Git 2.45's canonical repository-local environment.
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

	// Additional routing and receive-pack context that must not override an
	// explicit repository argument.
	"GIT_NAMESPACE",
	"GIT_CEILING_DIRECTORIES",
	"GIT_DISCOVERY_ACROSS_FILESYSTEM",
	"GIT_QUARANTINE_PATH",
}

var gitConfigCompanionPrefixes = []string{
	"GIT_CONFIG_KEY_",
	"GIT_CONFIG_VALUE_",
}

var gitPathspecEnvironment = []string{
	"GIT_LITERAL_PATHSPECS",
	"GIT_GLOB_PATHSPECS",
	"GIT_NOGLOB_PATHSPECS",
	"GIT_ICASE_PATHSPECS",
}

type gitRunner struct {
	repository string
}

func (r gitRunner) output(ctx context.Context, args ...string) ([]byte, error) {
	commandArgs := append([]string{
		"--no-lazy-fetch",
		"--no-optional-locks",
		"-C", r.repository,
		"-c", "core.fsmonitor=false",
	}, args...)
	cmd := exec.CommandContext(ctx, "git", commandArgs...)
	cmd.Env = hardenedGitEnvironment(os.Environ())
	var stdout bytes.Buffer
	stderr := &limitedBuffer{remaining: maxGitStderr}
	cmd.Stdout = &stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		name := "command"
		if len(args) > 0 {
			name = args[0]
		}
		contextErr := ctx.Err()
		cause := err
		if contextErr != nil {
			cause = contextErr
		}
		rawDiagnostic := stderr.Bytes()
		if len(rawDiagnostic) == 0 {
			return nil, fmt.Errorf("git %s failed without diagnostic output: %w", name, cause)
		}
		detail := gitDiagnostic(rawDiagnostic)
		if contextErr != nil {
			return nil, fmt.Errorf("git %s failed: %s: %w", name, detail, cause)
		}
		return nil, fmt.Errorf("git %s failed: %s", name, detail)
	}
	return stdout.Bytes(), nil
}

func gitDiagnostic(raw []byte) string {
	detail := trimTerminalLineEnding(raw)
	if len(detail) == 0 {
		return "no diagnostic output"
	}
	return string(detail)
}

func hardenedGitEnvironment(environment []string) []string {
	result := make([]string, 0, len(environment)+2)
	for _, entry := range environment {
		name, _, ok := strings.Cut(entry, "=")
		if ok && shouldStripGitEnvironment(name) {
			continue
		}
		result = append(result, entry)
	}
	return append(result, "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0")
}

func shouldStripGitEnvironment(name string) bool {
	if strings.EqualFold(name, "GIT_NO_LAZY_FETCH") || strings.EqualFold(name, "GIT_OPTIONAL_LOCKS") {
		return true
	}
	for _, blocked := range repositoryRoutingGitEnvironment {
		if strings.EqualFold(name, blocked) {
			return true
		}
	}
	for _, blocked := range gitPathspecEnvironment {
		if strings.EqualFold(name, blocked) {
			return true
		}
	}
	for _, prefix := range gitConfigCompanionPrefixes {
		if len(name) >= len(prefix) && strings.EqualFold(name[:len(prefix)], prefix) {
			return true
		}
	}
	return false
}

func trimTerminalLineEnding(raw []byte) []byte {
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		return raw
	}
	raw = raw[:len(raw)-1]
	if len(raw) > 0 && raw[len(raw)-1] == '\r' {
		raw = raw[:len(raw)-1]
	}
	return raw
}

type limitedBuffer struct {
	buf       bytes.Buffer
	remaining int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	original := len(p)
	if len(p) > b.remaining {
		p = p[:b.remaining]
		b.truncated = true
	}
	_, _ = b.buf.Write(p)
	b.remaining -= len(p)
	return original, nil
}

func (b *limitedBuffer) Bytes() []byte {
	if !b.truncated {
		return b.buf.Bytes()
	}
	return append(append([]byte(nil), b.buf.Bytes()...), []byte(" [truncated]")...)
}
