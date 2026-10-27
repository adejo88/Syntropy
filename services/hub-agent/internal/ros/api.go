package ros

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Resource is a subset of /system/resource print.
type Resource struct {
	CPULoadPct    float64 `json:"cpu_load_pct"`
	FreeMemory    int64   `json:"free_memory"`
	TotalMemory   int64   `json:"total_memory"`
	MemoryUsedPct float64 `json:"memory_used_pct"`
	UptimeSec     int64   `json:"uptime_sec"`
	FreeHDD       int64   `json:"free_hdd,omitempty"`
	TotalHDD      int64   `json:"total_hdd,omitempty"`
	DiskUsedPct   float64 `json:"disk_used_pct"`
	Version       string  `json:"version,omitempty"`
	BoardName     string  `json:"board_name,omitempty"`
	Architecture  string  `json:"architecture_name,omitempty"`
}

// Client is a minimal RouterOS binary API client (TCP 8728).
type Client struct {
	Addr    string // host:port
	User    string
	Pass    string
	Timeout time.Duration
}

// FetchResource logs in and reads /system/resource.
func (c Client) FetchResource() (Resource, error) {
	if c.Addr == "" {
		return Resource{}, fmt.Errorf("ros api: address required")
	}
	if c.User == "" {
		c.User = "admin"
	}
	if c.Timeout <= 0 {
		c.Timeout = 8 * time.Second
	}
	conn, err := net.DialTimeout("tcp", c.Addr, c.Timeout)
	if err != nil {
		return Resource{}, fmt.Errorf("ros dial: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(c.Timeout))

	api := &apiConn{conn: conn}
	if err := api.login(c.User, c.Pass); err != nil {
		return Resource{}, err
	}
	replies, err := api.talk([]string{"/system/resource/print"})
	if err != nil {
		return Resource{}, err
	}
	attrs := map[string]string{}
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		for _, w := range sent[1:] {
			if strings.HasPrefix(w, "=") {
				if i := strings.Index(w[1:], "="); i >= 0 {
					attrs[w[1:1+i]] = w[2+i:]
				}
			}
		}
	}
	if len(attrs) == 0 {
		return Resource{}, fmt.Errorf("ros api: empty resource reply")
	}
	return parseResource(attrs), nil
}

// InterfaceInfo is one /interface print row.
type InterfaceInfo struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Running  bool   `json:"running"`
	Disabled bool   `json:"disabled"`
	Source   string `json:"source"`
}

