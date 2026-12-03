package cmd

import (
	"runtime/debug"
	"testing"
)

func buildInfo(mainVersion, revision string) *debug.BuildInfo {
	info := &debug.BuildInfo{Main: debug.Module{Version: mainVersion}}
	if revision != "" {
		info.Settings = []debug.BuildSetting{{Key: "vcs.revision", Value: revision}}
	}
	return info
}

func TestUserAgent(t *testing.T) {
	const sha = "abc1234def5678"
	tests := []struct {
		name, version, commit string
		info                  *debug.BuildInfo
		want                  string
	}{
		{"ldflags semver without v", "1.2.3", "abc1234", nil, "github.com/tamcore/kubectl-mcp@v1.2.3"},
		{"ldflags semver with v", "v1.2.3", "abc1234", nil, "github.com/tamcore/kubectl-mcp@v1.2.3"},
		{"go install module version", "dev", "unknown", buildInfo("v1.4.0", ""), "github.com/tamcore/kubectl-mcp@v1.4.0"},
		{"ldflags commit", "dev", "abc1234", buildInfo("(devel)", sha), "github.com/tamcore/kubectl-mcp@dev-abc1234"},
		{"vcs commit fallback", "dev", "unknown", buildInfo("(devel)", sha), "github.com/tamcore/kubectl-mcp@dev-abc1234"},
		{"no build info", "dev", "unknown", nil, "github.com/tamcore/kubectl-mcp@unknown"},
		{"no vcs revision", "dev", "unknown", buildInfo("(devel)", ""), "github.com/tamcore/kubectl-mcp@unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := userAgent(tt.version, tt.commit, tt.info); got != tt.want {
				t.Fatalf("userAgent() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveCommit(t *testing.T) {
	if got := resolveCommit("unknown", buildInfo("(devel)", "abc1234def5678")); got != "abc1234" {
		t.Fatalf("resolveCommit() = %q, want abc1234", got)
	}
	if got := resolveCommit("fff0000", buildInfo("(devel)", "abc1234def5678")); got != "fff0000" {
		t.Fatalf("resolveCommit() = %q, want fff0000", got)
	}
}
