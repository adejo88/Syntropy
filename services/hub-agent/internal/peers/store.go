package peers

import (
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

// Store is an in-memory peer map (Phase 0.5; production may use wgctrl).
type Store struct {
	mu    sync.RWMutex
	peers map[string]Peer
}

// NewStore creates an empty peer store.
func NewStore() *Store {
	return &Store{peers: make(map[string]Peer)}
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
