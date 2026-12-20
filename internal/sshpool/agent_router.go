package sshpool

import (
	"errors"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

var _ agent.ExtendedAgent = (*ScopedAgentRouter)(nil)

// ScopedAgentRouter is registered ONCE per ssh.Client for "auth-agent@openssh.com" channels.
// By default it exposes zero keys and rejects all signing requests; during a Git pull session,
// a single Git private key is exclusively mounted into a fresh ephemeral keyring with a strict
// signing quota and immediately unmounted on defer so concurrent sessions never cross-pollinate keys.
type ScopedAgentRouter struct {
	mountMu        sync.Mutex // serializes temporary mounts on the same host connection
	mu             sync.RWMutex
	keyring        agent.Agent
	remainingSigns int
}

const defaultGitAgentSignQuota = 8

func NewScopedAgentRouter() *ScopedAgentRouter {
	return &ScopedAgentRouter{}
}

func (r *ScopedAgentRouter) Attach(client *ssh.Client) {
	chans := client.HandleChannelOpen("auth-agent@openssh.com")
	if chans == nil {
		return
	}
	go func() {
		for newChan := range chans {
			ch, reqs, err := newChan.Accept()
			if err != nil {
				continue
			}
			go ssh.DiscardRequests(reqs)
			go func(c ssh.Channel) {
				defer c.Close()
				_ = agent.ServeAgent(r, c)
			}(ch)
		}
	}()
}

// MountTemporary exclusively loads privKey into a fresh ephemeral in-memory keyring for the duration
// of one Git operation, with a bounded signing quota. Concurrent mounts on the same host wait cleanly
// until the active mount unmounts so deploy keys never leak across sessions.
func (r *ScopedAgentRouter) MountTemporary(privKey any, comment string) (func(), error) {
	r.mountMu.Lock()

	kr := agent.NewKeyring()
	if err := kr.Add(agent.AddedKey{
		PrivateKey: privKey,
		Comment:    comment,
	}); err != nil {
		r.mountMu.Unlock()
		return nil, err
	}

	r.mu.Lock()
	r.keyring = kr
	r.remainingSigns = defaultGitAgentSignQuota
	r.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			if r.keyring != nil {
				_ = r.keyring.RemoveAll()
				r.keyring = nil
			}
			r.remainingSigns = 0
			r.mu.Unlock()
			r.mountMu.Unlock()
		})
	}, nil
}

func (r *ScopedAgentRouter) List() ([]*agent.Key, error) {
	r.mu.RLock()
	kr := r.keyring
	r.mu.RUnlock()
	if kr == nil {
		return []*agent.Key{}, nil
	}
	return kr.List()
}

func (r *ScopedAgentRouter) Sign(key ssh.PublicKey, data []byte) (*ssh.Signature, error) {
	return r.SignWithFlags(key, data, 0)
}

func (r *ScopedAgentRouter) SignWithFlags(key ssh.PublicKey, data []byte, flags agent.SignatureFlags) (*ssh.Signature, error) {
	r.mu.Lock()
	kr := r.keyring
	if kr == nil {
		r.mu.Unlock()
		return nil, errors.New("agent forwarding inactive")
	}
	if r.remainingSigns <= 0 {
		r.mu.Unlock()
		return nil, errors.New("temporary agent signing quota exceeded")
	}
	r.remainingSigns--
	r.mu.Unlock()
	if ext, ok := kr.(agent.ExtendedAgent); ok {
		return ext.SignWithFlags(key, data, flags)
	}
	return kr.Sign(key, data)
}

func (r *ScopedAgentRouter) Extension(extensionType string, contents []byte) ([]byte, error) {
	return nil, agent.ErrExtensionUnsupported
}

func (r *ScopedAgentRouter) Add(key agent.AddedKey) error {
	return errors.New("operation not permitted")
}

func (r *ScopedAgentRouter) Remove(key ssh.PublicKey) error {
	return errors.New("operation not permitted")
}

func (r *ScopedAgentRouter) RemoveAll() error {
	return errors.New("operation not permitted")
}

func (r *ScopedAgentRouter) Lock(passphrase []byte) error {
	return errors.New("operation not permitted")
}

func (r *ScopedAgentRouter) Unlock(passphrase []byte) error {
	return errors.New("operation not permitted")
}

func (r *ScopedAgentRouter) Signers() ([]ssh.Signer, error) {
	r.mu.RLock()
	kr := r.keyring
	r.mu.RUnlock()
	if kr == nil {
		return nil, nil
	}
	return kr.Signers()
}
