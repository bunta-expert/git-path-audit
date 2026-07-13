// Package app parses CLI arguments and coordinates scans.
package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
	"github.com/bunta-expert/git-path-audit/internal/report"
	"github.com/bunta-expert/git-path-audit/internal/rules"
	"github.com/bunta-expert/git-path-audit/internal/source"
	"github.com/bunta-expert/git-path-audit/internal/version"
)

const usage = `git-path-audit audits Git path names without modifying repository files.

Usage:
  git-path-audit scan [repository] [flags]
  git-path-audit [repository] [flags]
  git-path-audit version
  git-path-audit --version
  git-path-audit help
  git-path-audit --help
  git-path-audit -h

Repository:
  Pass a repository root or same-filesystem worktree descendant. Git-backed
  scans cover the whole repository and report repository-root-relative paths.
  No subtree mode; pass the root when discovery would cross a mount boundary.

Sources (choose at most one):
  --staged          scan staged A/C/M/R destination paths
  --tree REVISION   scan a recursive Git tree
  --stdin0          read NUL-delimited raw paths from stdin (no repository)

Output:
  --format FORMAT   text (default), json, or sarif
  --strict          make warnings fail the scan
  --no-color        disable color (machine formats are never colored)
`

type options struct {
	repository string
	staged     bool
	tree       string
	treeSet    bool
	stdin0     bool
	format     report.Format
	strict     bool
	noColor    bool
}

// Run executes the command and returns a process exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "version", "--version":
			if len(args) != 1 {
				return usageError(stderr, "version does not accept arguments")
			}
			return informationalOutput(stdout, stderr, "version", version.Info()+"\n")
		case "help", "--help", "-h":
			return informationalOutput(stdout, stderr, "help", usage)
		case "scan":
			args = args[1:]
		}
	}

	parsed, help, err := parseScan(args)
	if err != nil {
		return usageError(stderr, err.Error())
	}
	if help {
		return informationalOutput(stdout, stderr, "help", usage)
	}
	_ = parsed.noColor // The CLI intentionally emits uncolored text on every stream.

	var input source.Source
	switch {
	case parsed.stdin0:
		input = source.Stdin0{Reader: stdin}
	case parsed.treeSet:
		input = source.Tree{Repository: parsed.repository, Revision: parsed.tree}
	case parsed.staged:
		input = source.Staged{Repository: parsed.repository}
	default:
		input = source.Index{Repository: parsed.repository}
	}

	var rawPaths [][]byte
	err = input.Read(context.Background(), func(raw []byte) error {
		rawPaths = append(rawPaths, append([]byte(nil), raw...))
		return nil
	})
	if err != nil {
		return operationalError(stderr, err)
	}
	result := rules.Analyzer().Analyze(input.Kind(), rawPaths)
	var rendered bytes.Buffer
	if err := report.Write(&rendered, parsed.format, result, version.Info()); err != nil {
		return operationalError(stderr, err)
	}
	if _, err := io.Copy(stdout, &rendered); err != nil {
		return operationalError(stderr, fmt.Errorf("write report: %w", err))
	}
	return findingExit(result, parsed.strict)
}

func parseScan(args []string) (options, bool, error) {
	parsed := options{repository: ".", format: report.Text}
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			positional = append(positional, args[i+1:]...)
			i = len(args)
		case arg == "--help" || arg == "-h":
			return parsed, true, nil
		case arg == "--staged":
			parsed.staged = true
		case arg == "--stdin0":
			parsed.stdin0 = true
		case arg == "--strict":
			parsed.strict = true
		case arg == "--no-color":
			parsed.noColor = true
		case arg == "--tree":
			if i+1 >= len(args) {
				return parsed, false, fmt.Errorf("--tree requires a revision")
			}
			i++
			parsed.tree, parsed.treeSet = args[i], true
		case strings.HasPrefix(arg, "--tree="):
			parsed.tree, parsed.treeSet = strings.TrimPrefix(arg, "--tree="), true
		case arg == "--format":
			if i+1 >= len(args) {
				return parsed, false, fmt.Errorf("--format requires a value")
			}
			i++
			parsed.format = report.Format(args[i])
		case strings.HasPrefix(arg, "--format="):
			parsed.format = report.Format(strings.TrimPrefix(arg, "--format="))
		case strings.HasPrefix(arg, "-"):
			return parsed, false, fmt.Errorf("unknown flag %s", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) > 1 {
		return parsed, false, fmt.Errorf("scan accepts at most one repository argument")
	}
	if len(positional) == 1 {
		parsed.repository = positional[0]
	}
	if parsed.treeSet && parsed.tree == "" {
		return parsed, false, fmt.Errorf("--tree revision must not be empty")
	}
	modes := 0
	for _, active := range []bool{parsed.staged, parsed.treeSet, parsed.stdin0} {
		if active {
			modes++
		}
	}
	if modes > 1 {
		return parsed, false, fmt.Errorf("--staged, --tree, and --stdin0 are mutually exclusive")
	}
	if parsed.stdin0 && len(positional) > 0 {
		return parsed, false, fmt.Errorf("--stdin0 does not accept a repository argument")
	}
	switch parsed.format {
	case report.Text, report.JSON, report.SARIF:
	default:
		return parsed, false, fmt.Errorf("invalid format %s (want text, json, or sarif)", parsed.format)
	}
	return parsed, false, nil
}

func findingExit(result audit.Report, strict bool) int {
	if result.Count(audit.Error) > 0 || strict && result.Count(audit.Warning) > 0 {
		return 1
	}
	return 0
}

func usageError(stderr io.Writer, message string) int {
	fmt.Fprintf(stderr, "git-path-audit: %s\nRun 'git-path-audit help' for usage.\n", pathmodel.Display([]byte(message)))
	return 2
}

func operationalError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "git-path-audit: %s\n", pathmodel.Display([]byte(err.Error())))
	return 2
}

func informationalOutput(stdout, stderr io.Writer, name, value string) int {
	if _, err := io.WriteString(stdout, value); err != nil {
		return operationalError(stderr, fmt.Errorf("write %s: %w", name, err))
	}
	return 0
}
