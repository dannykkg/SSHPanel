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
// a single Git private key is temporarily mounted and immediately unmounted on defer.
type ScopedAgentRouter struct {
	mu      sync.RWMutex
	keyring agent.Agent
	refs    int
}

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

// MountTemporary loads privKey into an ephemeral in-memory keyring for the duration of an operation.
func (r *ScopedAgentRouter) MountTemporary(privKey any, comment string) (func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.keyring == nil {
		r.keyring = agent.NewKeyring()
	}
	if err := r.keyring.Add(agent.AddedKey{
		PrivateKey: privKey,
		Comment:    comment,
	}); err != nil {
		return nil, err
	}
	r.refs++
	once := sync.Once{}
	return func() {
		once.Do(func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.refs--
			if r.refs <= 0 {
				r.refs = 0
				if r.keyring != nil {
					_ = r.keyring.RemoveAll()
					r.keyring = nil
				}
			}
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
	r.mu.RLock()
	kr := r.keyring
	r.mu.RUnlock()
	if kr == nil {
		return nil, errors.New("agent forwarding inactive")
	}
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
