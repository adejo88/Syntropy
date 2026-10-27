// Package accounting owns financial reporting, settlement evidence and period close.
// Commerce journals are posted by database triggers in the business transaction.
package accounting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrInvalid = errors.New("invalid financial request")
var ErrConflict = errors.New("financial evidence conflicts with an existing record")
var ErrNotFound = errors.New("financial record not found")

const Policy = "straight_line_over_service_validity_v1"

type Service struct{ pool *pgxpool.Pool }

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

type Period struct {
	From  string    `json:"from"`
	To    string    `json:"to"`
	Start time.Time `json:"-"`
	End   time.Time `json:"-"`
}

func DateRange(from, to string, now time.Time) (Period, error) {
	loc, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		return Period{}, err
	}
	if from == "" && to == "" {
		to = now.In(loc).Format("2006-01-02")
		from = now.In(loc).Format("2006-01") + "-01"
	}
	a, err := time.ParseInLocation("2006-01-02", from, loc)
	if err != nil {
		return Period{}, fmt.Errorf("%w: from must be YYYY-MM-DD", ErrInvalid)
	}
	b, err := time.ParseInLocation("2006-01-02", to, loc)
	if err != nil || b.Before(a) || b.Sub(a) > 366*24*time.Hour {
		return Period{}, fmt.Errorf("%w: use an ordered date range of at most one year", ErrInvalid)
	}
	return Period{From: from, To: to, Start: a, End: b.AddDate(0, 0, 1)}, nil
}
func effectiveDate(date string) (time.Time, error) {
	p, e := DateRange(date, date, time.Now())
	return p.Start, e
}

// Recognize is worker-only; reads never create financial records.
func (s *Service) Recognize(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT finance_recognize(now(),200)`).Scan(&n)
	return n, err
}

type Line struct {
	Account   string     `json:"account"`
	SubjectID *uuid.UUID `json:"subject_id,omitempty"`
	Debit     int64      `json:"debit_kobo"`
	Credit    int64      `json:"credit_kobo"`
}

func post(ctx context.Context, tx pgx.Tx, org uuid.UUID, key, event string, at time.Time, actor uuid.UUID, description string, metadata any, lines []Line) (uuid.UUID, error) {
	m, e := json.Marshal(metadata)
	if e != nil {
		return uuid.Nil, e
	}
	l, e := json.Marshal(lines)
	if e != nil {
		return uuid.Nil, e
	}
	var id uuid.UUID
	e = tx.QueryRow(ctx, `SELECT finance_post($1,$2,$3,'live',$4,$5,$6,$7::jsonb,$8::jsonb)`, org, key, event, at, description, actor, m, l).Scan(&id)
	return id, e
}
func requiredText(s string, min, max int) bool {
	n := len(strings.TrimSpace(s))
	return n >= min && n <= max
}
