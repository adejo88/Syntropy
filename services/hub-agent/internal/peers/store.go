package peers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Peer is desired WG peer state held by the hub-agent.
type Peer struct {
	PublicKey           string     `json:"public_key"`
	AllowedIP           string     `json:"allowed_ip"`
	Endpoint            string     `json:"endpoint,omitempty"`
	PersistentKeepalive int        `json:"persistent_keepalive"`
	RouterID            string     `json:"router_id,omitempty"`
	OrgID               string     `json:"org_id,omitempty"`
	LastHandshakeAt     *time.Time `json:"last_handshake_at,omitempty"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// Store is a peer map with optional JSON file persistence.
type Store struct {
	mu       sync.RWMutex
	peers    map[string]Peer
	persist  string // path; empty = memory only
}

// NewStore creates an empty peer store. If persistPath is set, loads and saves there.
func NewStore(persistPath string) *Store {
	s := &Store{peers: make(map[string]Peer), persist: persistPath}
	if persistPath != "" {
		_ = s.load()
	}
	return s
}

// Upsert inserts or updates a peer.
func (s *Store) Upsert(p Peer) Peer {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.UpdatedAt = time.Now().UTC()
	if p.PersistentKeepalive == 0 {
		p.PersistentKeepalive = 25
	}
	s.peers[p.PublicKey] = p
	_ = s.saveLocked()
	return p
}

// Get returns a peer by public key.
func (s *Store) Get(publicKey string) (Peer, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.peers[publicKey]
	return p, ok
}

// Delete removes a peer.
func (s *Store) Delete(publicKey string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.peers[publicKey]; !ok {
		return false
	}
	delete(s.peers, publicKey)
	_ = s.saveLocked()
	return true
}

// List returns all peers.
func (s *Store) List() []Peer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Peer, 0, len(s.peers))
	for _, p := range s.peers {
		out = append(out, p)
	}
	return out
}

func (s *Store) load() error {
	b, err := os.ReadFile(s.persist)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var items []Peer
	if err := json.Unmarshal(b, &items); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range items {
		if p.PublicKey != "" {
			s.peers[p.PublicKey] = p
		}
	}
	return nil
}

func (s *Store) saveLocked() error {
	if s.persist == "" {
		return nil
	}
	items := make([]Peer, 0, len(s.peers))
	for _, p := range s.peers {
		items = append(items, p)
	}
	b, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.persist), 0o755); err != nil {
		return err
	}
	tmp := s.persist + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.persist)
}
