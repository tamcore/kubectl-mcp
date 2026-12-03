package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/tamcore/kubectl-mcp/internal/cmd"
)

// Set via ldflags at build time.
var (
	version = "dev"
	commit  = "unknown"
)

const shortCommitLen = 7

func main() {
	cmd.SetVersion(version, vcsCommit(commit))
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// vcsCommit falls back to the VCS revision embedded by `go build` when ldflags did not set one.
func vcsCommit(fallback string) string {
	if fallback != "unknown" {
		return fallback
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return fallback
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= shortCommitLen {
			return s.Value[:shortCommitLen]
		}
	}
	return fallback
}
