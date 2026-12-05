package support

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

var (
	ErrNotFound     = errors.New("support case not found")
	ErrInvalidInput = errors.New("invalid support request")
	ErrConflict     = errors.New("support action conflict")
	ErrForbidden    = errors.New("support action forbidden")
)

type Case struct {
	ID               uuid.UUID  `json:"id"`
	OrgID            uuid.UUID  `json:"org_id"`
	VoucherID        *uuid.UUID `json:"voucher_id,omitempty"`
	EntitlementID    *uuid.UUID `json:"entitlement_id,omitempty"`
	PaymentIntentID  *uuid.UUID `json:"payment_intent_id,omitempty"`
	Complaint        string     `json:"complaint"`
	Details          string     `json:"details"`
	Status           string     `json:"status"`
	Severity         string     `json:"severity"`
	OwnerUserID      *uuid.UUID `json:"owner_user_id,omitempty"`
	ReportedAt       time.Time  `json:"reported_at"`
	CustomerTimezone string     `json:"customer_timezone"`
	CreatedBy        *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	ResolvedAt       *time.Time `json:"resolved_at,omitempty"`
	Resolution       *string    `json:"resolution,omitempty"`
}

type CaseEvent struct {
	ID          uuid.UUID       `json:"id"`
	CaseID      uuid.UUID       `json:"case_id"`
	EventType   string          `json:"event_type"`
	Reason      string          `json:"reason"`
	Metadata    json.RawMessage `json:"metadata"`
	ActorUserID *uuid.UUID      `json:"actor_user_id,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

type EntitlementEvidence struct {
	ID          uuid.UUID `json:"id"`
	Status      string    `json:"status"`
	Source      string    `json:"source"`
	StartsAt    time.Time `json:"starts_at"`
	ExpiresAt   time.Time `json:"expires_at"`
	BytesUsed   int64     `json:"bytes_used"`
	BytesClosed int64     `json:"bytes_closed"`
	BytesLimit  *int64    `json:"bytes_limit,omitempty"`
}

type SessionEvidence struct {
	AcctUniqueID   string     `json:"acct_unique_id"`
	AcctSessionID  string     `json:"acct_session_id"`
	EntitlementID  uuid.UUID  `json:"entitlement_id"`
	StartTime      *time.Time `json:"start_time,omitempty"`
	UpdateTime     *time.Time `json:"update_time,omitempty"`
	StopTime       *time.Time `json:"stop_time,omitempty"`
	InputOctets    int64      `json:"input_octets"`
	OutputOctets   int64      `json:"output_octets"`
	TerminateCause *string    `json:"terminate_cause,omitempty"`
	Online         bool       `json:"online"`
}

type PaymentEvidence struct {
	ID                uuid.UUID  `json:"id"`
	Status            string     `json:"status"`
	Provider          string     `json:"provider"`
	ProviderReference string     `json:"provider_reference,omitempty"`
	AmountKobo        int64      `json:"amount_kobo"`
	Currency          string     `json:"currency"`
	PaidAt            *time.Time `json:"paid_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

type AuthorizationEvidence struct {
	EntitlementID uuid.UUID `json:"entitlement_id"`
	Reply         string    `json:"reply"`
	AuthDate      time.Time `json:"auth_date"`
}

type OutboxEvidence struct {
	ID            uuid.UUID  `json:"id"`
	AggregateID   uuid.UUID  `json:"aggregate_id"`
	EventType     string     `json:"event_type"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	FailureClass  string     `json:"failure_class,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	ProcessedAt   *time.Time `json:"processed_at,omitempty"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
}

type Timeline struct {
	Case           Case                    `json:"case"`
	Voucher        map[string]any          `json:"voucher,omitempty"`
	Payments       []PaymentEvidence       `json:"payments"`
	Entitlements   []EntitlementEvidence   `json:"entitlements"`
	Authorizations []AuthorizationEvidence `json:"authorizations"`
	Sessions       []SessionEvidence       `json:"sessions"`
	Reservations   []ReservationEvidence   `json:"reservations"`
	Outbox         []OutboxEvidence        `json:"outbox"`
	Approvals      []ApprovalEvidence      `json:"approvals"`
	Refunds        []RefundEvidence        `json:"refunds"`
	Recommended    []RecommendedAction     `json:"recommended"`
	Events         []CaseEvent             `json:"events"`
	Statement      CustomerStatement       `json:"statement"`
	Policy         map[string]any          `json:"policy,omitempty"`
}

// CustomerStatement is the customer-safe close of a case. It never includes
// full voucher codes, passwords, restore tokens, or RADIUS secrets.
type CustomerStatement struct {
	CaseID              string     `json:"case_id"`
	PlanStatus          string     `json:"plan_status"`
	BytesUsed           int64      `json:"bytes_used"`
	BytesLimit          *int64     `json:"bytes_limit,omitempty"`
	SessionStart        *time.Time `json:"session_start,omitempty"`
	SessionEnd          *time.Time `json:"session_end,omitempty"`
	SessionEndConfirmed bool       `json:"session_end_confirmed"`
	LastAccountingAt    *time.Time `json:"last_accounting_at,omitempty"`
	UploadBytes         int64      `json:"upload_bytes"`
	DownloadBytes       int64      `json:"download_bytes"`
	TotalBytes          int64      `json:"total_bytes"`
	Adjustments         int        `json:"adjustments"`
	VoucherHint         string     `json:"voucher_hint,omitempty"`
	RedeemBy            *time.Time `json:"redeem_by,omitempty"`
	AccessExpiresAt     *time.Time `json:"access_expires_at,omitempty"`
	RedeemByEnforced    bool       `json:"redeem_by_enforced"`
}

type ReservationEvidence struct {
	ID            uuid.UUID `json:"id"`
	EntitlementID uuid.UUID `json:"entitlement_id"`
	Status        string    `json:"status"`
	DeviceHint    string    `json:"device_hint"`
	AcctUniqueID  string    `json:"acct_unique_id,omitempty"`
	LastSeenAt    time.Time `json:"last_seen_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	ReleaseReason *string   `json:"release_reason,omitempty"`
}

type Service struct {
	pool       *pgxpool.Pool
	freshAfter time.Duration
	staleAfter time.Duration
	portalBase string
	vouchers   voucherMinter
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, freshAfter: 150 * time.Second, staleAfter: 240 * time.Second}
}

func (s *Service) WithAccountingWindows(fresh, stale time.Duration) *Service {
	if fresh > 0 {
		s.freshAfter = fresh
	}
	if stale > 0 {
		s.staleAfter = stale
	}
	return s
}

func (s *Service) WithPortalBase(base string) *Service {
	s.portalBase = strings.TrimRight(strings.TrimSpace(base), "/")
	return s
}

func (s *Service) freshSQL() string {
	d := s.freshAfter
	if d <= 0 {
		d = 150 * time.Second
	}
	return fmt.Sprintf("make_interval(secs => %d)", int(d.Seconds()))
}

func canRead(role auth.Role) bool {
	return role == auth.RoleOwner || role == auth.RoleAdmin || role == auth.RoleCashier || role == auth.RoleViewer
}

func (s *Service) CreateCase(ctx context.Context, orgID, actor uuid.UUID, role auth.Role, c Case) (Case, error) {
	if !canRead(role) {
		return Case{}, ErrForbidden
	}
	c.Complaint = strings.TrimSpace(c.Complaint)
	c.Details = strings.TrimSpace(c.Details)
	if c.Complaint == "" || len(c.Complaint) > 200 || len(c.Details) > 4000 {
		return Case{}, ErrInvalidInput
	}
	if c.ReportedAt.IsZero() {
		c.ReportedAt = time.Now().UTC()
	}
	if c.CustomerTimezone == "" {
		c.CustomerTimezone = "Africa/Lagos"
	}
	if _, err := time.LoadLocation(c.CustomerTimezone); err != nil {
		return Case{}, ErrInvalidInput
	}
	if c.Severity == "" {
		c.Severity = "normal"
	}
	if c.Severity != "low" && c.Severity != "normal" && c.Severity != "high" && c.Severity != "urgent" {
		return Case{}, ErrInvalidInput
	}
	if c.VoucherID != nil {
		var ok bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vouchers WHERE id=$1 AND org_id=$2)`, *c.VoucherID, orgID).Scan(&ok); err != nil || !ok {
			return Case{}, ErrNotFound
		}
	}
	if c.EntitlementID != nil {
		var ok bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM entitlements WHERE id=$1 AND org_id=$2)`, *c.EntitlementID, orgID).Scan(&ok); err != nil || !ok {
			return Case{}, ErrNotFound
		}
	}
	if c.PaymentIntentID != nil {
		var ok bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM payment_intents WHERE id=$1 AND org_id=$2)`, *c.PaymentIntentID, orgID).Scan(&ok); err != nil || !ok {
			return Case{}, ErrNotFound
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Case{}, err
	}
	defer tx.Rollback(ctx)
	if err := tx.QueryRow(ctx, `
		INSERT INTO support_cases (org_id,voucher_id,entitlement_id,payment_intent_id,complaint,details,severity,owner_user_id,reported_at,customer_timezone,created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id,created_at,updated_at
	`, orgID, c.VoucherID, c.EntitlementID, c.PaymentIntentID, c.Complaint, c.Details, c.Severity, actor, c.ReportedAt, c.CustomerTimezone, actor).
		Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return Case{}, err
	}
	c.OrgID, c.Status, c.CreatedBy = orgID, "open", &actor
	if err := recordEvent(ctx, tx, orgID, c.ID, actor, "case.created", "", map[string]any{"complaint": c.Complaint, "severity": c.Severity}); err != nil {
		return Case{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Case{}, err
	}
	return c, nil
}

