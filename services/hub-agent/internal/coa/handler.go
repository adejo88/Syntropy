package coa

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Handler sends RADIUS Disconnect-Request (DM) / CoA over UDP to MikroTik (WG IP).
type Handler struct{}

// NewHandler constructs CoA handler.
func NewHandler() *Handler { return &Handler{} }

type coaRequest struct {
	TargetIP      string            `json:"target_ip"`
	NasIdentifier string            `json:"nas_identifier"`
	AcctSessionID string            `json:"acct_session_id"`
	Username      string            `json:"username"`
	Action        string            `json:"action"` // disconnect | upgrade
	Secret        string            `json:"secret"`
	Port          int               `json:"port"`
	Attributes    map[string]string `json:"attributes"`
}

type coaResponse struct {
	Accepted  bool   `json:"accepted"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	LatencyMS int64  `json:"latency_ms"`
}

// Post POST /internal/v1/coa
func (h *Handler) Post(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var req coaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, coaResponse{Accepted: false, Code: "INVALID_REQUEST", Message: "invalid json"})
		return
	}
	if req.TargetIP == "" || req.Action == "" {
		writeJSON(w, http.StatusBadRequest, coaResponse{Accepted: false, Code: "INVALID_REQUEST", Message: "target_ip and action required"})
		return
	}
	port := req.Port
	if port == 0 {
		port = 3799
	}
	// MikroTik Hotspot incoming accepts Disconnect-Request on /radius incoming port (default 3799).
	if strings.EqualFold(req.Action, "disconnect") || strings.EqualFold(req.Action, "dm") {
		if req.Secret == "" {
			writeJSON(w, http.StatusOK, coaResponse{
				Accepted:  false,
				Code:      "COA_NO_SECRET",
				Message:   "org RADIUS secret missing; credentials still revoked in Core",
				LatencyMS: time.Since(start).Milliseconds(),
			})
			return
		}
		if req.Username == "" && req.AcctSessionID == "" {
			writeJSON(w, http.StatusOK, coaResponse{
				Accepted:  false,
				Code:      "COA_NO_SESSION",
				Message:   "username or acct_session_id required",
				LatencyMS: time.Since(start).Milliseconds(),
			})
			return
		}
		code, msg, err := sendDisconnect(req.TargetIP, port, req.Secret, req.Username, req.AcctSessionID, req.NasIdentifier)
		if err != nil {
			writeJSON(w, http.StatusOK, coaResponse{
				Accepted:  false,
				Code:      code,
				Message:   msg + ": " + err.Error(),
				LatencyMS: time.Since(start).Milliseconds(),
			})
			return
		}
		writeJSON(w, http.StatusOK, coaResponse{
			Accepted:  code == "Disconnect-ACK" || code == "COA_ACK",
			Code:      code,
			Message:   msg,
			LatencyMS: time.Since(start).Milliseconds(),
		})
		return
	}
	if strings.EqualFold(req.Action, "upgrade") || strings.EqualFold(req.Action, "coa") {
		if req.Secret == "" {
			writeJSON(w, http.StatusOK, coaResponse{
				Accepted: false, Code: "COA_NO_SECRET",
				Message: "RADIUS secret missing", LatencyMS: time.Since(start).Milliseconds(),
			})
			return
		}
		code, msg, err := sendCoA(req.TargetIP, port, req.Secret, req.Username, req.AcctSessionID, req.NasIdentifier, req.Attributes)
		if err != nil {
			writeJSON(w, http.StatusOK, coaResponse{
				Accepted: false, Code: code, Message: msg + ": " + err.Error(),
				LatencyMS: time.Since(start).Milliseconds(),
			})
			return
		}
		writeJSON(w, http.StatusOK, coaResponse{
			Accepted: code == "CoA-ACK", Code: code, Message: msg,
			LatencyMS: time.Since(start).Milliseconds(),
		})
		return
	}
	writeJSON(w, http.StatusOK, coaResponse{
		Accepted:  false,
		Code:      "COA_UNSUPPORTED",
		Message:   "action not implemented: " + req.Action,
		LatencyMS: time.Since(start).Milliseconds(),
	})
}

func sendDisconnect(host string, port int, secret, username, acctSessionID, nasIdent string) (code, message string, err error) {
	return sendRADIUS(40, host, port, secret, username, acctSessionID, nasIdent, nil)
}

func sendCoA(host string, port int, secret, username, acctSessionID, nasIdent string, extra map[string]string) (code, message string, err error) {
	return sendRADIUS(43, host, port, secret, username, acctSessionID, nasIdent, extra)
}

func sendRADIUS(pktCode byte, host string, port int, secret, username, acctSessionID, nasIdent string, extra map[string]string) (code, message string, err error) {
	buf := buildPacket(pktCode, secret, username, acctSessionID, nasIdent, extra)
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("udp", addr, 3*time.Second)
	if err != nil {
		return "COA_DIAL", "udp dial failed", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err := conn.Write(buf); err != nil {
		return "COA_WRITE", "udp write failed", err
	}
	resp := make([]byte, 4096)
	n, err := conn.Read(resp)
	if err != nil {
		return "COA_TIMEOUT", "no RADIUS ACK (NAS may apply on next interim)", err
	}
	if n < 20 {
		return "COA_SHORT", "short response", fmt.Errorf("len=%d", n)
	}
	if c, ok := mapCode(resp[0]); ok {
		if strings.HasSuffix(c, "-NAK") {
			return c, "NAS rejected " + c, fmt.Errorf("nak")
		}
		return c, replyMessage(c), nil
	}
	return fmt.Sprintf("CODE_%d", resp[0]), "unexpected RADIUS code", nil
}

func replyMessage(code string) string {
	switch code {
	case "Disconnect-ACK":
		return "session disconnected"
	case "CoA-ACK":
		return "authorization updated"
	default:
		return code
	}
}

func mapCode(b byte) (string, bool) {
	switch b {
	case 41:
		return "Disconnect-ACK", true
	case 42:
		return "Disconnect-NAK", true
	case 44:
		return "CoA-ACK", true
	case 45:
		return "CoA-NAK", true
	default:
		return "", false
	}
}

// buildPacket constructs an RFC 5176 Disconnect/CoA request with
// Message-Authenticator (attr 80). Request Authenticator is MD5 over the
// packet with a zero authenticator field plus the shared secret.
func buildPacket(pktCode byte, secret, username, acctSessionID, nasIdent string, extra map[string]string) []byte {
	attrs := make([]byte, 0, 160)
	if username != "" {
		attrs = append(attrs, encodeAttr(1, []byte(username))...)
	}
	if acctSessionID != "" {
		attrs = append(attrs, encodeAttr(44, []byte(acctSessionID))...)
	}
	if nasIdent != "" {
		attrs = append(attrs, encodeAttr(32, []byte(nasIdent))...)
	}
	if extra != nil {
		if sec := extra["Session-Timeout"]; sec != "" {
			var n uint32
			for _, r := range sec {
				if r < '0' || r > '9' {
					continue
				}
				n = n*10 + uint32(r-'0')
			}
			buf := make([]byte, 4)
			binary.BigEndian.PutUint32(buf, n)
			attrs = append(attrs, encodeAttr(27, buf)...)
		}
		if rate := extra["Mikrotik-Rate-Limit"]; rate != "" {
			attrs = append(attrs, encodeMikrotikRateLimit(rate)...)
		}
	}
	ts := make([]byte, 4)
	binary.BigEndian.PutUint32(ts, uint32(time.Now().Unix()))
	attrs = append(attrs, encodeAttr(55, ts)...)
	attrs = append(attrs, encodeAttr(80, make([]byte, 16))...)

	var idByte [1]byte
	_, _ = rand.Read(idByte[:])
	id := idByte[0]
	length := 20 + len(attrs)
	buf := make([]byte, length)
	buf[0] = pktCode
	buf[1] = id
	binary.BigEndian.PutUint16(buf[2:4], uint16(length))
	copy(buf[20:], attrs)

	mac := hmac.New(md5.New, []byte(secret))
	mac.Write(buf)
	sum := mac.Sum(nil)
	copy(buf[length-16:], sum)

	h := md5.New()
	h.Write(buf)
	h.Write([]byte(secret))
	copy(buf[4:20], h.Sum(nil))
	return buf
}

func hasAttr(pkt []byte, typ byte) bool {
	return attrValue(pkt, typ) != nil
}

func attrValue(pkt []byte, typ byte) []byte {
	if len(pkt) < 20 {
		return nil
	}
	i := 20
	for i+2 <= len(pkt) {
		t := pkt[i]
		l := int(pkt[i+1])
		if l < 2 || i+l > len(pkt) {
			return nil
		}
		if t == typ {
			return pkt[i+2 : i+l]
		}
		i += l
	}
	return nil
}

// encodeMikrotikRateLimit is Vendor-Specific (26), MikroTik vendor 14988, attribute 8 (string).
func encodeMikrotikRateLimit(rate string) []byte {
	val := []byte(rate)
	if len(val) > 247 {
		val = val[:247]
	}
	vendor := make([]byte, 4+2+len(val))
	binary.BigEndian.PutUint32(vendor[:4], 14988)
	vendor[4] = 8
	vendor[5] = byte(2 + len(val))
	copy(vendor[6:], val)
	return encodeAttr(26, vendor)
}

func encodeAttr(typ byte, val []byte) []byte {
	if len(val) > 253 {
		val = val[:253]
	}
	out := make([]byte, 2+len(val))
	out[0] = typ
	out[1] = byte(2 + len(val))
	copy(out[2:], val)
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
