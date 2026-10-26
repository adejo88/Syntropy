package wghost

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config controls host WireGuard peer application.
type Config struct {
	// ApplyHost enables running `wg set` on the host interface.
	ApplyHost bool
	// Interface is the host WG interface name (e.g. wg-syntropy).
	Interface string
	// PublicKeyFile optional path to hub public key (for status).
	PublicKeyFile string
	// PrivateKeyFile optional path to hub private key (status only if needed).
	PrivateKeyFile string
	// ListenPort expected listen port for status.
	ListenPort int
}

// FromEnv loads config from environment.
func FromEnv() Config {
	c := Config{
		ApplyHost:      env("SYNTROPY_WG_APPLY_HOST", "0") == "1",
		Interface:      env("SYNTROPY_WG_INTERFACE", "wg-syntropy"),
		PublicKeyFile:  env("SYNTROPY_WG_HUB_PUBLIC_KEY_FILE", "/etc/syntropy/wg/hub.pub"),
		PrivateKeyFile: env("SYNTROPY_WG_HUB_PRIVATE_KEY_FILE", "/etc/syntropy/wg/hub.key"),
		ListenPort:     51820,
	}
	return c
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// ApplyPeer adds or updates a peer on the host interface.
func (c Config) ApplyPeer(publicKey, allowedIP string, keepalive int) error {
	if !c.ApplyHost {
		return nil
	}
	if c.Interface == "" || publicKey == "" || allowedIP == "" {
		return fmt.Errorf("wg apply: interface, public key, and allowed_ip required")
	}
	if keepalive <= 0 {
		keepalive = 25
	}
	// allowed-ips must include mask for wg
	ip := allowedIP
	if !strings.Contains(ip, "/") {
		ip += "/32"
	}
	args := []string{
		"set", c.Interface,
		"peer", publicKey,
		"allowed-ips", ip,
		"persistent-keepalive", fmt.Sprintf("%d", keepalive),
	}
	cmd := exec.Command("wg", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("wg set: %w: %s", err, strings.TrimSpace(string(out)))
	}
	// `wg set` programs the crypto peer only; it installs no kernel route, so
	// without this hub->router packets leave via the default gateway and the
	// RouterOS API dial times out while the handshake still looks healthy.
	if out, err := exec.Command("ip", "route", "replace", ip, "dev", c.Interface).CombinedOutput(); err != nil {
		return fmt.Errorf("ip route replace %s dev %s: %w: %s", ip, c.Interface, err, strings.TrimSpace(string(out)))
	}
	// Persist peers across reboot (wg set alone is runtime-only)
	_ = persistWG(c.Interface)
	return nil
}

// persistWG tries to write the live interface config so peers survive reboot.
func persistWG(iface string) error {
	if iface == "" {
		return nil
	}
	// Prefer wg-quick save when the interface is managed by wg-quick
	if err := exec.Command("wg-quick", "save", iface).Run(); err == nil {
		return nil
	}
	// Fallback: dump live conf into /etc/wireguard/<iface>.conf (best-effort)
	out, err := exec.Command("wg", "showconf", iface).CombinedOutput()
	if err != nil {
		return err
	}
	path := filepath.Join("/etc/wireguard", iface+".conf")
	return os.WriteFile(path, out, 0o600)
}

// RemovePeer removes a peer from the host interface.
func (c Config) RemovePeer(publicKey string) error {
	if !c.ApplyHost {
		return nil
	}
	if c.Interface == "" || publicKey == "" {
		return fmt.Errorf("wg remove: interface and public key required")
	}
	cmd := exec.Command("wg", "set", c.Interface, "peer", publicKey, "remove")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("wg remove: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Status is a snapshot for provision/dashboard.
type Status struct {
	ApplyHost   bool   `json:"apply_host"`
	Interface   string `json:"interface"`
	ListenPort  int    `json:"listen_port,omitempty"`
	PublicKey   string `json:"public_key,omitempty"`
	InterfaceUp bool   `json:"interface_up"`
	PeerCount   int    `json:"peer_count"`
	RawShow     string `json:"raw_show,omitempty"`
	Error       string `json:"error,omitempty"`
}

// GetStatus inspects host WireGuard.
func (c Config) GetStatus() Status {
	st := Status{
		ApplyHost:  c.ApplyHost,
		Interface:  c.Interface,
		ListenPort: c.ListenPort,
	}
	if b, err := os.ReadFile(c.PublicKeyFile); err == nil {
		st.PublicKey = strings.TrimSpace(string(b))
	}
	if c.Interface == "" {
		st.Error = "interface not configured"
		return st
	}
	cmd := exec.Command("wg", "show", c.Interface)
	out, err := cmd.CombinedOutput()
	if err != nil {
		st.Error = strings.TrimSpace(string(out))
		if st.Error == "" {
			st.Error = err.Error()
		}
		return st
	}
	st.InterfaceUp = true
	st.RawShow = string(out)
	// count peers: lines starting with "peer:"
	for _, line := range strings.Split(st.RawShow, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "peer:") {
			st.PeerCount++
		}
	}
	return st
}

// LivePeer is one peer from `wg show <iface> dump`.
type LivePeer struct {
	PublicKey           string     `json:"public_key"`
	Endpoint            string     `json:"endpoint,omitempty"`
	AllowedIPs          string     `json:"allowed_ips,omitempty"`
	LastHandshakeAt     *time.Time `json:"last_handshake_at,omitempty"`
	LastHandshakeUnix   int64      `json:"last_handshake_unix"`
	TransferRx          int64      `json:"transfer_rx"`
	TransferTx          int64      `json:"transfer_tx"`
	PersistentKeepalive int        `json:"persistent_keepalive"`
	Online              bool       `json:"online"`
}

// ListLivePeers parses `wg show <iface> dump` (machine-readable handshakes).
// Dump format:
//
//	line0: private-key  public-key  listen-port  fwmark
//	peers: public-key  psk  endpoint  allowed-ips  latest-handshake  rx  tx  keepalive
func (c Config) ListLivePeers() ([]LivePeer, error) {
	if c.Interface == "" {
		return nil, fmt.Errorf("wg dump: interface not configured")
	}
	out, err := exec.Command("wg", "show", c.Interface, "dump").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("wg dump: %w: %s", err, strings.TrimSpace(string(out)))
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 0 {
		return nil, nil
	}
	var peers []LivePeer
	// Skip interface line (first).
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Fields are tab-separated in dump.
		fields := strings.Split(line, "\t")
		if len(fields) < 8 {
			// Fallback: whitespace
			fields = strings.Fields(line)
		}
		if len(fields) < 8 {
			continue
		}
		p := LivePeer{
			PublicKey:  fields[0],
			Endpoint:   fields[2],
			AllowedIPs: fields[3],
		}
		if fields[2] == "(none)" {
			p.Endpoint = ""
		}
		if hs, err := strconv.ParseInt(fields[4], 10, 64); err == nil {
			p.LastHandshakeUnix = hs
			if hs > 0 {
				t := time.Unix(hs, 0).UTC()
				p.LastHandshakeAt = &t
				// Online if handshake within 3 minutes (matches fleet.GetRouterStatus).
				p.Online = time.Since(t) < 3*time.Minute
			}
		}
		if rx, err := strconv.ParseInt(fields[5], 10, 64); err == nil {
			p.TransferRx = rx
		}
		if tx, err := strconv.ParseInt(fields[6], 10, 64); err == nil {
			p.TransferTx = tx
		}
		if ka, err := strconv.Atoi(fields[7]); err == nil {
			p.PersistentKeepalive = ka
		}
		peers = append(peers, p)
	}
	return peers, nil
}

// EnsureDir is a tiny helper for tests / ops.
func EnsureDir(path string) error {
	return os.MkdirAll(filepath.Dir(path), 0o700)
}
