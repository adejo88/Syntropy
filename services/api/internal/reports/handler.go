package reports

import (
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/salanium/syntropy/services/api/internal/accounting"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves finance routes.
type Handler struct{ svc *Service }

// NewHandler constructs reports Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) ListExpenses(w http.ResponseWriter, r *http.Request) {
	c, ok := financeReader(w, r)
	if !ok {
		return
	}
	period, err := accounting.DateRange(r.URL.Query().Get("from"), r.URL.Query().Get("to"), time.Now())
	if err != nil {
		writeFinanceError(w, err)
		return
	}
	if r.URL.Query().Get("from") == "" && r.URL.Query().Get("to") == "" {
		period = accounting.Period{}
	}
	items, err := h.svc.ListExpenses(r.Context(), c.OrgID, period)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list expenses failed")
		return
	}
	if items == nil {
		items = []Expense{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "limit": 500})
}

func (h *Handler) CreateExpense(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		Category          string `json:"category"`
		Title             string `json:"title"`
		AmountKobo        int64  `json:"amount_kobo"`
		ExpenseDate       string `json:"expense_date"`
		Notes             string `json:"notes"`
		EvidenceReference string `json:"evidence_reference"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FIN_INVALID_REQUEST", "invalid json")
		return
	}
	e, err := h.svc.CreateExpense(r.Context(), c.OrgID, c.UserID, c.Role, req.Category, req.Title, req.AmountKobo, req.ExpenseDate, req.Notes, ExpenseEvidence{Key: r.Header.Get("Idempotency-Key"), Reference: req.EvidenceReference})
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
			return
		}
		writeFinanceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, e)
}

func (h *Handler) VoidExpense(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "expenseId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FIN_INVALID_REQUEST", "invalid id")
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if httpx.DecodeJSON(r, &input) != nil {
		httpx.WriteError(w, 400, "FIN_INVALID_REQUEST", "A reversal reason is required")
		return
	}
	if err := h.svc.VoidExpense(r.Context(), c.OrgID, id, c.UserID, c.Role, input.Reason); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "FIN_NOT_FOUND", "Expense not found")
			return
		}
		writeFinanceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) PnL(w http.ResponseWriter, r *http.Request) {
	c, ok := financeReader(w, r)
	if !ok {
		return
	}
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	pnl, err := h.svc.ComputePnL(r.Context(), c.OrgID, from, to)
	if err != nil {
		writeFinanceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, pnl)
}

func (h *Handler) Revenue(w http.ResponseWriter, r *http.Request) {
	c, ok := financeReader(w, r)
	if !ok {
		return
	}
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	groupBy := r.URL.Query().Get("group_by")
	if groupBy == "" {
		groupBy = "day"
	}
	tz := r.URL.Query().Get("tz")
	lagos := false
	if tz != "" {
		if tz != "Africa/Lagos" {
			httpx.WriteError(w, http.StatusBadRequest, "FIN_INVALID_REQUEST", "tz must be Africa/Lagos")
			return
		}
		lagos = true
	}
	rep, err := h.svc.RevenueGrouped(r.Context(), c.OrgID, from, to, groupBy, lagos)
	if err != nil {
		writeFinanceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

func financeReader(w http.ResponseWriter, r *http.Request) (*auth.Claims, bool) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return nil, false
	}
	if !auth.CanWriteOrg(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return nil, false
	}
	return c, true
}

func writeFinanceError(w http.ResponseWriter, err error) {
	code, message := 500, "Financial operation failed"
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, ErrForbidden):
		code, message = 403, "Insufficient role"
	case errors.Is(err, ErrInvalidInput) || errors.Is(err, accounting.ErrInvalid):
		code, message = 400, err.Error()
	case errors.Is(err, accounting.ErrConflict):
		code, message = 409, err.Error()
	case errors.As(err, &pg) && (pg.Code == "23514" || pg.Code == "23505"):
		code, message = 409, "Financial invariant or closed-period conflict"
	}
	httpx.WriteError(w, code, "FIN_ERROR", message)
}
