package migrations

import (
	"context"
	"crypto/sha256"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/portal"
	"github.com/salanium/syntropy/services/api/internal/sessions"
	"github.com/salanium/syntropy/services/api/internal/support"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
)

func TestAccountingSyncFoldsLateFinalCountersExactlyOnce(t *testing.T) {
	admin := commerceAdmin(t)
	ctx := context.Background()
	name := "acctsync_" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		pool.Close()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	}()
	for _, role := range []string{"syntropy_migrate", "syntropy_app", "syntropy_worker", "syntropy_radius"} {
		if _, err := pool.Exec(ctx, `DO $$ BEGIN IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '`+role+`') THEN CREATE ROLE `+role+` NOLOGIN; END IF; END $$`); err != nil {
			t.Fatal(err)
		}
	}
	files, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var ups []string
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".up.sql") {
			ups = append(ups, file.Name())
		}
	}
	sort.Strings(ups)
	for _, file := range ups {
		script, err := FS.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(script)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}

	orgID, entitlementID := uuid.New(), uuid.New()
	username := "e_" + strings.ReplaceAll(entitlementID.String(), "-", "")
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id,name) VALUES ($1,'Accounting Sync Test')`, orgID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO entitlements (
		id,org_id,source,package_snapshot,starts_at,expires_at,bytes_limit,bytes_used,bytes_closed,status,radius_username
	) VALUES ($1,$2,'voucher','{}',NOW()-interval '20 minutes',NOW()+interval '1 day',104857600,0,0,'active',$3)`,
		entitlementID, orgID, username); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO session_bindings (entitlement_id,radius_username) VALUES ($1,$2)`, entitlementID, username); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO radacct (
		acctsessionid,acctuniqueid,username,acctstarttime,acctupdatetime,acctstoptime,
		acctinputoctets,acctoutputoctets,acctterminatecause,usage_folded_at
	) VALUES ('80000010','late-final',$1,NOW()-interval '30 seconds',NOW()-interval '20 seconds',NOW()-interval '20 seconds',
		0,0,'NAS-Reboot',NOW()-interval '20 seconds')`, username); err != nil {
		t.Fatal(err)
	}

	if err := acctsync.Sync(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var used, closed int64
	if err := pool.QueryRow(ctx, `SELECT bytes_used,bytes_closed FROM entitlements WHERE id=$1`, entitlementID).
		Scan(&used, &closed); err != nil {
		t.Fatal(err)
	}
	if used != 0 || closed != 0 {
		t.Fatalf("premature close fixture: used=%d closed=%d", used, closed)
	}
	// A delayed correction can arrive with an old observation timestamp. Counter
	// changes, not a comparison with last_folded_at, must make it eligible.
	if _, err := pool.Exec(ctx, `UPDATE radacct
		SET acctinputoctets=7281989,acctoutputoctets=97575738,
		    acctstoptime=NOW(),acctterminatecause='NAS-Request'
		WHERE acctuniqueid='late-final'`); err != nil {
		t.Fatal(err)
	}
	report, err := acctsync.ReconcileUsage(ctx, pool, &entitlementID)
	if err != nil {
		t.Fatal(err)
	}
	if !report.DryRun || len(report.Items) != 1 || report.Items[0].BytesClosedAfter != 104_857_727 || !report.Items[0].Mismatch {
		t.Fatalf("unexpected dry-run report: %+v", report)
	}
	if err := pool.QueryRow(ctx, `SELECT bytes_closed FROM entitlements WHERE id=$1`, entitlementID).Scan(&closed); err != nil {
		t.Fatal(err)
	}
	if closed != 0 || mustInt(t, pool, ctx, `SELECT count(*) FROM accounting_reconciliation_runs`) != 0 {
		t.Fatalf("dry-run mutated accounting: closed=%d", closed)
	}
	report, err = acctsync.ApplyUsageReconciliation(ctx, pool, &entitlementID, "late final Stop regression", "late-final-test-v1")
	if err != nil {
		t.Fatal(err)
	}
	if report.DryRun || report.RunID == nil || report.Items[0].BytesUsedAfter != 104_857_727 || !report.Items[0].ExhaustedAfter {
		t.Fatalf("unexpected apply report: %+v", report)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM audit_logs WHERE action='accounting.reconcile' AND entity_id=$1`, entitlementID); got != 1 {
		t.Fatalf("accounting audit rows=%d, want 1", got)
	}
	if err := acctsync.Sync(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT bytes_used,bytes_closed,status FROM entitlements WHERE id=$1`, entitlementID).
		Scan(&used, &closed, &status); err != nil {
		t.Fatal(err)
	}
	if used != 104_857_727 || closed != 104_857_727 {
		t.Fatalf("late final counters were not folded: used=%d closed=%d", used, closed)
	}
	if status != "expired" {
		t.Fatalf("corrected usage must exhaust the voucher, status=%q", status)
	}
	if err := acctsync.Sync(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT bytes_closed FROM entitlements WHERE id=$1`, entitlementID).Scan(&closed); err != nil {
		t.Fatal(err)
	}
	if closed != 104_857_727 {
		t.Fatalf("duplicate sync changed closed usage: %d", closed)
	}
	if _, err := acctsync.ApplyUsageReconciliation(ctx, pool, &entitlementID, "retry with the same operation key", "late-final-test-v1"); err != nil {
		t.Fatal(err)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM accounting_reconciliation_runs`); got != 1 {
		t.Fatalf("idempotent retry created %d runs", got)
	}
	if _, err := pool.Exec(ctx, `UPDATE radacct SET acctupdatetime=NOW() WHERE acctuniqueid='late-final'`); err != nil {
		t.Fatal(err)
	}
	health, err := acctsync.ReadHealth(ctx, pool, 0)
	if err != nil {
		t.Fatal(err)
	}
	if health.FreshClosedSessions != 1 {
		t.Fatalf("fresh-row close health signal=%d, want 1", health.FreshClosedSessions)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM radacct WHERE acctuniqueid='late-final'`); err != nil {
		t.Fatal(err)
	}
	if err := acctsync.Sync(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var checkpoint int64
	if err := pool.QueryRow(ctx, `SELECT folded_input_octets+folded_output_octets
		FROM entitlement_usage_sessions WHERE acct_unique_id='late-final'`).Scan(&checkpoint); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT bytes_closed FROM entitlements WHERE id=$1`, entitlementID).Scan(&closed); err != nil {
		t.Fatal(err)
	}
	if checkpoint != 104_857_727 || closed != 104_857_727 {
		t.Fatalf("retention lost durable usage: checkpoint=%d closed=%d", checkpoint, closed)
	}

	multiID, offlineID := uuid.New(), uuid.New()
	multiUser := "e_" + strings.ReplaceAll(multiID.String(), "-", "")
	offlineUser := "e_" + strings.ReplaceAll(offlineID.String(), "-", "")
	if _, err := pool.Exec(ctx, `INSERT INTO entitlements (
		id,org_id,source,package_snapshot,starts_at,expires_at,bytes_limit,bytes_used,bytes_closed,status,radius_username
	) VALUES
		($1,$2,'admin','{}',NOW()-interval '1 hour',NOW()+interval '1 day',1000,0,50,'active',$3),
		($4,$2,'admin','{}',NOW()-interval '2 hours',NOW()+interval '2 days',1000,25,25,'active',$5)`,
		multiID, orgID, multiUser, offlineID, offlineUser); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO session_bindings (entitlement_id,radius_username)
		VALUES ($1,$2),($3,$4)`, multiID, multiUser, offlineID, offlineUser); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO radacct (
		acctsessionid,acctuniqueid,username,acctstarttime,acctupdatetime,
		acctinputoctets,acctoutputoctets,callingstationid
	) VALUES
		('multi-session-a','multi-a',$1,NOW()-interval '5 minutes',NOW(),60,40,'AA-BB-CC-00-00-01'),
		('multi-session-b','multi-b',$1,NOW()-interval '4 minutes',NOW(),120,80,'AA-BB-CC-00-00-02')`, multiUser); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO entitlement_usage_sessions (
		org_id,entitlement_id,acct_unique_id,radius_username,folded_input_octets,
		first_observed_at,last_observed_at,last_folded_at
	) VALUES ($1,$2,'offline-final',$3,25,NOW()-interval '20 minutes',NOW()-interval '10 minutes',NOW())`,
		orgID, offlineID, offlineUser); err != nil {
		t.Fatal(err)
	}

	sessionSvc := sessions.NewService(pool)
	page1, err := sessionSvc.ListActive(ctx, orgID, sessions.ListFilter{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(page1.Items) != 1 || page1.NextCursor == "" || page1.Summary.OnlineSessions != 2 || page1.Summary.OpenSessions != 2 || page1.Summary.ActiveEntitlements != 2 {
		t.Fatalf("unexpected first session page: %+v", page1)
	}
	if page1.Items[0].NetworkSessionID != "multi-a" || page1.Items[0].BytesUsed != 350 || page1.Items[0].TotalOctets != 100 || page1.Items[0].MacAddress == nil || *page1.Items[0].MacAddress != "AA-BB-CC-00-00-01" {
		t.Fatalf("incorrect per-session projection: %+v", page1.Items[0])
	}
	page2, err := sessionSvc.ListActive(ctx, orgID, sessions.ListFilter{Limit: 1, Cursor: page1.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if len(page2.Items) != 1 || page2.Items[0].NetworkSessionID != "multi-b" || page2.Items[0].BytesUsed != 350 || page2.Items[0].TotalOctets != 200 || page2.NextCursor == "" {
		t.Fatalf("incorrect second session page: %+v", page2)
	}
	page3, err := sessionSvc.ListActive(ctx, orgID, sessions.ListFilter{Limit: 1, Cursor: page2.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if len(page3.Items) != 1 || page3.Items[0].EntitlementID != offlineID || page3.Items[0].NetworkState != "plan_active" || page3.Items[0].BytesUsed != 25 || page3.Items[0].UsageAsOf == nil || page3.NextCursor != "" {
		t.Fatalf("incorrect plan-active page: %+v", page3)
	}
	if _, err := sessionSvc.ListActive(ctx, orgID, sessions.ListFilter{Cursor: "not-a-cursor"}); !errors.Is(err, sessions.ErrInvalidCursor) {
		t.Fatalf("invalid cursor error=%v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE radacct SET acctupdatetime=NOW()-interval '200 seconds' WHERE acctuniqueid='multi-b'`); err != nil {
		t.Fatal(err)
	}
	all, err := sessionSvc.ListActive(ctx, orgID, sessions.ListFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	var delayed bool
	for _, item := range all.Items {
		if item.NetworkSessionID == "multi-b" {
			delayed = item.NetworkState == "accounting_delayed" && item.AccountingFreshness == "delayed" && !item.Online
		}
	}
	if !delayed || all.Summary.OnlineSessions != 1 || all.Summary.OpenSessions != 2 {
		t.Fatalf("delayed session was not represented independently: %+v", all)
	}
	actorID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id,email,password_hash) VALUES ($1,$2,'x')`, actorID, actorID.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO org_members (org_id,user_id,role,status) VALUES ($1,$2,'owner','active')`, orgID, actorID); err != nil {
		t.Fatal(err)
	}
	if err := sessionSvc.KickSession(ctx, orgID, multiID, "multi-a", actorID, auth.RoleAdmin, "test targeted disconnect"); err != nil {
		t.Fatal(err)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM outbox WHERE aggregate_id=$1 AND event_type='coa_disconnect' AND payload->>'acct_unique_id'='multi-a'`, multiID); got != 1 {
		t.Fatalf("targeted disconnect outbox rows=%d", got)
	}
	if err := sessionSvc.KickSession(ctx, orgID, multiID, "multi-b", uuid.New(), auth.RoleViewer, "forbidden"); !errors.Is(err, sessions.ErrForbidden) {
		t.Fatalf("viewer disconnect error=%v", err)
	}

	voucherID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO vouchers (
		id,org_id,code_hash,code_hint,package_snapshot,price_kobo,status,
		redeemed_entitlement_id,redeemed_at,max_redemptions,redemptions_used
	) VALUES ($1,$2,$4,'****-TEST','{}',1000,'redeemed',$3,NOW(),2,2)`,
		voucherID, orgID, offlineID, voucherhash.LegacyHash("SHAREDTEST")); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE entitlements SET source='voucher',source_id=$1 WHERE id IN ($2,$3)`, voucherID, entitlementID, offlineID); err != nil {
		t.Fatal(err)
	}
	detail, err := agents.NewService(pool, nil).GetVoucher(ctx, orgID, voucherID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Grants) != 2 || detail.Grants[0].EntitlementID == nil || *detail.Grants[0].EntitlementID != offlineID {
		t.Fatalf("shared voucher grants are incomplete: %+v", detail.Grants)
	}
	if detail.Usage.BytesUsed != 104_857_752 || detail.Usage.OpenSessions != 0 || detail.Usage.UsageAsOf == nil {
		t.Fatalf("shared voucher aggregate usage is wrong: %+v", detail.Usage)
	}

	siteID, otherSiteID := uuid.New(), uuid.New()
	routerID, siblingRouterID, otherRouterID := uuid.New(), uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO sites (id,org_id,name) VALUES ($1,$2,'Portal Site'),($3,$2,'Other Site')`, siteID, orgID, otherSiteID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO routers (id,org_id,site_id,name,portal_slug,nas_identifier,wg_allowed_ip,status) VALUES
		($1,$2,$3,'Portal Router','acct-portal','syn-ccccccccccc','10.66.0.1','online'),
		($4,$2,$3,'Sibling Router','acct-sibling','syn-ddddddddddd','10.66.0.2','online'),
		($5,$2,$6,'Other Router','acct-other','syn-eeeeeeeeeee','10.66.0.3','online')`,
		routerID, orgID, siteID, siblingRouterID, otherRouterID, otherSiteID); err != nil {
		t.Fatal(err)
	}
	restoreToken := "portal-restore-token"
	restoreHash := sha256.Sum256([]byte(restoreToken))
	if _, err := pool.Exec(ctx, `UPDATE entitlements SET router_id=$2,site_id=$3 WHERE id IN ($1,$4)`, offlineID, routerID, siteID, entitlementID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE entitlements SET restore_token_hash=$2 WHERE id=$1`, offlineID, restoreHash[:]); err != nil {
		t.Fatal(err)
	}
	unknownID, unknownUser := uuid.New(), "e_"+strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := pool.Exec(ctx, `INSERT INTO entitlements (
		id,org_id,router_id,site_id,source,source_id,package_snapshot,starts_at,expires_at,status,radius_username
	) VALUES ($1,$2,$3,$4,'voucher',$5,'{}',NOW(),NOW()+interval '1 day','active',$6)`,
		unknownID, orgID, routerID, siteID, voucherID, unknownUser); err != nil {
		t.Fatal(err)
	}
	portalSessions := portal.NewPGSessions(pool, nil)
	grants, err := portalSessions.DetailedGrantsByCode(ctx, orgID, routerID, "SHARED-TEST")
	if err != nil || len(grants) != 3 {
		t.Fatalf("portal shared grants=%d error=%v", len(grants), err)
	}
	var sawExpired, sawUnknown bool
	for _, grant := range grants {
		switch grant.EntitlementID {
		case entitlementID:
			sawExpired = grant.Status == "expired"
		case unknownID:
			sawUnknown = grant.UsageFreshness == "unavailable" && grant.UsageAsOf == nil && grant.NetworkState == "plan_active"
		}
	}
	if !sawExpired || !sawUnknown {
		t.Fatalf("portal grant history/freshness incomplete: expired=%v unknown=%v", sawExpired, sawUnknown)
	}
	for _, candidate := range []uuid.UUID{routerID, siblingRouterID} {
		ds, err := portalSessions.DetailedByToken(ctx, orgID, candidate, restoreToken)
		if err != nil {
			t.Fatal(err)
		}
		if ds == nil || ds.EntitlementID != offlineID || ds.BytesUsed != 25 || ds.NetworkState != "plan_active" || ds.UsageAsOf == nil {
			t.Fatalf("same-site portal lookup failed for %s: %+v", candidate, ds)
		}
	}
	if ds, err := portalSessions.DetailedByToken(ctx, orgID, otherRouterID, restoreToken); err != nil || ds != nil {
		t.Fatalf("different-site portal lookup must not disclose the grant: %+v, %v", ds, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO authorization_session_reservations (
		org_id,entitlement_id,router_id,radius_username,nas_identifier,device_mac,status,expires_at
	) VALUES ($1,$2,$3,$4,'syn-ccccccccccc','aa:bb:cc:00:00:09','pending',NOW()-interval '1 second')`, orgID, offlineID, routerID, offlineUser); err != nil {
		t.Fatal(err)
	}
	if n, err := acctsync.ReconcileReservations(ctx, pool, 4*time.Minute); err != nil || n != 1 {
		t.Fatalf("expired reservation sweep=%d error=%v", n, err)
	}

	supportSvc := support.NewService(pool)
	supportCase, err := supportSvc.CreateCase(ctx, orgID, actorID, auth.RoleOwner, support.Case{
		Complaint: "Usage is wrong", Details: "Late Stop evidence", VoucherID: &voucherID,
		EntitlementID: &offlineID, ReportedAt: time.Now().UTC(), CustomerTimezone: "Africa/Lagos",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := supportSvc.Credit(ctx, orgID, supportCase.ID, multiID, actorID, auth.RoleOwner, "data_bytes", 100, "unrelated grant", "bad-case-link"); !errors.Is(err, support.ErrConflict) {
		t.Fatalf("unrelated case credit error=%v", err)
	}
	credit, err := supportSvc.Credit(ctx, orgID, supportCase.ID, offlineID, actorID, auth.RoleOwner, "data_bytes", 100, "demonstrated accounting error", "support-credit-v1")
	if err != nil || credit.NewBytesLimit == nil || *credit.NewBytesLimit != 1100 {
		t.Fatalf("support credit=%+v error=%v", credit, err)
	}
	if _, err := supportSvc.Credit(ctx, orgID, supportCase.ID, offlineID, actorID, auth.RoleOwner, "data_bytes", 100, "retry", "support-credit-v1"); err != nil {
		t.Fatal(err)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM entitlement_service_credits WHERE idempotency_key='support-credit-v1'`); got != 1 {
		t.Fatalf("idempotent credit ledger rows=%d", got)
	}
	if _, err := supportSvc.Credit(ctx, orgID, supportCase.ID, offlineID, actorID, auth.RoleAdmin, "data_bytes", 100, "admin not finance approver", "admin-credit"); !errors.Is(err, support.ErrForbidden) {
		t.Fatalf("admin credit error=%v", err)
	}
	if _, err := supportSvc.RetryProvision(ctx, orgID, supportCase.ID, offlineID, actorID, auth.RoleAdmin, "support-retry-v1"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO radacct (
		acctsessionid,acctuniqueid,username,acctstarttime,acctupdatetime
	) VALUES ('support-disconnect','support-disconnect',$1,NOW(),NOW())`, offlineUser); err != nil {
		t.Fatal(err)
	}
	disconnect, err := supportSvc.Disconnect(ctx, orgID, supportCase.ID, offlineID, actorID, auth.RoleAdmin, "support-disconnect", "customer confirmed old device", "support-disconnect-v1")
	if err != nil || disconnect.Status != "queued" || disconnect.OutboxID == nil {
		t.Fatalf("support disconnect=%+v error=%v", disconnect, err)
	}
	replayed, err := supportSvc.Disconnect(ctx, orgID, supportCase.ID, offlineID, actorID, auth.RoleAdmin, "support-disconnect", "retry", "support-disconnect-v1")
	if err != nil || replayed.OutboxID == nil || *replayed.OutboxID != *disconnect.OutboxID {
		t.Fatalf("disconnect idempotency=%+v error=%v", replayed, err)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM outbox WHERE aggregate_id=$1 AND event_type='coa_disconnect'
		AND payload->>'acct_unique_id'='support-disconnect' AND payload->>'preserve_entitlement'='true'`, offlineID); got != 1 {
		t.Fatalf("support targeted outbox rows=%d", got)
	}
	if _, err := supportSvc.Disconnect(ctx, orgID, supportCase.ID, offlineID, actorID, auth.RoleViewer, "support-disconnect", "forbidden", "support-disconnect-viewer"); !errors.Is(err, support.ErrForbidden) {
		t.Fatalf("viewer support disconnect error=%v", err)
	}
	if err := supportSvc.AddEvent(ctx, orgID, supportCase.ID, actorID, auth.RoleViewer, "case.note", "forbidden", "", ""); !errors.Is(err, support.ErrForbidden) {
		t.Fatalf("viewer case event error=%v", err)
	}
	if err := supportSvc.AddEvent(ctx, orgID, supportCase.ID, actorID, auth.RoleOwner, "customer.communicated", "statement sent", "Usage restored and 100-byte service credit applied", "resolved"); err != nil {
		t.Fatal(err)
	}
	timeline, err := supportSvc.Timeline(ctx, orgID, supportCase.ID, auth.RoleViewer)
	if err != nil || timeline.Case.Status != "resolved" || len(timeline.Events) != 5 || len(timeline.Entitlements) != 3 || len(timeline.Outbox) == 0 || timeline.Payments == nil || timeline.Authorizations == nil {
		t.Fatalf("support timeline=%+v error=%v", timeline, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE entitlements SET bytes_closed=900 WHERE id=$1`, multiID); err != nil {
		t.Fatal(err)
	}
	if err := acctsync.Sync(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM outbox WHERE aggregate_id=$1 AND event_type='coa_disconnect'
		AND payload->>'reason'='data_exhausted' AND payload->>'acct_unique_id' IN ('multi-a','multi-b')`, multiID); got != 2 {
		t.Fatalf("quota exhaustion targeted %d open sessions, want 2", got)
	}

	if _, err := pool.Exec(ctx, `UPDATE outbox SET status='done', processed_at=NOW(), last_error='Disconnect-ACK' WHERE id=$1`, *disconnect.OutboxID); err != nil {
		t.Fatal(err)
	}
	support.ObserveOutboxOutcome(ctx, pool, *disconnect.OutboxID)
	support.ObserveOutboxOutcome(ctx, pool, *disconnect.OutboxID)
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM support_case_events WHERE case_id=$1 AND event_type='session.disconnect_observed'`, supportCase.ID); got != 1 {
		t.Fatalf("disconnect observed events=%d", got)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM support_actions WHERE result->>'outbox_id'=$1 AND result->>'outcome'='acked'`, disconnect.OutboxID.String()); got != 1 {
		t.Fatalf("disconnect outcome rows=%d", got)
	}
	if _, err := pool.Exec(ctx, `UPDATE radacct SET acctstoptime=NOW(), acctterminatecause='Admin-Reset' WHERE acctuniqueid='support-disconnect'`); err != nil {
		t.Fatal(err)
	}

	recoveryCase, err := supportSvc.CreateCase(ctx, orgID, actorID, auth.RoleOwner, support.Case{
		Complaint: "Old active session blocks login", Details: "Stale reservation and new phone",
		VoucherID: &voucherID, EntitlementID: &offlineID, ReportedAt: time.Now().UTC(), CustomerTimezone: "Africa/Lagos",
	})
	if err != nil {
		t.Fatal(err)
	}
	var staleRes uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO authorization_session_reservations (
		org_id,entitlement_id,router_id,radius_username,nas_identifier,device_mac,status,last_seen_at,expires_at
	) VALUES ($1,$2,$3,$4,'syn-ccccccccccc','aa:bb:cc:00:00:09','started',NOW()-interval '10 minutes',NOW()+interval '1 hour')
	RETURNING id`, orgID, offlineID, routerID, offlineUser).Scan(&staleRes); err != nil {
		t.Fatal(err)
	}
	released, err := supportSvc.ReleaseReservation(ctx, orgID, recoveryCase.ID, staleRes, actorID, auth.RoleAdmin, "NAS absent", "release-stale-v1")
	if err != nil || released.ReservationID == nil {
		t.Fatalf("release reservation=%+v error=%v", released, err)
	}
	replayedRelease, err := supportSvc.ReleaseReservation(ctx, orgID, recoveryCase.ID, staleRes, actorID, auth.RoleAdmin, "retry", "release-stale-v1")
	if err != nil || replayedRelease.ReservationID == nil || *replayedRelease.ReservationID != *released.ReservationID {
		t.Fatalf("release idempotency=%+v error=%v", replayedRelease, err)
	}
	freshRes := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO authorization_session_reservations (
		id,org_id,entitlement_id,router_id,radius_username,nas_identifier,device_mac,status,last_seen_at,expires_at
	) VALUES ($1,$2,$3,$4,$5,'syn-ccccccccccc','aa:bb:cc:00:00:0a','started',NOW(),NOW()+interval '1 hour')`,
		freshRes, orgID, offlineID, routerID, offlineUser); err != nil {
		t.Fatal(err)
	}
	if _, err := supportSvc.ReleaseReservation(ctx, orgID, recoveryCase.ID, freshRes, actorID, auth.RoleAdmin, "too fresh", "release-fresh-v1"); !errors.Is(err, support.ErrConflict) {
		t.Fatalf("fresh reservation error=%v", err)
	}

	if _, err := pool.Exec(ctx, `UPDATE session_bindings SET mac_address='aa:bb:cc:00:00:09' WHERE entitlement_id=$1`, offlineID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO radacct (
		acctsessionid,acctuniqueid,username,acctstarttime,acctupdatetime,callingstationid
	) VALUES ('transfer-old','transfer-old',$1,NOW(),NOW(),'AA-BB-CC-00-00-09')`, offlineUser); err != nil {
		t.Fatal(err)
	}
	transfer, err := supportSvc.TransferDevice(ctx, orgID, recoveryCase.ID, offlineID, actorID, auth.RoleAdmin, "aa:bb:cc:00:00:0b", "customer new phone", "transfer-v1")
	if err != nil || transfer.NewMAC != "AA:BB:CC:00:00:0B" || transfer.OutboxID == nil {
		t.Fatalf("transfer=%+v error=%v", transfer, err)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM outbox WHERE id=$1 AND payload->>'reason'='takeover' AND payload->>'preserve_entitlement'='true'`, *transfer.OutboxID); got != 1 {
		t.Fatalf("transfer outbox rows=%d", got)
	}
	if _, err := supportSvc.TransferDevice(ctx, orgID, recoveryCase.ID, offlineID, actorID, auth.RoleAdmin, "aa:bb:cc:00:00:0b", "retry", "transfer-v1"); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `UPDATE entitlements SET phone='08031234567', source='payment' WHERE id=$1`, offlineID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO radcheck (username,attribute,op,value) VALUES ($1,'Cleartext-Password',':=','existing-secret')`, offlineUser); err != nil {
		t.Fatal(err)
	}
	deliverySvc := support.NewService(pool).WithPortalBase("https://syntropy.example")
	if _, err := deliverySvc.RetryDelivery(ctx, orgID, recoveryCase.ID, offlineID, actorID, auth.RoleAdmin, "paid but portal missing", "delivery-v1"); err != nil {
		t.Fatal(err)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM outbox WHERE event_type='send_sms' AND payload->>'event_type'='delivery_retry' AND payload->>'body' NOT LIKE '%existing-secret%'`); got != 1 {
		t.Fatalf("delivery retry sms rows=%d", got)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM radcheck WHERE username=$1`, offlineUser); err != nil {
		t.Fatal(err)
	}
	if _, err := deliverySvc.RetryDelivery(ctx, orgID, recoveryCase.ID, offlineID, actorID, auth.RoleAdmin, "not provisioned", "delivery-unprovisioned"); !errors.Is(err, support.ErrConflict) {
		t.Fatalf("unprovisioned delivery error=%v", err)
	}

	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	supportSvc.WithVouchers(agents.NewService(pool, nil).WithCodeHasher(hasher))
	unusedID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO vouchers (
		id,org_id,code_hash,code_hint,package_snapshot,price_kobo,status,max_redemptions
	) VALUES ($1,$2,$3,'ABCD-****','{"name":"Hour","duration_sec":3600}',1000,'unused',1)`,
		unusedID, orgID, voucherhash.LegacyHash("UNUSEDCODE1")); err != nil {
		t.Fatal(err)
	}
	replaceCase, err := supportSvc.CreateCase(ctx, orgID, actorID, auth.RoleOwner, support.Case{
		Complaint: "Expired before first use", Details: "Never redeemed", VoucherID: &unusedID,
		ReportedAt: time.Now().UTC(), CustomerTimezone: "Africa/Lagos",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := supportSvc.ReplaceVoucher(ctx, orgID, replaceCase.ID, unusedID, actorID, auth.RoleAdmin, "admin cannot replace", "replace-admin"); !errors.Is(err, support.ErrForbidden) {
		t.Fatalf("admin replace error=%v", err)
	}
	replaced, err := supportSvc.ReplaceVoucher(ctx, orgID, replaceCase.ID, unusedID, actorID, auth.RoleOwner, "shelf life unused", "replace-unused-v1")
	if err != nil || replaced.ReplacementVoucherID == nil || replaced.CodeHint == "" || replaced.Status != "issued" {
		t.Fatalf("replace unused=%+v error=%v", replaced, err)
	}
	if strings.Contains(strings.ToLower(replaced.CodeHint), "unusedcode") {
		t.Fatalf("replacement result exposed the code: %+v", replaced)
	}
	replayedReplace, err := supportSvc.ReplaceVoucher(ctx, orgID, replaceCase.ID, unusedID, actorID, auth.RoleOwner, "retry", "replace-unused-v1")
	if err != nil || replayedReplace.ReplacementVoucherID == nil || *replayedReplace.ReplacementVoucherID != *replaced.ReplacementVoucherID {
		t.Fatalf("replace idempotency=%+v error=%v", replayedReplace, err)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM vouchers WHERE id=$1 AND status='void' AND replaced_by_voucher_id=$2`, unusedID, *replaced.ReplacementVoucherID); got != 1 {
		t.Fatalf("original void linkage rows=%d", got)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM vouchers WHERE id=$1 AND status='unused' AND replaces_voucher_id=$2`, *replaced.ReplacementVoucherID, unusedID); got != 1 {
		t.Fatalf("replacement linkage rows=%d", got)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM support_case_events WHERE case_id=$1 AND event_type='voucher.replaced' AND metadata::text ILIKE '%UNUSEDCODE%'`, replaceCase.ID); got != 0 {
		t.Fatalf("replacement events leaked a voucher code")
	}
	if _, err := supportSvc.ReplaceVoucher(ctx, orgID, recoveryCase.ID, voucherID, actorID, auth.RoleOwner, "has usage", "replace-used-v1"); !errors.Is(err, support.ErrConflict) {
		t.Fatalf("material-use replace error=%v", err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO support_policy (org_id, credit_time_dual_after_sec, refund_dual_after_kobo) VALUES ($1, 60, 1)`, orgID); err != nil {
		t.Fatal(err)
	}
	pendingCredit, err := supportSvc.Credit(ctx, orgID, recoveryCase.ID, offlineID, actorID, auth.RoleOwner, "time_seconds", 120, "goodwill above threshold", "dual-credit-v1")
	if err != nil || pendingCredit.Status != "pending_approval" || pendingCredit.ApprovalID == nil {
		t.Fatalf("dual credit=%+v error=%v", pendingCredit, err)
	}
	if _, err := supportSvc.Approve(ctx, orgID, recoveryCase.ID, *pendingCredit.ApprovalID, actorID, auth.RoleOwner, "self approve", "approve-self"); !errors.Is(err, support.ErrForbidden) {
		t.Fatalf("self-approve error=%v", err)
	}
	actor2 := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id,email,password_hash) VALUES ($1,$2,'x')`, actor2, actor2.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO org_members (org_id,user_id,role,status) VALUES ($1,$2,'owner','active')`, orgID, actor2); err != nil {
		t.Fatal(err)
	}
	approved, err := supportSvc.Approve(ctx, orgID, recoveryCase.ID, *pendingCredit.ApprovalID, actor2, auth.RoleOwner, "second owner", "approve-credit-v1")
	if err != nil || approved.NewExpiresAt == nil {
		t.Fatalf("approved credit=%+v error=%v", approved, err)
	}

	pkgID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO packages (id,org_id,name,price_kobo,duration_sec,rate_limit) VALUES ($1,$2,'Support Hour',5000,3600,'1M/1M')`, pkgID, orgID); err != nil {
		t.Fatal(err)
	}
	intentID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO payment_intents (
		id,org_id,router_id,package_id,amount_kobo,package_snapshot,paystack_reference,status,payment_intent_expires_at
	) VALUES ($1,$2,$3,$4,10000,'{}',$5,'fulfilled',NOW()+interval '1 day')`, intentID, orgID, routerID, pkgID, intentID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE support_cases SET payment_intent_id=$2 WHERE id=$1`, recoveryCase.ID, intentID); err != nil {
		t.Fatal(err)
	}
	refund, err := supportSvc.RequestRefund(ctx, orgID, recoveryCase.ID, actorID, auth.RoleOwner, intentID, 10000, "customer unused after payment", "refund-v1")
	if err != nil || refund.Status != "pending_approval" || refund.ApprovalID == nil {
		t.Fatalf("refund request=%+v error=%v", refund, err)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM finance_refunds`); got != 0 {
		t.Fatalf("support refund posted finance_refunds=%d", got)
	}
	approvedRefund, err := supportSvc.Approve(ctx, orgID, recoveryCase.ID, *refund.ApprovalID, actor2, auth.RoleOwner, "finance second owner", "approve-refund-v1")
	if err != nil || approvedRefund.Status != "awaiting_provider" || approvedRefund.RefundRequestID == nil {
		t.Fatalf("approved refund=%+v error=%v", approvedRefund, err)
	}
	if got := mustInt(t, pool, ctx, `SELECT count(*) FROM finance_refunds`); got != 0 {
		t.Fatalf("approved refund posted finance_refunds=%d", got)
	}
	decision, err := supportSvc.Timeline(ctx, orgID, replaceCase.ID, auth.RoleOwner)
	if err != nil || len(decision.Recommended) == 0 {
		t.Fatalf("replacement case recommended=%+v error=%v", decision.Recommended, err)
	}
}