func (s *Service) ListCases(ctx context.Context, orgID uuid.UUID, role auth.Role, status string) ([]Case, error) {
	if !canRead(role) {
		return nil, ErrForbidden
	}
	if status != "" && status != "open" && status != "pending" && status != "resolved" {
		return nil, ErrInvalidInput
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id,org_id,voucher_id,entitlement_id,payment_intent_id,complaint,details,status,severity,owner_user_id,reported_at,customer_timezone,created_by,created_at,updated_at,resolved_at,resolution
		FROM support_cases WHERE org_id=$1 AND ($2='' OR status=$2)
		ORDER BY updated_at DESC LIMIT 200
	`, orgID, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Case, 0)
	for rows.Next() {
		c, err := scanCase(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) Timeline(ctx context.Context, orgID, caseID uuid.UUID, role auth.Role) (Timeline, error) {
	if !canRead(role) {
		return Timeline{}, ErrForbidden
	}
	c, err := s.getCase(ctx, orgID, caseID)
	if err != nil {
		return Timeline{}, err
	}
	out := Timeline{
		Case: c, Payments: make([]PaymentEvidence, 0), Entitlements: make([]EntitlementEvidence, 0),
		Authorizations: make([]AuthorizationEvidence, 0), Sessions: make([]SessionEvidence, 0),
		Reservations: make([]ReservationEvidence, 0), Outbox: make([]OutboxEvidence, 0),
		Approvals: make([]ApprovalEvidence, 0), Refunds: make([]RefundEvidence, 0),
		Recommended: make([]RecommendedAction, 0), Events: make([]CaseEvent, 0),
	}
	if c.VoucherID != nil {
		var hint, status string
		var expires, redeemBy, redeemed *time.Time
		var used, maximum int
		if err := s.pool.QueryRow(ctx, `SELECT COALESCE(code_hint,''),status,expires_at,redeem_by,redeemed_at,COALESCE(redemptions_used,0),COALESCE(max_redemptions,1) FROM vouchers WHERE id=$1 AND org_id=$2`, *c.VoucherID, orgID).
			Scan(&hint, &status, &expires, &redeemBy, &redeemed, &used, &maximum); err != nil {
			return Timeline{}, err
		}
		out.Voucher = map[string]any{"id": *c.VoucherID, "code_hint": hint, "status": status, "expires_at": expires, "redeem_by": redeemBy, "redeemed_at": redeemed, "redemptions_used": used, "max_redemptions": maximum}
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id,status,source,starts_at,expires_at,
		       bytes_closed+COALESCE((SELECT SUM(COALESCE(ra.acctinputoctets,0)+COALESCE(ra.acctoutputoctets,0)) FROM radacct ra WHERE ra.username=entitlements.radius_username AND ra.acctstoptime IS NULL),0),
		       bytes_closed,bytes_limit
		FROM entitlements
		WHERE org_id=$1 AND (id=$2 OR (source='voucher' AND source_id=$3))
		ORDER BY starts_at
	`, orgID, c.EntitlementID, c.VoucherID)
	if err != nil {
		return Timeline{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var e EntitlementEvidence
		if err := rows.Scan(&e.ID, &e.Status, &e.Source, &e.StartsAt, &e.ExpiresAt, &e.BytesUsed, &e.BytesClosed, &e.BytesLimit); err != nil {
			return Timeline{}, err
		}
		out.Entitlements = append(out.Entitlements, e)
	}
	if err := rows.Err(); err != nil {
		return Timeline{}, err
	}
	paymentRows, err := s.pool.Query(ctx, `
		SELECT DISTINCT pi.id,pi.status,COALESCE(pi.provider,''),COALESCE(pi.provider_reference,''),
		       pi.amount_kobo,pi.currency,pi.paid_at,pi.created_at
		FROM payment_intents pi
		WHERE pi.org_id=$1 AND (
			pi.id=$2 OR pi.voucher_id=$4 OR EXISTS (
				SELECT 1 FROM entitlements e WHERE e.payment_intent_id=pi.id
				  AND (e.id=$3 OR (e.source='voucher' AND e.source_id=$4))
			)
		)
		ORDER BY pi.created_at DESC
	`, orgID, c.PaymentIntentID, c.EntitlementID, c.VoucherID)
	if err != nil {
		return Timeline{}, err
	}
	defer paymentRows.Close()
	for paymentRows.Next() {
		var payment PaymentEvidence
		if err := paymentRows.Scan(&payment.ID, &payment.Status, &payment.Provider, &payment.ProviderReference, &payment.AmountKobo, &payment.Currency, &payment.PaidAt, &payment.CreatedAt); err != nil {
			return Timeline{}, err
		}
		out.Payments = append(out.Payments, payment)
	}
	if err := paymentRows.Err(); err != nil {
		return Timeline{}, err
	}
	authorizationRows, err := s.pool.Query(ctx, `
		SELECT e.id,pa.reply,pa.authdate
		FROM radpostauth pa JOIN entitlements e ON e.radius_username=pa.username
		WHERE e.org_id=$1 AND (e.id=$2 OR (e.source='voucher' AND e.source_id=$3))
		ORDER BY pa.authdate DESC LIMIT 100
	`, orgID, c.EntitlementID, c.VoucherID)
	if err != nil {
		return Timeline{}, err
	}
	defer authorizationRows.Close()
	for authorizationRows.Next() {
		var authorization AuthorizationEvidence
		if err := authorizationRows.Scan(&authorization.EntitlementID, &authorization.Reply, &authorization.AuthDate); err != nil {
			return Timeline{}, err
		}
		out.Authorizations = append(out.Authorizations, authorization)
	}
	if err := authorizationRows.Err(); err != nil {
		return Timeline{}, err
	}
	outboxRows, err := s.pool.Query(ctx, `
		SELECT o.id,o.aggregate_id,o.event_type,o.status,o.attempts,COALESCE(o.last_error,''),
		       o.created_at,o.processed_at,o.next_attempt_at
		FROM outbox o
		WHERE o.org_id=$1 AND (
			o.aggregate_id IN ($2,$3,$4)
			OR o.aggregate_id IN (
				SELECT e.id FROM entitlements e WHERE e.org_id=$1
				  AND (e.id=$3 OR (e.source='voucher' AND e.source_id=$4))
			)
			OR o.aggregate_id IN (SELECT pi.id FROM payment_intents pi WHERE pi.org_id=$1 AND pi.voucher_id=$4)
		)
		ORDER BY o.created_at DESC LIMIT 100
	`, orgID, c.PaymentIntentID, c.EntitlementID, c.VoucherID)
	if err != nil {
		return Timeline{}, err
	}
	defer outboxRows.Close()
	for outboxRows.Next() {
		var job OutboxEvidence
		var failure string
		if err := outboxRows.Scan(&job.ID, &job.AggregateID, &job.EventType, &job.Status, &job.Attempts, &failure, &job.CreatedAt, &job.ProcessedAt, &job.NextAttemptAt); err != nil {
			return Timeline{}, err
		}
		job.FailureClass = outboxFailureClass(failure)
		out.Outbox = append(out.Outbox, job)
	}
	if err := outboxRows.Err(); err != nil {
		return Timeline{}, err
	}
	sessionRows, err := s.pool.Query(ctx, `
		SELECT ra.acctuniqueid,ra.acctsessionid,e.id,ra.acctstarttime,ra.acctupdatetime,ra.acctstoptime,
		       COALESCE(ra.acctinputoctets,0),COALESCE(ra.acctoutputoctets,0),ra.acctterminatecause,
		       (ra.acctstoptime IS NULL AND COALESCE(ra.acctupdatetime,ra.acctstarttime)>NOW()-`+s.freshSQL()+`)
		FROM radacct ra JOIN entitlements e ON e.radius_username=ra.username
		WHERE e.org_id=$1 AND (e.id=$2 OR (e.source='voucher' AND e.source_id=$3))
		ORDER BY ra.acctstarttime DESC NULLS LAST LIMIT 100
	`, orgID, c.EntitlementID, c.VoucherID)
	if err != nil {
		return Timeline{}, err
	}
	defer sessionRows.Close()
	for sessionRows.Next() {
		var se SessionEvidence
		if err := sessionRows.Scan(&se.AcctUniqueID, &se.AcctSessionID, &se.EntitlementID, &se.StartTime, &se.UpdateTime, &se.StopTime, &se.InputOctets, &se.OutputOctets, &se.TerminateCause, &se.Online); err != nil {
			return Timeline{}, err
		}
		out.Sessions = append(out.Sessions, se)
	}
	if err := sessionRows.Err(); err != nil {
		return Timeline{}, err
	}
	reservationRows, err := s.pool.Query(ctx, `
		SELECT r.id,r.entitlement_id,r.status,left(r.device_mac::text,8),COALESCE(r.acct_unique_id,''),
		       r.last_seen_at,r.expires_at,r.release_reason
		FROM authorization_session_reservations r
		JOIN entitlements e ON e.id=r.entitlement_id
		WHERE e.org_id=$1 AND (e.id=$2 OR (e.source='voucher' AND e.source_id=$3))
		ORDER BY r.last_seen_at DESC LIMIT 100
	`, orgID, c.EntitlementID, c.VoucherID)
	if err != nil {
		return Timeline{}, err
	}
	defer reservationRows.Close()
	for reservationRows.Next() {
		var reservation ReservationEvidence
		if err := reservationRows.Scan(&reservation.ID, &reservation.EntitlementID, &reservation.Status, &reservation.DeviceHint, &reservation.AcctUniqueID, &reservation.LastSeenAt, &reservation.ExpiresAt, &reservation.ReleaseReason); err != nil {
			return Timeline{}, err
		}
		out.Reservations = append(out.Reservations, reservation)
	}
	if err := reservationRows.Err(); err != nil {
		return Timeline{}, err
	}
	events, err := s.pool.Query(ctx, `SELECT id,case_id,event_type,reason,metadata,actor_user_id,created_at FROM support_case_events WHERE case_id=$1 AND org_id=$2 ORDER BY created_at,id`, caseID, orgID)
	if err != nil {
		return Timeline{}, err
	}
	defer events.Close()
	for events.Next() {
		var ev CaseEvent
		if err := events.Scan(&ev.ID, &ev.CaseID, &ev.EventType, &ev.Reason, &ev.Metadata, &ev.ActorUserID, &ev.CreatedAt); err != nil {
			return Timeline{}, err
		}
		out.Events = append(out.Events, ev)
	}
	if err := events.Err(); err != nil {
		return Timeline{}, err
	}
	approvalRows, err := s.pool.Query(ctx, `
		SELECT id,action_type,status,reason,requested_by,decided_by,payload,created_at::text
		FROM support_approvals WHERE org_id=$1 AND case_id=$2
		ORDER BY created_at
	`, orgID, caseID)
	if err != nil {
		return Timeline{}, err
	}
	defer approvalRows.Close()
	for approvalRows.Next() {
		var a ApprovalEvidence
		if err := approvalRows.Scan(&a.ID, &a.ActionType, &a.Status, &a.Reason, &a.RequestedBy, &a.DecidedBy, &a.Payload, &a.CreatedAt); err != nil {
			return Timeline{}, err
		}
		out.Approvals = append(out.Approvals, a)
	}
	if err := approvalRows.Err(); err != nil {
		return Timeline{}, err
	}
	refundRows, err := s.pool.Query(ctx, `
		SELECT id,payment_id,payment_intent_id,amount_kobo,currency,status,reason,created_at::text
		FROM support_refund_requests WHERE org_id=$1 AND case_id=$2
		ORDER BY created_at
	`, orgID, caseID)
	if err != nil {
		return Timeline{}, err
	}
	defer refundRows.Close()
	for refundRows.Next() {
		var r RefundEvidence
		if err := refundRows.Scan(&r.ID, &r.PaymentID, &r.PaymentIntentID, &r.AmountKobo, &r.Currency, &r.Status, &r.Reason, &r.CreatedAt); err != nil {
			return Timeline{}, err
		}
		out.Refunds = append(out.Refunds, r)
	}
	if err := refundRows.Err(); err != nil {
		return Timeline{}, err
	}
	out.Recommended = recommend(c.Complaint, out)
	if p, err := loadPolicy(ctx, s.pool, orgID); err == nil {
		out.Policy = map[string]any{
			"credit_time_dual_after_sec":   p.CreditTimeDualAfterSec,
			"credit_data_dual_after_bytes": p.CreditDataDualAfterBytes,
			"replacement_dual_approval":    p.ReplacementDualApproval,
			"refund_dual_after_kobo":       p.RefundDualAfterKobo,
			"redeem_by_enforced":           true,
		}
	}
	out.Statement = buildCustomerStatement(out)
	out.Statement.RedeemByEnforced = true
	return out, nil
}

func buildCustomerStatement(t Timeline) CustomerStatement {
	s := CustomerStatement{CaseID: t.Case.ID.String(), PlanStatus: "No linked plan", RedeemByEnforced: true}
	if hint, _ := t.Voucher["code_hint"].(string); hint != "" {
		s.VoucherHint = hint
	}
	if rb, ok := t.Voucher["redeem_by"].(*time.Time); ok {
		s.RedeemBy = rb
	}
	if len(t.Entitlements) > 0 {
		e := t.Entitlements[0]
		s.PlanStatus = e.Status
		s.BytesUsed = e.BytesUsed
		s.BytesLimit = e.BytesLimit
		exp := e.ExpiresAt
		s.AccessExpiresAt = &exp
	}
	for _, sess := range t.Sessions {
		s.UploadBytes += sess.InputOctets
		s.DownloadBytes += sess.OutputOctets
		if s.SessionStart == nil || (sess.StartTime != nil && sess.StartTime.Before(*s.SessionStart)) {
			s.SessionStart = sess.StartTime
		}
		if sess.StopTime != nil {
			s.SessionEnd = sess.StopTime
			s.SessionEndConfirmed = true
		}
		if sess.UpdateTime != nil {
			s.LastAccountingAt = sess.UpdateTime
		}
	}
	s.TotalBytes = s.UploadBytes + s.DownloadBytes
	for _, ev := range t.Events {
		if strings.Contains(ev.EventType, "credit") {
			s.Adjustments++
		}
	}
	return s
}

func (s *Service) AddEvent(ctx context.Context, orgID, caseID, actor uuid.UUID, role auth.Role, eventType, reason, resolution, nextStatus string) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	eventType, reason, resolution = strings.TrimSpace(eventType), strings.TrimSpace(reason), strings.TrimSpace(resolution)
	if eventType == "" || len(eventType) > 100 || len(reason) > 1000 {
		return ErrInvalidInput
	}
	if nextStatus != "" && nextStatus != "open" && nextStatus != "pending" && nextStatus != "resolved" {
		return ErrInvalidInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM support_cases WHERE id=$1 AND org_id=$2)`, caseID, orgID).Scan(&exists); err != nil || !exists {
		return ErrNotFound
	}
	if nextStatus == "resolved" && resolution == "" {
		return ErrInvalidInput
	}
	if nextStatus != "" {
		if _, err := tx.Exec(ctx, `UPDATE support_cases SET status=$3,resolution=CASE WHEN $3='resolved' THEN $4 ELSE resolution END,resolved_at=CASE WHEN $3='resolved' THEN clock_timestamp() ELSE NULL END,updated_at=clock_timestamp() WHERE id=$1 AND org_id=$2`, caseID, orgID, nextStatus, resolution); err != nil {
			return err
		}
	}
	if err := recordEvent(ctx, tx, orgID, caseID, actor, eventType, reason, map[string]any{"status": nextStatus, "resolution": resolution}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type ActionResult struct {
	Action               string     `json:"action"`
	EntitlementID        uuid.UUID  `json:"entitlement_id,omitempty"`
	Status               string     `json:"status,omitempty"`
	AcctUniqueID         string     `json:"acct_unique_id,omitempty"`
	OutboxID             *uuid.UUID `json:"outbox_id,omitempty"`
	NewExpiresAt         *time.Time `json:"new_expires_at,omitempty"`
	NewBytesLimit        *int64     `json:"new_bytes_limit,omitempty"`
	ProvisionQueued      bool       `json:"provision_queued,omitempty"`
	ReservationID        *uuid.UUID `json:"reservation_id,omitempty"`
	OldMAC               string     `json:"old_mac,omitempty"`
	NewMAC               string     `json:"new_mac,omitempty"`
	DeliveryChannel      string     `json:"delivery_channel,omitempty"`
	Outcome              string     `json:"outcome,omitempty"`
	ObservedStop         bool       `json:"observed_stop,omitempty"`
	ApprovalID           *uuid.UUID `json:"approval_id,omitempty"`
	ReplacementVoucherID *uuid.UUID `json:"replacement_voucher_id,omitempty"`
	CodeHint             string     `json:"code_hint,omitempty"`
	RefundRequestID      *uuid.UUID `json:"refund_request_id,omitempty"`
	PaymentIntentID      *uuid.UUID `json:"payment_intent_id,omitempty"`
	AmountKobo           int64      `json:"amount_kobo,omitempty"`
}

func (s *Service) Credit(ctx context.Context, orgID, caseID, entitlementID, actor uuid.UUID, role auth.Role, kind string, amount int64, reason, key string) (ActionResult, error) {
	if role != auth.RoleOwner {
		return ActionResult{}, ErrForbidden
	}
	if amount <= 0 || (kind != "time_seconds" && kind != "data_bytes") || strings.TrimSpace(reason) == "" || strings.TrimSpace(key) == "" {
		return ActionResult{}, ErrInvalidInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ActionResult{}, err
	}
	defer tx.Rollback(ctx)
	var actionID uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO support_actions (org_id,case_id,action_type,idempotency_key,created_by) VALUES ($1,$2,'credit',$3,$4) ON CONFLICT DO NOTHING RETURNING id`, orgID, caseID, key, actor).Scan(&actionID)
	if errors.Is(err, pgx.ErrNoRows) {
		var result ActionResult
		if err := tx.QueryRow(ctx, `SELECT result FROM support_actions WHERE org_id=$1 AND action_type='credit' AND idempotency_key=$2`, orgID, key).Scan(&result); err != nil {
			return ActionResult{}, err
		}
		return result, nil
	}
	if err != nil {
		return ActionResult{}, err
	}
	if err := validateCaseEntitlement(ctx, tx, orgID, caseID, entitlementID); err != nil {
		return ActionResult{}, err
	}
	policy, err := loadPolicy(ctx, tx, orgID)
	if err != nil {
		return ActionResult{}, err
	}
	if policy.creditNeedsApproval(kind, amount) {
		return s.queueApproval(ctx, tx, orgID, caseID, actionID, actor, "credit", reason, map[string]any{
			"entitlement_id": entitlementID, "kind": kind, "amount": amount, "reason": reason, "idempotency_key": key,
		})
	}
	result, err := s.applyCredit(ctx, tx, orgID, caseID, entitlementID, actor, kind, amount, reason, key)
	if err != nil {
		return ActionResult{}, err
	}
	raw, _ := json.Marshal(result)
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, raw); err != nil {
		return ActionResult{}, err
	}
	return result, tx.Commit(ctx)
}

