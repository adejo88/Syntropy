package accounting

import (
	"encoding/csv"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

type Handler struct{ svc *Service }

func NewHandler(s *Service) *Handler { return &Handler{svc: s} }
func principal(w http.ResponseWriter, r *http.Request, write bool) (*auth.Claims, bool) {
	c, ok := middleware.Principal(r.Context())
	if !ok || c.Typ != "member" {
		httpx.WriteError(w, 401, "AUTH_UNAUTHORIZED", "Member authentication required")
		return nil, false
	}
	if write && !auth.CanWriteOrg(c.Role) {
		httpx.WriteError(w, 403, "AUTH_FORBIDDEN", "Owner or admin approval required")
		return nil, false
	}
	return c, true
}
func fail(w http.ResponseWriter, e error) {
	code := http.StatusInternalServerError
	message := "Financial operation failed"
	var pg *pgconn.PgError
	switch {
	case errors.Is(e, ErrInvalid):
		code = 400
		message = e.Error()
	case errors.Is(e, ErrConflict):
		code = 409
		message = e.Error()
	case errors.Is(e, ErrNotFound):
		code = 404
		message = e.Error()
	case errors.As(e, &pg) && (pg.Code == "23505" || pg.Code == "23514"):
		code = 409
		message = "Financial invariant or closed-period conflict; review the source evidence"
	}
	httpx.WriteError(w, code, "FINANCE_ERROR", message)
}
func period(w http.ResponseWriter, r *http.Request) (Period, bool) {
	p, e := DateRange(r.URL.Query().Get("from"), r.URL.Query().Get("to"), time.Now())
	if e != nil {
		fail(w, e)
		return p, false
	}
	return p, true
}
func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	c, ok := principal(w, r, false)
	if !ok {
		return
	}
	p, ok := period(w, r)
	if !ok {
		return
	}
	rep, e := h.svc.Report(r.Context(), c.OrgID, p)
	if e != nil {
		fail(w, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, 200, rep)
}
func (h *Handler) Journal(w http.ResponseWriter, r *http.Request) {
	c, ok := principal(w, r, false)
	if !ok {
		return
	}
	p, ok := period(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	rep, e := h.svc.Journals(r.Context(), c.OrgID, p, q.Get("account"), q.Get("subject_id"), q.Get("cursor"), limit)
	if e != nil {
		fail(w, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, 200, rep)
}
func (h *Handler) Exceptions(w http.ResponseWriter, r *http.Request) {
	c, ok := principal(w, r, false)
	if !ok {
		return
	}
	rows, e := h.svc.Exceptions(r.Context(), c.OrgID)
	if e != nil {
		fail(w, e)
		return
	}
	truncated := len(rows) > 1000
	if truncated {
		rows = rows[:1000]
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": rows, "truncated": truncated, "generated_at": time.Now().UTC()})
}
func (h *Handler) Receipts(w http.ResponseWriter, r *http.Request) {
	c, ok := principal(w, r, false)
	if !ok {
		return
	}
	p, ok := period(w, r)
	if !ok {
		return
	}
	rows, e := h.svc.Receipts(r.Context(), c.OrgID, p)
	if e != nil {
		fail(w, e)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": rows, "limit": 500})
}
func (h *Handler) Settlements(w http.ResponseWriter, r *http.Request) {
	c, ok := principal(w, r, false)
	if !ok {
		return
	}
	p, ok := period(w, r)
	if !ok {
		return
	}
	rows, e := h.svc.Settlements(r.Context(), c.OrgID, p)
	if e != nil {
		fail(w, e)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": rows, "limit": 500})
}
func (h *Handler) RecordSettlement(w http.ResponseWriter, r *http.Request) {
	c, ok := principal(w, r, true)
	if !ok {
		return
	}
	var in SettlementInput
	if httpx.DecodeJSON(r, &in) != nil {
		fail(w, ErrInvalid)
		return
	}
	id, e := h.svc.RecordSettlement(r.Context(), c.OrgID, c.UserID, in)
	if e != nil {
		fail(w, e)
		return
	}
	httpx.WriteJSON(w, 201, map[string]any{"id": id})
}
func (h *Handler) MatchBank(w http.ResponseWriter, r *http.Request) {
	c, ok := principal(w, r, true)
	if !ok {
		return
	}
	var in BankMatchInput
	if httpx.DecodeJSON(r, &in) != nil {
		fail(w, ErrInvalid)
		return
	}
	id, e := h.svc.MatchBank(r.Context(), c.OrgID, c.UserID, in)
	if e != nil {
		fail(w, e)
		return
	}
	httpx.WriteJSON(w, 201, map[string]any{"id": id})
}
func (h *Handler) ClosePeriod(w http.ResponseWriter, r *http.Request) {
	c, ok := principal(w, r, true)
	if !ok {
		return
	}
	var in struct {
		Through string `json:"through_date"`
		Reason  string `json:"reason"`
	}
	if httpx.DecodeJSON(r, &in) != nil {
		fail(w, ErrInvalid)
		return
	}
	if e := h.svc.ClosePeriod(r.Context(), c.OrgID, c.UserID, in.Through, in.Reason); e != nil {
		fail(w, e)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"closed_through": in.Through})
}

// CSV cells originating in user input are formula-neutralized.
func csvCell(s string) string {
	if strings.ContainsAny(strings.TrimLeft(s, " \t\r\n")[:min(1, len(strings.TrimLeft(s, " \t\r\n")))], "=+-@") {
		return "'" + s
	}
	return s
}
func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	c, ok := principal(w, r, false)
	if !ok {
		return
	}
	p, ok := period(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	// Buffer the full snapshot before headers so an error cannot masquerade as a complete file.
	journals, e := h.svc.ExportJournals(r.Context(), c.OrgID, p, q.Get("account"), q.Get("subject_id"))
	if e != nil {
		fail(w, e)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="syntropy-journal.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	out := csv.NewWriter(w)
	defer out.Flush()
	_ = out.Write([]string{"journal_id", "source_key", "event", "effective_at", "recorded_at", "environment", "currency", "account", "subject_id", "debit_kobo", "credit_kobo", "description"})
	for _, j := range journals {
		for _, l := range j.Lines {
			subject := ""
			if l.SubjectID != nil {
				subject = l.SubjectID.String()
			}
			_ = out.Write([]string{j.ID.String(), csvCell(j.SourceKey), csvCell(j.Event), j.Effective.Format(time.RFC3339Nano), j.Recorded.Format(time.RFC3339Nano), j.Environment, "NGN", l.Account, subject, strconv.FormatInt(l.Debit, 10), strconv.FormatInt(l.Credit, 10), csvCell(j.Description)})
		}
	}
}

func (h *Handler) PayExpense(w http.ResponseWriter, r *http.Request) {
	c, ok := principal(w, r, true)
	if !ok {
		return
	}
	var in ExpensePaymentInput
	if httpx.DecodeJSON(r, &in) != nil {
		fail(w, ErrInvalid)
		return
	}
	if in.Key == "" {
		in.Key = r.Header.Get("Idempotency-Key")
	}
	id, e := h.svc.PayExpense(r.Context(), c.OrgID, c.UserID, in)
	if e != nil {
		fail(w, e)
		return
	}
	httpx.WriteJSON(w, 201, map[string]any{"id": id})
}
