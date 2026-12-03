package cmd

import "testing"

func TestUserAgent(t *testing.T) {
	tests := []struct {
		name, version, commit, want string
	}{
		{"release without v", "1.2.3", "abc1234", "github.com/tamcore/kubectl-mcp@v1.2.3"},
		{"release with v", "v1.2.3", "abc1234", "github.com/tamcore/kubectl-mcp@v1.2.3"},
		{"dev build", "dev", "abc1234", "github.com/tamcore/kubectl-mcp@dev-abc1234"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := userAgent(tt.version, tt.commit); got != tt.want {
				t.Fatalf("userAgent(%q, %q) = %q, want %q", tt.version, tt.commit, got, tt.want)
			}
		})
	}
}