func (s *Service) applyCredit(ctx context.Context, tx pgx.Tx, orgID, caseID, entitlementID, actor uuid.UUID, kind string, amount int64, reason, key string) (ActionResult, error) {
	if err := validateCaseEntitlement(ctx, tx, orgID, caseID, entitlementID); err != nil {
		return ActionResult{}, err
	}
	var currentLimit *int64
	var currentExpires time.Time
	if err := tx.QueryRow(ctx, `SELECT bytes_limit,expires_at FROM entitlements WHERE id=$1 AND org_id=$2 AND status IN ('active','grace','expired') FOR UPDATE`, entitlementID, orgID).Scan(&currentLimit, &currentExpires); err != nil {
		return ActionResult{}, ErrNotFound
	}
	if _, err := tx.Exec(ctx, `INSERT INTO entitlement_service_credits (org_id,entitlement_id,case_id,kind,amount,reason,idempotency_key,created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, orgID, entitlementID, caseID, kind, amount, reason, key, actor); err != nil {
		return ActionResult{}, err
	}
	result := ActionResult{Action: "credit", EntitlementID: entitlementID, Status: "applied"}
	if kind == "time_seconds" {
		var expires time.Time
		if err := tx.QueryRow(ctx, `UPDATE entitlements SET expires_at=GREATEST(expires_at,NOW())+make_interval(secs=>$2),status='active',updated_at=NOW() WHERE id=$1 RETURNING expires_at`, entitlementID, amount).Scan(&expires); err != nil {
			return ActionResult{}, err
		}
		result.NewExpiresAt = &expires
		var username *string
		if err := tx.QueryRow(ctx, `SELECT radius_username FROM entitlements WHERE id=$1`, entitlementID).Scan(&username); err != nil {
			return ActionResult{}, err
		}
		if username != nil && *username != "" {
			remaining := radiuswriter.RemainingSeconds(expires, time.Now().UTC())
			if _, err := tx.Exec(ctx, `DELETE FROM radreply WHERE username=$1 AND attribute='Session-Timeout'`, *username); err != nil {
				return ActionResult{}, err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO radreply (username,attribute,op,value) VALUES ($1,'Session-Timeout','=',$2)`, *username, strconv.Itoa(remaining)); err != nil {
				return ActionResult{}, err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM radcheck WHERE username=$1 AND attribute='Expiration'`, *username); err != nil {
				return ActionResult{}, err
			}
			if attr, op, value, ok := radiuswriter.BuildExpirationCheck(expires); ok {
				if _, err := tx.Exec(ctx, `INSERT INTO radcheck (username,attribute,op,value) VALUES ($1,$2,$3,$4)`, *username, attr, op, value); err != nil {
					return ActionResult{}, err
				}
			}
			if err := queueOutbox(ctx, tx, orgID, entitlementID, "upgrade", map[string]any{"entitlement_id": entitlementID, "reason": "support_credit", "session_timeout": remaining}); err != nil {
				return ActionResult{}, err
			}
		}
	} else {
		if currentLimit == nil {
			return ActionResult{}, ErrConflict
		}
		var limit int64
		if err := tx.QueryRow(ctx, `UPDATE entitlements SET bytes_limit=bytes_limit+$2,status='active',updated_at=NOW() WHERE id=$1 RETURNING bytes_limit`, entitlementID, amount).Scan(&limit); err != nil {
			return ActionResult{}, err
		}
		result.NewBytesLimit = &limit
		if err := queueOutbox(ctx, tx, orgID, entitlementID, "provision", map[string]any{"entitlement_id": entitlementID}); err != nil {
			return ActionResult{}, err
		}
	}
	if err := recordEvent(ctx, tx, orgID, caseID, actor, "service.credit", reason, map[string]any{
		"entitlement_id": entitlementID, "kind": kind, "amount": amount, "idempotency_key": key,
		"before": map[string]any{"expires_at": currentExpires, "bytes_limit": currentLimit},
		"after":  map[string]any{"expires_at": result.NewExpiresAt, "bytes_limit": result.NewBytesLimit},
	}); err != nil {
		return ActionResult{}, err
	}
	return result, nil
}

func (s *Service) RetryProvision(ctx context.Context, orgID, caseID, entitlementID, actor uuid.UUID, role auth.Role, key string) (ActionResult, error) {
	if !auth.CanWriteOrg(role) {
		return ActionResult{}, ErrForbidden
	}
	if strings.TrimSpace(key) == "" {
		return ActionResult{}, ErrInvalidInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ActionResult{}, err
	}
	defer tx.Rollback(ctx)
	var actionID uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO support_actions (org_id,case_id,action_type,idempotency_key,created_by) VALUES ($1,$2,'retry_provision',$3,$4) ON CONFLICT DO NOTHING RETURNING id`, orgID, caseID, key, actor).Scan(&actionID)
	if errors.Is(err, pgx.ErrNoRows) {
		var result ActionResult
		if err := tx.QueryRow(ctx, `SELECT result FROM support_actions WHERE org_id=$1 AND action_type='retry_provision' AND idempotency_key=$2`, orgID, key).Scan(&result); err != nil {
			return ActionResult{}, err
		}
		return result, nil
	}
	if err != nil {
		return ActionResult{}, err
	}
	if err := validateCaseEntitlement(ctx, tx, orgID, caseID, entitlementID); err != nil {
		return ActionResult{}, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM entitlements WHERE id=$1 AND org_id=$2)`, entitlementID, orgID).Scan(&exists); err != nil || !exists {
		return ActionResult{}, ErrNotFound
	}
	if err := queueOutbox(ctx, tx, orgID, entitlementID, "provision", map[string]any{"entitlement_id": entitlementID}); err != nil {
		return ActionResult{}, err
	}
	if err := recordEvent(ctx, tx, orgID, caseID, actor, "provision.retry", "", map[string]any{"entitlement_id": entitlementID}); err != nil {
		return ActionResult{}, err
	}
	result := ActionResult{Action: "retry_provision", EntitlementID: entitlementID, ProvisionQueued: true}
	raw, _ := json.Marshal(result)
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, raw); err != nil {
		return ActionResult{}, err
	}
	return result, tx.Commit(ctx)
}

func (s *Service) Disconnect(ctx context.Context, orgID, caseID, entitlementID, actor uuid.UUID, role auth.Role, acctUniqueID, reason, key string) (ActionResult, error) {
	if !auth.CanWriteOrg(role) {
		return ActionResult{}, ErrForbidden
	}
	acctUniqueID = strings.TrimSpace(acctUniqueID)
	reason = strings.TrimSpace(reason)
	key = strings.TrimSpace(key)
	if acctUniqueID == "" || reason == "" || key == "" {
		return ActionResult{}, ErrInvalidInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ActionResult{}, err
	}
	defer tx.Rollback(ctx)
	var actionID uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO support_actions (org_id,case_id,action_type,idempotency_key,created_by) VALUES ($1,$2,'disconnect',$3,$4) ON CONFLICT DO NOTHING RETURNING id`, orgID, caseID, key, actor).Scan(&actionID)
	if errors.Is(err, pgx.ErrNoRows) {
		var result ActionResult
		if err := tx.QueryRow(ctx, `SELECT result FROM support_actions WHERE org_id=$1 AND action_type='disconnect' AND idempotency_key=$2`, orgID, key).Scan(&result); err != nil {
			return ActionResult{}, err
		}
		return result, nil
	}
	if err != nil {
		return ActionResult{}, err
	}
	if err := validateCaseEntitlement(ctx, tx, orgID, caseID, entitlementID); err != nil {
		return ActionResult{}, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM radacct ra JOIN entitlements e ON e.radius_username=ra.username
			WHERE e.id=$1 AND e.org_id=$2 AND ra.acctuniqueid=$3 AND ra.acctstoptime IS NULL
		)
	`, entitlementID, orgID, acctUniqueID).Scan(&exists); err != nil {
		return ActionResult{}, err
	}
	if !exists {
		return ActionResult{}, ErrNotFound
	}
	result := ActionResult{Action: "disconnect", EntitlementID: entitlementID, Status: "queued", AcctUniqueID: acctUniqueID}
	var outboxID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO outbox (org_id,aggregate_type,aggregate_id,event_type,payload)
		VALUES ($1,'entitlement',$2,'coa_disconnect',$3::jsonb)
		RETURNING id
	`, orgID, entitlementID, mustJSON(map[string]any{
		"entitlement_id": entitlementID, "reason": "support_targeted_disconnect",
		"acct_unique_id": acctUniqueID, "preserve_entitlement": true,
	})).Scan(&outboxID); err != nil {
		return ActionResult{}, err
	}
	result.OutboxID = &outboxID
	if err := recordEvent(ctx, tx, orgID, caseID, actor, "session.disconnect_queued", reason, map[string]any{
		"entitlement_id": entitlementID, "acct_unique_id": acctUniqueID,
		"before": "open", "after": "queued", "outbox_id": result.OutboxID, "idempotency_key": key,
	}); err != nil {
		return ActionResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE support_actions SET result=$2::jsonb WHERE id=$1`, actionID, mustJSON(result)); err != nil {
		return ActionResult{}, err
	}
	return result, tx.Commit(ctx)
}

func validateCaseEntitlement(ctx context.Context, tx pgx.Tx, orgID, caseID, entitlementID uuid.UUID) error {
	var valid bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM support_cases c
			JOIN entitlements e ON e.id=$3 AND e.org_id=c.org_id
			WHERE c.id=$2 AND c.org_id=$1
			  AND (c.entitlement_id=e.id OR (c.voucher_id IS NOT NULL AND e.source='voucher' AND e.source_id=c.voucher_id))
		)
	`, orgID, caseID, entitlementID).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrConflict
	}
	return nil
}

