package customeraccounts

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// AdminChange requires an operator owner/admin. A support evidence reference
// identifies an independently reviewed case; a phone/MAC/payment reference alone
// is not proof of ownership. The token is displayed once for offline handover.
func (h *Handler) AdminChange(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok || !auth.CanManageMembers(c.Role) {
		httpx.WriteError(w, 403, "AUTH_FORBIDDEN", "Owner or admin role required")
		return
	}
	var in struct {
		Action       string `json:"action"`
		Evidence     string `json:"evidence_reference"`
		Registration bool   `json:"registration_enabled"`
		Purchases    bool   `json:"purchases_enabled"`
	}
	if err := decode(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	tx, err := h.svc.pool.Begin(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var id uuid.UUID
	raw := ""
	if chi.URLParam(r, "accountId") == "" {
		in.Action = "settings"
		_, err = tx.Exec(r.Context(), `INSERT INTO customer_account_settings(org_id,registration_enabled,purchases_enabled) VALUES($1,$2,$3) ON CONFLICT(org_id) DO UPDATE SET registration_enabled=$2,purchases_enabled=$3`, c.OrgID, in.Registration, in.Purchases)
	} else {
		id, err = uuid.Parse(chi.URLParam(r, "accountId"))
		if err != nil {
			writeError(w, errConflict)
			return
		}
		var status string
		err = tx.QueryRow(r.Context(), `SELECT status FROM customer_accounts WHERE id=$1 AND org_id=$2 FOR UPDATE`, id, c.OrgID).Scan(&status)
		if err != nil {
			writeError(w, err)
			return
		}
		if status == "closed" {
			writeError(w, errConflict)
			return
		}
		in.Evidence = strings.TrimSpace(in.Evidence)
		if len(in.Evidence) < 10 || len(in.Evidence) > 500 {
			httpx.WriteError(w, 400, "EVIDENCE_REQUIRED", "Provide the support case reference and independent ownership evidence reviewed")
			return
		}
		switch in.Action {
		case "block":
			_, err = tx.Exec(r.Context(), `UPDATE customer_accounts SET status='blocked',updated_at=now() WHERE id=$1`, id)
		case "unblock":
			_, err = tx.Exec(r.Context(), `UPDATE customer_accounts SET status='active',updated_at=now() WHERE id=$1`, id)
		case "recovery":
			if status != "active" {
				writeError(w, errConflict)
				return
			}
			raw, err = token()
			if err == nil {
				_, err = tx.Exec(r.Context(), `UPDATE customer_account_recoveries SET consumed_at=now() WHERE account_id=$1 AND consumed_at IS NULL`, id)
			}
			if err == nil {
				_, err = tx.Exec(r.Context(), `INSERT INTO customer_account_recoveries(org_id,account_id,token_hash,approved_by,evidence_reference,expires_at) VALUES($1,$2,$3,$4,$5,now()+interval '15 minutes')`, c.OrgID, id, digest(raw), c.UserID, in.Evidence)
			}
		default:
			writeError(w, errConflict)
			return
		}
		if err == nil && in.Action == "block" {
			_, err = tx.Exec(r.Context(), `UPDATE customer_account_recoveries SET consumed_at=now() WHERE account_id=$1 AND consumed_at IS NULL`, id)
		}
		if err == nil && in.Action != "unblock" {
			_, err = tx.Exec(r.Context(), `UPDATE customer_account_sessions SET revoked_at=now() WHERE account_id=$1 AND revoked_at IS NULL`, id)
		}
	}
	if err != nil {
		writeError(w, err)
		return
	}
	err = auditlog.Record(r.Context(), tx, auditlog.Event{OrgID: &c.OrgID, ActorUserID: &c.UserID, ActorType: auditlog.ActorUser, Action: "customer_account.support_" + in.Action, EntityType: "customer_account", EntityID: uuidPointer(id), Metadata: map[string]any{"evidence_reference": in.Evidence, "registration_enabled": in.Registration, "purchases_enabled": in.Purchases}})
	if err != nil {
		writeError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	noStore(w)
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "recovery_token": raw})
}
func uuidPointer(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}
func (h *Handler) completeRecovery(w http.ResponseWriter, r *http.Request) {
	if _, ok := customeraccess.From(r.Context()); ok {
		writeError(w, errConflict)
		return
	}
	c, err := r.Cookie(challengeCookie)
	if err != nil || !h.validMutation(r, c.Value) {
		httpx.WriteError(w, 403, "CUSTOMER_CSRF", "Refresh this page before trying again")
		return
	}
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err = decode(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	org, _, _, err := h.svc.router(r.Context(), chi.URLParam(r, "routerSlug"))
	if err != nil {
		writeError(w, err)
		return
	}
	r = r.WithContext(auth.WithResolvedOrg(r.Context(), org))
	if len(in.Token) != 43 {
		writeError(w, errCredentials)
		return
	}
	if err = h.svc.limit(r.Context(), org, "customer-recovery", 100); err != nil {
		writeError(w, err)
		return
	}
	if err = h.svc.acquire(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	defer h.svc.release()
	encoded, err := hashPassword(in.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	tx, err := h.svc.pool.Begin(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var account, id uuid.UUID
	err = tx.QueryRow(r.Context(), `SELECT a.id,r.id FROM customer_accounts a JOIN customer_account_recoveries r ON r.account_id=a.id AND r.org_id=a.org_id WHERE a.org_id=$1 AND a.status='active' AND r.token_hash=$2 AND r.consumed_at IS NULL AND r.expires_at>now() FOR UPDATE OF a,r`, org, digest(in.Token)).Scan(&account, &id)
	if err != nil {
		writeError(w, errCredentials)
		return
	}
	_, err = tx.Exec(r.Context(), `UPDATE customer_accounts SET password_hash=$2,updated_at=now() WHERE id=$1`, account, encoded)
	if err == nil {
		_, err = tx.Exec(r.Context(), `UPDATE customer_account_sessions SET revoked_at=now() WHERE account_id=$1 AND revoked_at IS NULL`, account)
	}
	if err == nil {
		_, err = tx.Exec(r.Context(), `UPDATE customer_account_recoveries SET consumed_at=now() WHERE account_id=$1 AND consumed_at IS NULL`, account)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	if err = event(r.Context(), tx, customeraccess.Principal{OrgID: org, AccountID: account}, "recovery_complete"); err != nil {
		writeError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	cookie(w, challengeCookie, "", -1)
	httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
}

// AdminLookup finds an account only inside the operator's organization. Finding
// an identifier is not ownership proof and cannot authorize a password reset.
func (h *Handler) AdminLookup(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok || !auth.CanManageMembers(c.Role) {
		httpx.WriteError(w, 403, "AUTH_FORBIDDEN", "Owner or admin role required")
		return
	}
	phone := normalizePhone(r.URL.Query().Get("phone"))
	if phone == "" {
		httpx.WriteError(w, 400, "PHONE_REQUIRED", "Enter a valid Nigerian phone number")
		return
	}
	var id uuid.UUID
	var status string
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT id,status FROM customer_accounts WHERE org_id=$1 AND phone=$2`, c.OrgID, phone).Scan(&id, &status); err != nil {
		writeError(w, err)
		return
	}
	auditlog.RecordStandalone(r.Context(), h.svc.pool, auditlog.Event{OrgID: &c.OrgID, ActorUserID: &c.UserID, ActorType: auditlog.ActorUser, Action: "customer_account.support_lookup", EntityType: "customer_account", EntityID: &id})
	noStore(w)
	httpx.WriteJSON(w, 200, map[string]any{"id": id, "phone": phone, "status": status})
}
