package customeraccounts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, _ := customeraccess.From(r.Context())
	var phone string
	var created time.Time
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT phone,created_at FROM customer_accounts WHERE org_id=$1 AND id=$2`, p.OrgID, p.AccountID).Scan(&phone, &created); err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"id": p.AccountID, "phone": phone, "phone_verified": false, "created_at": created})
}

type cursor struct {
	Created time.Time `json:"created"`
	ID      uuid.UUID `json:"id"`
}

func page(r *http.Request) (int, cursor, error) {
	n := 20
	var c cursor
	if s := r.URL.Query().Get("limit"); s != "" {
		var err error
		n, err = strconv.Atoi(s)
		if err != nil || n < 1 || n > 100 {
			return 0, c, errConflict
		}
	}
	if s := r.URL.Query().Get("cursor"); s != "" {
		b, e := base64.RawURLEncoding.DecodeString(s)
		if e != nil || json.Unmarshal(b, &c) != nil || c.ID == uuid.Nil || c.Created.IsZero() {
			return 0, c, errConflict
		}
	}
	if c.Created.IsZero() {
		c.Created = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
		c.ID = uuid.MustParse("ffffffff-ffff-ffff-ffff-ffffffffffff")
	}
	return n, c, nil
}
func nextCursor(c cursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

type entitlement struct {
	ID          uuid.UUID  `json:"id"`
	RouterSlug  *string    `json:"router_slug"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	ServiceType string     `json:"service_type"`
	Starts      time.Time  `json:"starts_at"`
	Expires     time.Time  `json:"expires_at"`
	Used        int64      `json:"bytes_used"`
	Limit       *int64     `json:"bytes_limit"`
	UsageAt     *time.Time `json:"usage_updated_at"`
	Created     time.Time  `json:"created_at"`
}