func (s *Service) getCase(ctx context.Context, orgID, caseID uuid.UUID) (Case, error) {
	row := s.pool.QueryRow(ctx, `SELECT id,org_id,voucher_id,entitlement_id,payment_intent_id,complaint,details,status,severity,owner_user_id,reported_at,customer_timezone,created_by,created_at,updated_at,resolved_at,resolution FROM support_cases WHERE id=$1 AND org_id=$2`, caseID, orgID)
	c, err := scanCase(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Case{}, ErrNotFound
	}
	return c, err
}

func scanCase(row pgx.Row) (Case, error) {
	var c Case
	err := row.Scan(&c.ID, &c.OrgID, &c.VoucherID, &c.EntitlementID, &c.PaymentIntentID, &c.Complaint, &c.Details, &c.Status, &c.Severity, &c.OwnerUserID, &c.ReportedAt, &c.CustomerTimezone, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.ResolvedAt, &c.Resolution)
	return c, err
}

func recordEvent(ctx context.Context, tx pgx.Tx, orgID, caseID, actor uuid.UUID, eventType, reason string, metadata map[string]any) error {
	raw, _ := json.Marshal(metadata)
	if _, err := tx.Exec(ctx, `INSERT INTO support_case_events (org_id,case_id,event_type,reason,metadata,actor_user_id) VALUES ($1,$2,$3,$4,$5::jsonb,$6)`, orgID, caseID, eventType, reason, raw, actor); err != nil {
		return err
	}
	return auditlog.Record(ctx, tx, auditlog.Event{OrgID: &orgID, ActorUserID: &actor, ActorType: auditlog.ActorUser, Action: "support." + eventType, EntityType: "support_case", EntityID: &caseID, Reason: reason, Metadata: metadata})
}

func outboxFailureClass(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	switch {
	case raw == "", strings.Contains(raw, "already closed"), strings.Contains(raw, "noop"):
		return ""
	case strings.Contains(raw, "timeout"), strings.Contains(raw, "deadline"):
		return "timeout"
	case strings.Contains(raw, "nak"):
		return "nak"
	case strings.Contains(raw, "unconfigured"), strings.Contains(raw, "unavailable"):
		return "unavailable"
	case strings.Contains(raw, "max_retries"), strings.Contains(raw, "max attempts"):
		return "max_retries_exceeded"
	default:
		return "operation_failed"
	}
}

func mustJSON(v any) json.RawMessage {
	raw, _ := json.Marshal(v)
	return raw
}

func queueOutbox(ctx context.Context, tx pgx.Tx, orgID, entitlementID uuid.UUID, eventType string, payload map[string]any) error {
	raw, _ := json.Marshal(payload)
	_, err := tx.Exec(ctx, `INSERT INTO outbox (org_id,aggregate_type,aggregate_id,event_type,payload) VALUES ($1,'entitlement',$2,$3,$4::jsonb)`, orgID, entitlementID, eventType, raw)
	return err
}