// FetchInterfaces logs in and reads /interface/print.
func (c Client) FetchInterfaces() ([]InterfaceInfo, error) {
	if c.Addr == "" {
		return nil, fmt.Errorf("ros api: address required")
	}
	if c.User == "" {
		c.User = "admin"
	}
	if c.Timeout <= 0 {
		c.Timeout = 8 * time.Second
	}
	conn, err := net.DialTimeout("tcp", c.Addr, c.Timeout)
	if err != nil {
		return nil, fmt.Errorf("ros dial: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(c.Timeout))
	api := &apiConn{conn: conn}
	if err := api.login(c.User, c.Pass); err != nil {
		return nil, err
	}
	replies, err := api.talk([]string{"/interface/print"})
	if err != nil {
		return nil, err
	}
	var out []InterfaceInfo
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		attrs := map[string]string{}
		for _, w := range sent[1:] {
			if strings.HasPrefix(w, "=") {
				if i := strings.Index(w[1:], "="); i >= 0 {
					attrs[w[1:1+i]] = w[2+i:]
				}
			}
		}
		name := attrs["name"]
		if name == "" {
			continue
		}
		out = append(out, InterfaceInfo{
			Name:     name,
			Type:     attrs["type"],
			Running:  attrs["running"] == "true",
			Disabled: attrs["disabled"] == "true",
			Source:   "routeros_api",
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("ros api: no interfaces")
	}
	return out, nil
}

func parseResource(a map[string]string) Resource {
	r := Resource{
		Version:      a["version"],
		BoardName:    a["board-name"],
		Architecture: a["architecture-name"],
	}
	if v, err := strconv.ParseFloat(a["cpu-load"], 64); err == nil {
		r.CPULoadPct = v
	}
	r.FreeMemory = parseInt64(a["free-memory"])
	r.TotalMemory = parseInt64(a["total-memory"])
	if r.TotalMemory > 0 {
		used := r.TotalMemory - r.FreeMemory
		if used < 0 {
			used = 0
		}
		r.MemoryUsedPct = float64(used) * 100 / float64(r.TotalMemory)
	}
	r.UptimeSec = parseUptime(a["uptime"])
	r.FreeHDD = parseInt64(a["free-hdd-space"])
	r.TotalHDD = parseInt64(a["total-hdd-space"])
	if r.TotalHDD > 0 {
		used := r.TotalHDD - r.FreeHDD
		if used < 0 {
			used = 0
		}
		r.DiskUsedPct = float64(used) * 100 / float64(r.TotalHDD)
	}
	return r
}

func parseInt64(s string) int64 {
	s = strings.TrimSpace(s)
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// parseUptime handles RouterOS forms like 1w2d3h4m5s, 5h12m, 32s
func parseUptime(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	var total int64
	num := int64(0)
	for _, ch := range s {
		if ch >= '0' && ch <= '9' {
			num = num*10 + int64(ch-'0')
			continue
		}
		switch ch {
		case 'w':
			total += num * 7 * 24 * 3600
		case 'd':
			total += num * 24 * 3600
		case 'h':
			total += num * 3600
		case 'm':
			total += num * 60
		case 's':
			total += num
		}
		num = 0
	}
	return total
}

type apiConn struct {
	conn net.Conn
	// reopen dials a new API session and logs in again. RouterOS applies a
	// group policy change only to sessions opened after the change. Nil in tests.
	reopen func() error
}

func (a *apiConn) login(user, pass string) error {
	// Modern RouterOS (v6.43+ and all v7.x): send /login with =name= and =password= directly.
	replies, err := a.talk([]string{"/login", "=name=" + user, "=password=" + pass})
	if err != nil {
		return err
	}
	var challengeRet string
	for _, sent := range replies {
		if len(sent) > 0 && sent[0] == "!done" {
			for _, w := range sent {
				if strings.HasPrefix(w, "=ret=") {
					challengeRet = strings.TrimPrefix(w, "=ret=")
				}
			}
			if challengeRet == "" {
				// Modern RouterOS v7+ successful login
				return nil
			}
		}
		if len(sent) > 0 && sent[0] == "!trap" {
			// Some versions return !trap if plain login is not supported, or if bad password
			for _, w := range sent {
				if strings.HasPrefix(w, "=ret=") {
					challengeRet = strings.TrimPrefix(w, "=ret=")
				}
			}
			if challengeRet == "" {
				return fmt.Errorf("ros login failed: %v", sent)
			}
		}
	}

	// Legacy pre-6.43 challenge/response fallback
	if challengeRet != "" {
		chal, err := hex.DecodeString(challengeRet)
		if err != nil {
			return fmt.Errorf("ros challenge: %w", err)
		}
		h := md5.New()
		h.Write([]byte{0})
		h.Write([]byte(pass))
		h.Write(chal)
		resp := hex.EncodeToString(h.Sum(nil))
		chalReplies, err := a.talk([]string{"/login", "=name=" + user, "=response=" + resp})
		if err != nil {
			return err
		}
		for _, sent := range chalReplies {
			if len(sent) > 0 && sent[0] == "!trap" {
				return fmt.Errorf("ros login failed: %v", sent)
			}
		}
		return nil
	}

	return nil
}

func (a *apiConn) talk(words []string) ([][]string, error) {
	if err := a.send(words); err != nil {
		return nil, err
	}
	var out [][]string
	for {
		sent, err := a.recvSentence()
		if err != nil {
			return out, err
		}
		if len(sent) == 0 {
			continue
		}
		out = append(out, sent)
		// A failed command is !trap followed by !done. Stopping on !trap
		// leaves that !done in the socket, and the next command reads it
		// (or the previous trap) as its own reply. Seen on MAIN ROUTER:
		// /ip/address remove_where reported "device already added as bridge
		// port", which was the bridge-port add before it.
		if sent[0] == "!done" || sent[0] == "!fatal" {
			break
		}
	}
	return out, nil
}

func (a *apiConn) send(words []string) error {
	var buf []byte
	for _, w := range words {
		b := []byte(w)
		buf = append(buf, encodeLen(len(b))...)
		buf = append(buf, b...)
	}
	buf = append(buf, 0)
	_, err := a.conn.Write(buf)
	return err
}

func (a *apiConn) recvSentence() ([]string, error) {
	var words []string
	for {
		l, err := a.readLen()
		if err != nil {
			return nil, err
		}
		if l == 0 {
			break
		}
		buf := make([]byte, l)
		n := 0
		for n < l {
			c, err := a.conn.Read(buf[n:])
			if err != nil {
				return nil, err
			}
			n += c
		}
		words = append(words, string(buf))
	}
	return words, nil
}

func (a *apiConn) readLen() (int, error) {
	b := make([]byte, 1)
	if _, err := a.conn.Read(b); err != nil {
		return 0, err
	}
	c := b[0]
	if c&0x80 == 0 {
		return int(c), nil
	}
	if c&0xC0 == 0x80 {
		b2 := make([]byte, 1)
		if _, err := a.conn.Read(b2); err != nil {
			return 0, err
		}
		return int(c&0x3F)<<8 | int(b2[0]), nil
	}
	if c&0xE0 == 0xC0 {
		b2 := make([]byte, 2)
		if _, err := a.conn.Read(b2); err != nil {
			return 0, err
		}
		return int(c&0x1F)<<16 | int(b2[0])<<8 | int(b2[1]), nil
	}
	return 0, fmt.Errorf("ros api: unsupported length encoding 0x%x", c)
}

func encodeLen(n int) []byte {
	if n < 0x80 {
		return []byte{byte(n)}
	}
	if n < 0x4000 {
		return []byte{byte(n>>8) | 0x80, byte(n)}
	}
	return []byte{byte(n>>16) | 0xC0, byte(n >> 8), byte(n)}
}