func (h *Handler) entitlements(w http.ResponseWriter, r *http.Request) {
	p, _ := customeraccess.From(r.Context())
	n, c, err := page(r)
	if err != nil {
		writeError(w, err)
		return
	}
	// bytes_used already includes closed + live sessions from acctsync. Never add
	// the live counters again; show observation age rather than pretending realtime.
	rows, err := h.svc.pool.Query(r.Context(), `SELECT e.id,r.portal_slug,COALESCE(e.package_snapshot->>'name','Data plan'),e.status,e.service_type,e.starts_at,e.expires_at,e.bytes_used,e.bytes_limit,
 (SELECT max(ra.acctupdatetime) FROM radacct ra WHERE ra.username=e.radius_username),e.created_at
 FROM entitlements e LEFT JOIN routers r ON r.id=e.router_id WHERE e.org_id=$1 AND e.customer_account_id=$2 AND (e.created_at,e.id)<($3,$4) ORDER BY e.created_at DESC,e.id DESC LIMIT $5`, p.OrgID, p.AccountID, c.Created, c.ID, n+1)
	if err != nil {
		writeError(w, err)
		return
	}
	defer rows.Close()
	items := []entitlement{}
	for rows.Next() {
		var e entitlement
		if err = rows.Scan(&e.ID, &e.RouterSlug, &e.Name, &e.Status, &e.ServiceType, &e.Starts, &e.Expires, &e.Used, &e.Limit, &e.UsageAt, &e.Created); err != nil {
			writeError(w, err)
			return
		}
		items = append(items, e)
	}
	if err = rows.Err(); err != nil {
		writeError(w, err)
		return
	}
	next := ""
	if len(items) > n {
		items = items[:n]
		last := items[n-1]
		next = nextCursor(cursor{last.Created, last.ID})
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": items, "next_cursor": next})
}
func (h *Handler) orders(w http.ResponseWriter, r *http.Request) {
	p, _ := customeraccess.From(r.Context())
	n, c, err := page(r)
	if err != nil {
		writeError(w, err)
		return
	}
	rows, err := h.svc.pool.Query(r.Context(), `SELECT id,status,amount_kobo,currency,COALESCE(package_snapshot->>'name','Data plan'),fulfillment,created_at FROM payment_intents WHERE org_id=$1 AND customer_account_id=$2 AND (created_at,id)<($3,$4) ORDER BY created_at DESC,id DESC LIMIT $5`, p.OrgID, p.AccountID, c.Created, c.ID, n+1)
	if err != nil {
		writeError(w, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	cursors := []cursor{}
	for rows.Next() {
		var id uuid.UUID
		var status, currency, name, fulfillment string
		var amount int64
		var created time.Time
		if err = rows.Scan(&id, &status, &amount, &currency, &name, &fulfillment, &created); err != nil {
			writeError(w, err)
			return
		}
		items = append(items, map[string]any{"id": id, "status": status, "amount_kobo": amount, "currency": currency, "name": name, "fulfillment": fulfillment, "created_at": created})
		cursors = append(cursors, cursor{created, id})
	}
	if err = rows.Err(); err != nil {
		writeError(w, err)
		return
	}
	next := ""
	if len(items) > n {
		items = items[:n]
		next = nextCursor(cursors[n-1])
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": items, "next_cursor": next})
}
func (h *Handler) connect(w http.ResponseWriter, r *http.Request) {
	p, _ := customeraccess.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "entitlementId"))
	if err != nil {
		writeError(w, pgx.ErrNoRows)
		return
	}
	var in struct {
		MAC string `json:"mac_address"`
	}
	if err = decode(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	if in.MAC != "" {
		mac, e := net.ParseMAC(in.MAC)
		if e != nil || len(mac) != 6 {
			writeError(w, errConflict)
			return
		}
		in.MAC = mac.String()
	}
	if err = h.svc.limit(r.Context(), p.OrgID, "customer-connect:"+p.AccountID.String(), 60); err != nil {
		writeError(w, err)
		return
	}
	_, routerID, _, err := h.svc.router(r.Context(), chi.URLParam(r, "routerSlug"))
	if err != nil {
		writeError(w, err)
		return
	}
	r = r.WithContext(auth.WithResolvedOrg(r.Context(), p.OrgID))
	tx, err := h.svc.pool.Begin(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var username string
	err = tx.QueryRow(r.Context(), `SELECT sb.radius_username FROM entitlements e JOIN session_bindings sb ON sb.entitlement_id=e.id
 WHERE e.id=$1 AND e.org_id=$2 AND e.customer_account_id=$3 AND e.router_id=$4 AND e.service_type='hotspot' AND e.status IN ('active','grace') AND e.starts_at<=now() AND e.expires_at>now() AND (e.bytes_limit IS NULL OR e.bytes_limit=0 OR e.bytes_used<e.bytes_limit) FOR UPDATE OF e`, id, p.OrgID, p.AccountID, routerID).Scan(&username)
	if err != nil {
		writeError(w, err)
		return
	}
	var pw string
	if err = tx.QueryRow(r.Context(), `SELECT value FROM radcheck WHERE username=$1 AND attribute='Cleartext-Password'`, username).Scan(&pw); err != nil {
		writeError(w, err)
		return
	}
	if in.MAC != "" {
		_, err = tx.Exec(r.Context(), `UPDATE session_bindings SET mac_address=$2::macaddr,updated_at=now() WHERE entitlement_id=$1`, id, in.MAC)
		if err != nil {
			writeError(w, err)
			return
		}
	}
	if err = event(r.Context(), tx, p, "connect"); err != nil {
		writeError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"entitlement_id": id, "hotspot_login": map[string]string{"username": username, "password": pw}})
}
func (h *Handler) sessions(w http.ResponseWriter, r *http.Request) {
	p, _ := customeraccess.From(r.Context())
	rows, err := h.svc.pool.Query(r.Context(), `SELECT id,device_label,created_at,last_seen_at FROM customer_account_sessions WHERE org_id=$1 AND account_id=$2 AND revoked_at IS NULL AND expires_at>now() AND last_seen_at>now()-interval '7 days' ORDER BY created_at DESC`, p.OrgID, p.AccountID)
	if err != nil {
		writeError(w, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id uuid.UUID
		var label string
		var created, last time.Time
		if err = rows.Scan(&id, &label, &created, &last); err != nil {
			writeError(w, err)
			return
		}
		items = append(items, map[string]any{"id": id, "device_label": label, "created_at": created, "last_seen_at": last, "current": id == p.SessionID})
	}
	if err = rows.Err(); err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": items})
}

// NewClaim is called inside the checkout transaction only for newly issued guest
// orders. Existing restore/handoff tokens are never promoted to account proof.
func NewClaim(ctx context.Context, tx pgx.Tx, org, intent uuid.UUID) (string, error) {
	raw, err := token()
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `INSERT INTO customer_claims(intent_id,org_id,token_hash,expires_at) VALUES($1,$2,$3,now()+interval '24 hours')`, intent, org, digest(raw))
	return raw, err
}
func (h *Handler) claim(w http.ResponseWriter, r *http.Request) {
	p, _ := customeraccess.From(r.Context())
	var in struct {
		Token string `json:"claim_token"`
	}
	if err := decode(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	if err := h.svc.limit(r.Context(), p.OrgID, "customer-claim:"+p.AccountID.String(), 20); err != nil {
		writeError(w, err)
		return
	}
	if err := h.svc.claim(r.Context(), p, in.Token); err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
}
func (s *Service) claim(ctx context.Context, p customeraccess.Principal, raw string) error {
	if len(raw) != 43 {
		return customeraccess.ErrDenied
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var intent uuid.UUID
	var claimed *uuid.UUID
	// Lock order before claim/grants, matching fulfillment. This closes the race
	// where a late webhook could otherwise create an unowned grant after a claim.
	err = tx.QueryRow(ctx, `SELECT pi.id,c.consumed_by FROM payment_intents pi JOIN customer_claims c ON c.intent_id=pi.id AND c.org_id=pi.org_id
 WHERE c.token_hash=$1 AND c.org_id=$2 AND c.expires_at>now() AND pi.fulfillment='session' FOR UPDATE OF pi,c`, digest(raw), p.OrgID).Scan(&intent, &claimed)
	if err != nil {
		return customeraccess.ErrDenied
	}
	if claimed != nil {
		if *claimed == p.AccountID {
			return tx.Commit(ctx)
		}
		return customeraccess.ErrDenied
	}
	var owner *uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT customer_account_id FROM payment_intents WHERE id=$1`, intent).Scan(&owner); err != nil {
		return err
	}
	if owner != nil && *owner != p.AccountID {
		return customeraccess.ErrDenied
	}
	_, err = tx.Exec(ctx, `UPDATE payment_intents SET customer_account_id=$2 WHERE id=$1`, intent, p.AccountID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE entitlements SET customer_account_id=$2,restore_token_hash=NULL,handoff_token_hash=NULL WHERE payment_intent_id=$1`, intent, p.AccountID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE customer_claims SET consumed_by=$2,consumed_at=now() WHERE intent_id=$1`, intent, p.AccountID)
	if err != nil {
		return err
	}
	if err = RecordAction(customeraccess.WithPrincipal(ctx, p), tx, "claim", "payment_intent", intent); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Export is a streaming JSON document with database cursors, never a silent
// 200-row truncation. It deliberately excludes passwords, tokens and RADIUS keys.
func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	p, _ := customeraccess.From(r.Context())
	if err := h.svc.limit(r.Context(), p.OrgID, "customer-export:"+p.AccountID.String(), 3); err != nil {
		writeError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	var fresh bool
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT authenticated_at>now()-interval '5 minutes' FROM customer_account_sessions WHERE id=$1`, p.SessionID).Scan(&fresh); err != nil || !fresh {
		writeError(w, errReauth)
		return
	}
	tx, err := h.svc.pool.BeginTx(r.Context(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		writeError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if err = event(r.Context(), tx, p, "export"); err != nil {
		writeError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	tx, err = h.svc.pool.BeginTx(r.Context(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		writeError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	// Bounded statement duration; stream rows without holding the audit chain lock.
	if _, err = tx.Exec(r.Context(), `SET LOCAL statement_timeout='30s'`); err != nil {
		writeError(w, err)
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT jsonb_build_object('type','account','id',id,'phone',phone,'created_at',created_at) FROM customer_accounts WHERE org_id=$1 AND id=$2
 UNION ALL SELECT jsonb_build_object('type','order','id',id,'amount_kobo',amount_kobo,'currency',currency,'status',status,'created_at',created_at) FROM payment_intents WHERE org_id=$1 AND customer_account_id=$2
 UNION ALL SELECT jsonb_build_object('type','entitlement','id',id,'status',status,'starts_at',starts_at,'expires_at',expires_at,'bytes_used',bytes_used,'bytes_limit',bytes_limit) FROM entitlements WHERE org_id=$1 AND customer_account_id=$2`, p.OrgID, p.AccountID)
	if err != nil {
		writeError(w, err)
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", `attachment; filename="customer-account.ndjson"`)
	for rows.Next() {
		var raw json.RawMessage
		if rows.Scan(&raw) != nil {
			return
		}
		if json.NewEncoder(w).Encode(raw) != nil {
			return
		}
	}
	if rows.Err() != nil {
		return
	}
	rows.Close()
	if err = tx.Commit(r.Context()); err == nil {
		_ = json.NewEncoder(w).Encode(map[string]bool{"export_complete": true})
	}
}
