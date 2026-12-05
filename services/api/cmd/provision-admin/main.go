// Command provision-admin mints an operator tenant from a shell.
//
// It exists because self-serve signup (POST /v1/onboarding/organizations) is
// closed by default on any public host (SYNTROPY_ALLOW_SIGNUP), and the lab
// seed admin is forbidden there (config.ApplyProductionPolicy). Without this,
// a fresh locked VPS has no legal way to create its first owner.
//
// It runs the same onboard.Service.CreateOrganization the web form calls, so
// the tenant comes out identical: org + owner + sealed RADIUS secret + network
// profile + provision job. Password is read from stdin or
// SYNTROPY_PROVISION_PASSWORD and is never logged or written to a file.
//
//	docker compose --profile tools run --rm provision-admin -email ops@example.com -org "Salanium"
//	<then type the password at the prompt>
//
// Accounting reconciliation uses the same binary without changing tenant data:
//
//	provision-admin accounting reconcile --entitlement <uuid> --dry-run
//	provision-admin accounting reconcile --entitlement <uuid> --apply --reason "late Stop" --idempotency-key <key>
//
// Accounting uses SYNTROPY_WORKER_DATABASE_URL when set (BYPASSRLS) so fleet
// reports can see entitlements. Do not pass --apply until the new path is proven.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/onboard"
	"github.com/salanium/syntropy/services/api/internal/orgs"
	"github.com/salanium/syntropy/services/api/internal/platform/config"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if len(os.Args) > 1 && os.Args[1] == "accounting" {
		if err := runAccounting(os.Args[2:], os.Stdout, os.Stderr); err != nil {
			slog.Error("accounting reconciliation", "error", err)
			os.Exit(1)
		}
		return
	}
	var (
		email    = flag.String("email", "", "owner email (required)")
		orgName  = flag.String("org", "", "organization name (required)")
		owner    = flag.String("name", "", "owner display name")
		phone    = flag.String("phone", "", "owner phone")
		site     = flag.String("site", "", "name of the first site (optional)")
		country  = flag.String("country", "NG", "ISO country code")
		currency = flag.String("currency", "NGN", "currency code")
	)
	flag.Parse()

	if err := run(*email, *orgName, *owner, *phone, *site, *country, *currency); err != nil {
		slog.Error("provision-admin", "error", err)
		os.Exit(1)
	}
}

