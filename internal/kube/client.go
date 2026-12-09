package kube

import (
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"

	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/tamcore/kubectl-mcp/internal/config"
)

// ClientPool manages lazily-created Kubernetes clients for multiple contexts.
// It reloads the kubeconfig when the content of its files changes.
type ClientPool struct {
	cfg              *config.Config
	snap             atomic.Pointer[snapshot]
	reload           bool
	reloadMu         sync.Mutex
	failedHash       string
	transportWrapper func(http.RoundTripper) http.RoundTripper
}

// ContextClient bundles the clients needed for a single kube-context.
type ContextClient struct {
	Dynamic    dynamic.Interface
	Clientset  kubernetes.Interface
	Discovery  discovery.DiscoveryInterface
	RestConfig *rest.Config
}

// NewClientPool loads and merges all kubeconfig files and returns a pool.
func NewClientPool(cfg *config.Config) (*ClientPool, error) {
	s, _, err := loadSnapshot(cfg.KubeconfigPaths())
	if err != nil {
		return nil, err
	}
	p := &ClientPool{cfg: cfg, reload: true}
	p.snap.Store(s)
	return p, nil
}

// SetTransportWrapper sets an HTTP transport wrapper that will be applied to
// all Kubernetes REST clients created by this pool. Must be called before
// any ClientFor calls.
func (p *ClientPool) SetTransportWrapper(wrapper func(http.RoundTripper) http.RoundTripper) {
	p.transportWrapper = wrapper
}

// Contexts returns the list of allowed context names.
func (p *ClientPool) Contexts() []string {
	var names []string
	for name := range p.current().raw.Contexts {
		if p.cfg.IsContextAllowed(name) {
			names = append(names, name)
		}
	}
	return names
}

// DefaultContext returns the effective default context name.
func (p *ClientPool) DefaultContext() string {
	return p.defaultContext(p.current())
}

func (p *ClientPool) defaultContext(s *snapshot) string {
	if p.cfg.Context != "" {
		return p.cfg.Context
	}
	return s.raw.CurrentContext
}

// ResolveContext returns the context to use: the provided name if non-empty
// and allowed, otherwise the default.
func (p *ClientPool) ResolveContext(requested string) (string, error) {
	s := p.current()
	if requested == "" {
		if p.cfg.RequireContext {
			return "", fmt.Errorf("context parameter is required (server started with --require-context)")
		}
		requested = p.defaultContext(s)
	}
	if !p.cfg.IsContextAllowed(requested) {
		return "", fmt.Errorf("context %q is not allowed", requested)
	}
	if _, ok := s.raw.Contexts[requested]; !ok {
		return "", fmt.Errorf("context %q not found in kubeconfig", requested)
	}
	return requested, nil
}

// ClientFor returns (or lazily creates) the clients for the given context name.
func (p *ClientPool) ClientFor(contextName string) (*ContextClient, error) {
	s := p.current()
	s.mu.RLock()
	if c, ok := s.clients[contextName]; ok {
		s.mu.RUnlock()
		return c, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	// Double-check after acquiring write lock.
	if c, ok := s.clients[contextName]; ok {
		return c, nil
	}

	restCfg, err := p.restConfigFor(s, contextName)
	if err != nil {
		return nil, err
	}

	dynClient, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("creating dynamic client for context %q: %w", contextName, err)
	}

	clientset, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("creating clientset for context %q: %w", contextName, err)
	}

	cc := &ContextClient{
		Dynamic:    dynClient,
		Clientset:  clientset,
		Discovery:  clientset.Discovery(),
		RestConfig: restCfg,
	}
	s.clients[contextName] = cc
	return cc, nil
}

func (p *ClientPool) restConfigFor(s *snapshot, contextName string) (*rest.Config, error) {
	// DeepCopy: client-go writes into shared exec provider configs.
	cc := clientcmd.NewNonInteractiveClientConfig(*s.raw.DeepCopy(), contextName, &clientcmd.ConfigOverrides{}, nil)
	restCfg, err := cc.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("building rest config for context %q: %w", contextName, err)
	}
	if p.cfg.UserAgent != "" {
		restCfg.UserAgent = p.cfg.UserAgent
	}
	if p.transportWrapper != nil {
		restCfg.WrapTransport = p.transportWrapper
	}
	return restCfg, nil
}
