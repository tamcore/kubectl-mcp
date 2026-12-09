package kube

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"sync"

	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

// snapshot is one immutable view of the merged kubeconfig plus the clients
// built from it. A kubeconfig change replaces the whole snapshot.
type snapshot struct {
	raw     clientcmdapi.Config
	hash    string
	mu      sync.RWMutex
	clients map[string]*ContextClient
}

func newSnapshot(raw clientcmdapi.Config, hash string, clients map[string]*ContextClient) *snapshot {
	if clients == nil {
		clients = make(map[string]*ContextClient)
	}
	return &snapshot{raw: raw, hash: hash, clients: clients}
}

// fingerprint hashes the content (or read error) of every kubeconfig path.
func fingerprint(paths []string) string {
	h := sha256.New()
	for _, p := range paths {
		b, err := os.ReadFile(p)
		_, _ = fmt.Fprintf(h, "%q\x00", p)
		if err != nil {
			_, _ = fmt.Fprintf(h, "error:%v\x00", err)
			continue
		}
		_, _ = fmt.Fprintf(h, "%d\x00", len(b))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// loadSnapshot loads the merged kubeconfig. It also returns the content hash
// the load is based on, or "" when the files changed during the load, so the
// next access tries again.
func loadSnapshot(paths []string) (*snapshot, string, error) {
	before := fingerprint(paths)
	raw, err := (&clientcmd.ClientConfigLoadingRules{Precedence: paths}).Load()
	hash := before
	if fingerprint(paths) != before {
		hash = ""
	}
	if err != nil {
		return nil, hash, fmt.Errorf("loading kubeconfig: %w", err)
	}
	return newSnapshot(*raw, hash, nil), hash, nil
}

// current returns the snapshot for the kubeconfig content on disk now,
// reloading it when the content has changed since the last load.
func (p *ClientPool) current() *snapshot {
	s := p.snap.Load()
	if !p.reload {
		return s
	}
	paths := p.cfg.KubeconfigPaths()
	if fingerprint(paths) == s.hash {
		return s
	}

	p.reloadMu.Lock()
	defer p.reloadMu.Unlock()
	s = p.snap.Load()
	now := fingerprint(paths)
	if now == s.hash || now == p.failedHash {
		return s
	}
	next, hash, err := loadSnapshot(paths)
	if err != nil {
		p.failedHash = hash
		// Load errors can embed kubeconfig content (tokens, keys); log no detail.
		log.Printf("kubectl-mcp: kubeconfig reload failed (invalid or unreadable file), keeping previous config")
		return s
	}
	p.failedHash = ""
	p.snap.Store(next)
	return next
}