func runAccounting(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "reconcile" {
		return errors.New("usage: provision-admin accounting reconcile --entitlement <id> --dry-run")
	}
	flags := flag.NewFlagSet("accounting reconcile", flag.ContinueOnError)
	flags.SetOutput(stderr)
	entitlement := flags.String("entitlement", "", "entitlement UUID; omit for a fleet report")
	dryRun := flags.Bool("dry-run", false, "read and report without changing commercial usage")
	apply := flags.Bool("apply", false, "apply the reported reconciliation with an immutable audit")
	reason := flags.String("reason", "", "required apply reason")
	idempotencyKey := flags.String("idempotency-key", "", "required stable apply key")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if *apply && *dryRun {
		return errors.New("choose either --dry-run or --apply")
	}
	var entitlementID *uuid.UUID
	if *entitlement != "" {
		id, err := uuid.Parse(*entitlement)
		if err != nil {
			return fmt.Errorf("invalid entitlement UUID: %w", err)
		}
		entitlementID = &id
	}
	if *apply && (strings.TrimSpace(*reason) == "" || strings.TrimSpace(*idempotencyKey) == "") {
		return errors.New("--apply requires --reason and --idempotency-key")
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	// Entitlements are RLS-protected. syntropy_app sees zero rows without an
	// org GUC; the worker role has BYPASSRLS and is the same path that folds
	// usage. Tenant provisioning below keeps the app DSN.
	cfg = config.ApplyWorkerDatabaseURL(cfg, os.Getenv("SYNTROPY_WORKER_DATABASE_URL"))
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()
	var report acctsync.ReconciliationReport
	if *apply {
		report, err = acctsync.ApplyUsageReconciliation(ctx, pool, entitlementID, *reason, *idempotencyKey)
	} else {
		report, err = acctsync.ReconcileUsage(ctx, pool, entitlementID)
	}
	if err != nil {
		return fmt.Errorf("reconcile accounting: %w", err)
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

func run(email, orgName, owner, phone, site, country, currency string) error {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(orgName) == "" {
		return errors.New("-email and -org are required")
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	password, err := readPassword()
	if err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()

	kmsProvider, err := kms.NewLocalProvider(cfg.KMSMasterKey, cfg.KMSKeyID, cfg.KMSKeyVersion)
	if err != nil {
		return fmt.Errorf("kms: %w", err)
	}
	tokenSvc := auth.NewTokenService(cfg.JWTAccessSecret, cfg.JWTRefreshSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL).
		WithIssuerAudience(cfg.JWTIssuer, cfg.JWTAudience)
	authSvc := auth.NewService(pool, tokenSvc)
	orgSvc := orgs.NewService(pool, kmsProvider)
	svc := onboard.NewService(pool, kmsProvider, orgSvc, authSvc, onboard.EdgeConfig{
		PublicHost:      cfg.PublicHost,
		WGEndpoint:      cfg.WGHubEndpoint,
		WGHubPublicKey:  cfg.WGHubPublicKey,
		WGSubnet:        cfg.WGSubnet,
		RadiusHost:      cfg.RadiusHost,
		RadiusAuthPort:  cfg.RadiusAuthPort,
		RadiusAcctPort:  cfg.RadiusAcctPort,
		HubAgentURL:     cfg.HubAgentBaseURL,
		HubAgentToken:   cfg.HubAgentToken,
		RequireComplete: cfg.ProvisionStrict,
	})

	res, err := svc.CreateOrganization(ctx, onboard.CreateRequest{
		OwnerName: owner,
		Email:     email,
		Phone:     phone,
		Password:  password,
		OrgName:   orgName,
		Country:   country,
		Currency:  currency,
		FirstSite: site,
	})
	if err != nil {
		if errors.Is(err, onboard.ErrConflict) {
			return errors.New("that email or organization already exists — nothing was changed")
		}
		return fmt.Errorf("create organization: %w", err)
	}

	// The job row is org-scoped under RLS; read it in the new org's context.
	job, err := svc.GetJob(middleware.WithResolvedOrg(ctx, res.OrgID), res.JobID)
	if err != nil {
		return fmt.Errorf("tenant created but status unreadable: %w", err)
	}
	fmt.Printf("org        %s (%s)\nowner      %s\njob        %s — %s (%d%%)\n",
		res.OrgName, res.OrgID, res.Email, res.JobID, job.Status, job.Percent)
	for _, st := range job.Steps {
		fmt.Printf("  %-14s %s%s\n", st.ID, st.Status, stepDetail(st.Detail))
	}
	if job.Status != "ready" {
		fmt.Println("\nWorkspace is not ready. Fix the failed step (platform edge env), then re-run — an existing email is reported as a conflict, so finish with the provisioning UI or retry the job directly.")
	}
	fmt.Println("Password was not stored by this tool. Sign in at /login.")
	return nil
}

func stepDetail(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return " — " + s
}

// readPassword prefers SYNTROPY_PROVISION_PASSWORD (CI, one-shot compose runs)
// and otherwise prompts on stderr and reads one line from stdin, so the
// credential never appears in argv, shell history, or `docker inspect`.
func readPassword() (string, error) {
	if p := os.Getenv("SYNTROPY_PROVISION_PASSWORD"); p != "" {
		return p, nil
	}
	fmt.Fprintln(os.Stderr, "Operator password (min 10 characters), then Enter:")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	p := strings.TrimRight(line, "\r\n")
	if len(p) < 10 {
		return "", errors.New("password must be at least 10 characters")
	}
	return p, nil
}
