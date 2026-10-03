package reports

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves finance routes.
type Handler struct{ svc *Service }

// NewHandler constructs reports Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) ListExpenses(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	items, err := h.svc.ListExpenses(r.Context(), c.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list expenses failed")
		return
	}
	if items == nil {
		items = []Expense{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) CreateExpense(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		Category    string `json:"category"`
		Title       string `json:"title"`
		AmountKobo  int64  `json:"amount_kobo"`
		ExpenseDate string `json:"expense_date"`
		Notes       string `json:"notes"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FIN_INVALID_REQUEST", "invalid json")
		return
	}
	e, err := h.svc.CreateExpense(r.Context(), c.OrgID, c.UserID, c.Role, req.Category, req.Title, req.AmountKobo, req.ExpenseDate, req.Notes)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, "FIN_INVALID_REQUEST", err.Error())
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
	if err := h.svc.VoidExpense(r.Context(), c.OrgID, id, c.Role); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "FIN_NOT_FOUND", "Expense not found")
			return
		}
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) PnL(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	pnl, err := h.svc.ComputePnL(r.Context(), c.OrgID, from, to)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "pnl failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, pnl)
}

func (h *Handler) Revenue(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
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
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "revenue failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
}
