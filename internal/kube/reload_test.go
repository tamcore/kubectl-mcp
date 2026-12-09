package kube

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tamcore/kubectl-mcp/internal/config"
)

func kubeconfigYAML(current string, contexts ...string) string {
	var b strings.Builder
	b.WriteString("apiVersion: v1\nkind: Config\nclusters:\n- name: c\n  cluster:\n    server: https://127.0.0.1:6443\n")
	b.WriteString("users:\n- name: u\n  user:\n    token: t\ncontexts:\n")
	for _, c := range contexts {
		fmt.Fprintf(&b, "- name: %s\n  context:\n    cluster: c\n    user: u\n", c)
	}
	fmt.Fprintf(&b, "current-context: %s\n", current)
	return b.String()
}

func writeKubeconfig(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newReloadPool(t *testing.T, content string) (*ClientPool, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	writeKubeconfig(t, path, content)
	pool, err := NewClientPool(&config.Config{Kubeconfig: path, AllowedContexts: []string{"*"}})
	if err != nil {
		t.Fatalf("NewClientPool: %v", err)
	}
	return pool, path
}

func TestReload_NewContextVisible(t *testing.T) {
	pool, path := newReloadPool(t, kubeconfigYAML("a", "a"))

	writeKubeconfig(t, path, kubeconfigYAML("b", "a", "b"))

	if got := sorted(pool.Contexts()); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("Contexts() = %v, want [a b]", got)
	}
	if got := pool.DefaultContext(); got != "b" {
		t.Fatalf("DefaultContext() = %q, want b", got)
	}
	if _, err := pool.ResolveContext("b"); err != nil {
		t.Fatalf("ResolveContext(b): %v", err)
	}
}

func TestReload_ClientCacheDroppedOnChange(t *testing.T) {
	pool, path := newReloadPool(t, kubeconfigYAML("a", "a"))

	first, err := pool.ClientFor("a")
	if err != nil {
		t.Fatal(err)
	}
	same, err := pool.ClientFor("a")
	if err != nil {
		t.Fatal(err)
	}
	if first != same {
		t.Fatal("expected cached client when kubeconfig is unchanged")
	}

	writeKubeconfig(t, path, strings.Replace(kubeconfigYAML("a", "a"), "6443", "7443", 1))

	second, err := pool.ClientFor("a")
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Fatal("expected new client after kubeconfig change")
	}
	if !strings.Contains(second.RestConfig.Host, "7443") {
		t.Fatalf("Host = %q, want new server", second.RestConfig.Host)
	}
}

func TestReload_InvalidFileKeepsLastGood(t *testing.T) {
	pool, path := newReloadPool(t, kubeconfigYAML("a", "a"))

	writeKubeconfig(t, path, "{not yaml")
	if got := pool.Contexts(); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("Contexts() after broken write = %v, want [a]", got)
	}

	writeKubeconfig(t, path, kubeconfigYAML("a", "a", "b"))
	if got := sorted(pool.Contexts()); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("Contexts() after fix = %v, want [a b]", got)
	}
}

func TestReload_RemovedContextRejected(t *testing.T) {
	pool, path := newReloadPool(t, kubeconfigYAML("a", "a", "b"))

	writeKubeconfig(t, path, kubeconfigYAML("a", "a"))

	if _, err := pool.ResolveContext("b"); err == nil {
		t.Fatal("expected error for removed context")
	}
}

func TestReload_TestPoolDoesNotReload(t *testing.T) {
	pool := newTestPool(&config.Config{AllowedContexts: []string{"*"}}, "x", "x")

	if got := pool.Contexts(); !slices.Equal(got, []string{"x"}) {
		t.Fatalf("Contexts() = %v, want [x]", got)
	}
}

func TestReload_ConcurrentAccess(t *testing.T) {
	pool, path := newReloadPool(t, kubeconfigYAML("a", "a"))

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for range 50 {
				_ = pool.Contexts()
				if ctx, err := pool.ResolveContext(""); err == nil {
					_, _ = pool.ClientFor(ctx)
				}
			}
		})
		writeKubeconfig(t, path, kubeconfigYAML("a", "a", fmt.Sprintf("c%d", i)))
	}
	wg.Wait()

	if got := sorted(pool.Contexts()); !slices.Equal(got, []string{"a", "c7"}) {
		t.Fatalf("Contexts() = %v, want [a c7]", got)
	}
}
