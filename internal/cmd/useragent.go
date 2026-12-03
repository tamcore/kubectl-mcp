package cmd

import (
	"runtime/debug"
	"strings"
)

const (
	modulePath     = "github.com/tamcore/kubectl-mcp"
	devVersion     = "dev"
	unknownCommit  = "unknown"
	shortCommitLen = 7
)

func userAgent(version, commit string, info *debug.BuildInfo) string {
	if version != devVersion {
		return modulePath + "@v" + strings.TrimPrefix(version, "v")
	}
	// `go install module@vX` stamps the module version; local builds report "(devel)".
	if info != nil && strings.HasPrefix(info.Main.Version, "v") {
		return modulePath + "@" + info.Main.Version
	}
	if commit = resolveCommit(commit, info); commit != unknownCommit {
		return modulePath + "@dev-" + commit
	}
	return modulePath + "@" + unknownCommit
}

func resolveCommit(commit string, info *debug.BuildInfo) string {
	if commit != unknownCommit || info == nil {
		return commit
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= shortCommitLen {
			return s.Value[:shortCommitLen]
		}
	}
	return commit
}
