package cmd

import "strings"

const modulePath = "github.com/tamcore/kubectl-mcp"

func userAgent(version, commit string) string {
	if version == "dev" {
		return modulePath + "@dev-" + commit
	}
	return modulePath + "@v" + strings.TrimPrefix(version, "v")
}
