// Package version exposes build metadata for git-path-audit.
package version

var (
	Version   = "0.0.1"
	Commit    = "unknown"
	BuildDate = "unknown"
)

// Info is the stable short version shown by the CLI.
func Info() string {
	return Version
}
