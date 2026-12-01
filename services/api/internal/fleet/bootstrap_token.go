package fleet

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

func hashBootstrapToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

func mintBootstrapToken() (raw string, hash []byte, err error) {
	var b [24]byte
	if _, err = rand.Read(b[:]); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(b[:])
	return raw, hashBootstrapToken(raw), nil
}

// StagedPasteCommand is the one-line portal paste: fetch the stage-1 script
// and import it in a detached :execute job so a dropped Winbox/SSH session
// does not abort the import (C1). WAN/DHCP lives in the script, not the paste
// — a factory AP-router defconf already has WAN DHCP on ether1.
func StagedPasteCommand(downloadURL, dstFile string, https bool) string {
	if dstFile == "" {
		dstFile = "syntropy-stage1.rsc"
	}
	mode, extra := "http", ""
	if https || strings.HasPrefix(downloadURL, "https://") {
		mode = "https"
		host := hostOnlyNoPort(downloadURL)
		if host == "" || host == "localhost" || netIsIP(host) {
			extra = " check-certificate=no"
		}
	}
	return fmt.Sprintf(
		`:do { /file remove [find where name~"%s"] } on-error={}; :do { /tool fetch url="%s" mode=%s dst-path=%s%s } on-error={ :put "SYNTROPY: download failed — check WAN (factory ether1 DHCP is usually enough), DNS, and the certificate" }; :if ([:len [/file find where name~"%s"]] > 0) do={ :execute script={ /import file-name=%s } file=syntropy-import-out.txt; :put "SYNTROPY: import started in the background — watch : /log print where message~\"SYNTROPY\"" } else={ :put "SYNTROPY: no file downloaded — import skipped" }`,
		dstFile, downloadURL, mode, dstFile, extra, dstFile, dstFile,
	)
}

func (s *Service) storeStagedBootstrapArtifact(
	ctx context.Context,
	orgID, routerID, actor uuid.UUID,
	rsc, pathRaw string,
	pathHash, confirmHash []byte,
) (*ZeroTouchBundle, uuid.UUID, error) {
	if pathRaw == "" || len(pathHash) == 0 || len(confirmHash) == 0 {
		return nil, uuid.Nil, fmt.Errorf("bootstrap tokens missing")
	}
	expires := time.Now().UTC().Add(BootstrapTokenTTL)
	base := trimSlash(s.apiBase)
	downloadURL := fmt.Sprintf("%s/v1/bootstrap/%s/rsc", base, pathRaw)
	https := strings.HasPrefix(downloadURL, "https://")
	zeroTouch := StagedPasteCommand(downloadURL, "syntropy-stage1.rsc", https)
	mode := "http"
	if https {
		mode = "https"
	}
	fetchOnly := fmt.Sprintf(`:do { /tool fetch url="%s" mode=%s dst-path=syntropy-stage1.rsc } on-error={ :put "SYNTROPY: download failed" }`, downloadURL, mode)

	_, _ = s.pool.Exec(ctx, `
		UPDATE router_bootstrap_artifacts SET revoked_at = NOW()
		WHERE router_id = $1 AND revoked_at IS NULL
	`, routerID)

	var (
		id        uuid.UUID
		ct, dek   []byte
		keyID     string
		keyVer    int
		rscStored = rsc
	)
	if s.kms != nil {
		if e, err := s.kms.Encrypt([]byte(rsc), kms.AAD(orgID, kms.PurposeBootstrapArtifact)); err == nil {
			ct, dek, keyID, keyVer = e.Ciphertext, e.DEKWrapped, e.KeyID, e.KeyVersion
			rscStored = ""
		}
	}
	var generation int
	if err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(generation),0)+1 FROM router_bootstrap_artifacts WHERE router_id = $1`,
		routerID).Scan(&generation); err != nil {
		generation = 1
	}
	// path_token is left NULL so the raw capability is stored only as a hash.
	err := s.pool.QueryRow(ctx, `
		INSERT INTO router_bootstrap_artifacts (
			org_id, router_id, path_token, token_hash, confirm_token_hash, mode, rsc_body,
			rsc_body_ciphertext, rsc_body_dek_wrapped, rsc_body_kms_key_id, rsc_body_key_version,
			zero_touch_cmd, download_url, expires_at, max_downloads, created_by_user_id,
			kind, generation
		) VALUES ($1,$2,NULL,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,1,$14,'seed',$15)
		RETURNING id
	`, orgID, routerID, pathHash, confirmHash, string(BootstrapModeSeed), rscStored,
		ct, dek, keyID, keyVer,
		zeroTouch, downloadURL, expires, actor, generation).Scan(&id)
	if err != nil {
		return nil, uuid.Nil, err
	}
	return &ZeroTouchBundle{
		Command:   zeroTouch,
		FetchOnly: fetchOnly,
		URL:       downloadURL,
		ExpiresAt: expires,
	}, id, nil
}

// lookupBootstrapArtifact resolves a presented download token first by SHA-256
// (staged tokens, hashed at rest) and then by the legacy plaintext path_token.
func (s *Service) lookupBootstrapArtifact(ctx context.Context, raw string) (id, orgID, routerID uuid.UUID, rsc string, ct, dek []byte, keyID *string, keyVer *int, expires time.Time, maxDL, count int, revoked *time.Time, portal string, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT id, org_id, rsc_body, rsc_body_ciphertext, rsc_body_dek_wrapped,
		       rsc_body_kms_key_id, rsc_body_key_version,
		       expires_at, max_downloads, download_count, revoked_at, portal_slug, router_id
		FROM syntropy_bootstrap_artifact_by_hash($1)
	`, hashBootstrapToken(raw)).Scan(&id, &orgID, &rsc, &ct, &dek, &keyID, &keyVer, &expires, &maxDL, &count, &revoked, &portal, &routerID)
	if err == nil {
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		// Function missing on a pre-migration database: fall through to legacy.
		if !strings.Contains(err.Error(), "does not exist") {
			return
		}
	}
	err = s.pool.QueryRow(ctx, `
		SELECT id, org_id, rsc_body, rsc_body_ciphertext, rsc_body_dek_wrapped,
		       rsc_body_kms_key_id, rsc_body_key_version,
		       expires_at, max_downloads, download_count, revoked_at, portal_slug
		FROM syntropy_bootstrap_artifact($1)
	`, raw).Scan(&id, &orgID, &rsc, &ct, &dek, &keyID, &keyVer, &expires, &maxDL, &count, &revoked, &portal)
	return
}

// ConfirmStage1Result is the flat key=value body the stage-1 script fetches.
// Always served as HTTP 200 so RouterOS /tool fetch keeps the body (same
// lesson as enroll).
type ConfirmStage1Result struct {
	Status string // ok | wait | expired | frozen
	Reason string
}

func (c ConfirmStage1Result) Body() string {
	if c.Reason != "" {
		return "status=" + c.Status + "\nreason=" + c.Reason + "\n"
	}
	return "status=" + c.Status + "\n"
}

// ConfirmStage1 is the router-polled confirm endpoint. We chose polling over
// an API-over-tunnel "remove the watchdog" push because stage 1 does not
// yet depend on the API user being reachable through a rebuilt firewall —
// /tool fetch already works (it just downloaded the script and enrolled).
// The handler itself asks the hub for a live handshake so the router does
// not have to wait for the worker tick.
func (s *Service) ConfirmStage1(ctx context.Context, raw string) (ConfirmStage1Result, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 128 {
		return ConfirmStage1Result{Status: "expired", Reason: "invalid"}, nil
	}
	var (
		id, orgID, routerID uuid.UUID
		expires             time.Time
		revoked             *time.Time
		prov                *string
		hs                  *time.Time
		status              *string
		pub                 *string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, router_id, expires_at, revoked_at,
		       provision_status, last_handshake_at, status, wg_public_key
		FROM syntropy_bootstrap_confirm($1)
	`, hashBootstrapToken(raw)).Scan(&id, &orgID, &routerID, &expires, &revoked, &prov, &hs, &status, &pub)
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfirmStage1Result{Status: "expired", Reason: "unknown"}, nil
	}
	if err != nil {
		return ConfirmStage1Result{}, err
	}
	if bootstrapFrozen(routerID) {
		return ConfirmStage1Result{Status: "frozen", Reason: "BOOTSTRAP_FROZEN"}, ErrBootstrapFrozen
	}
	if revoked != nil {
		return ConfirmStage1Result{Status: "expired", Reason: "revoked"}, nil
	}
	// Confirm lives longer than the download token so a slow DHCP/enroll
	// still has a window; the row's expires_at is the download TTL, so we
	// allow ConfirmTokenTTL from the same timestamp by adding the difference.
	confirmUntil := expires.Add(ConfirmTokenTTL - BootstrapTokenTTL)
	if time.Now().UTC().After(confirmUntil) {
		return ConfirmStage1Result{Status: "expired", Reason: "expired"}, nil
	}
	if prov != nil {
		switch *prov {
		case ProvisionStatusConnected, ProvisionStatusConfiguring, ProvisionStatusReady:
			return ConfirmStage1Result{Status: "ok"}, nil
		}
	}

	live := false
	if hs != nil && time.Since(*hs) < 3*time.Minute {
		live = true
	}
	if !live && s.hub != nil && s.hub.Enabled() && pub != nil && *pub != "" {
		if peers, lerr := s.hub.ListLivePeers(ctx); lerr == nil {
			for _, p := range peers {
				if p.PublicKey == *pub && p.LastHandshakeAt != nil && time.Since(*p.LastHandshakeAt) < 3*time.Minute {
					live = true
					_, _ = s.pool.Exec(ctx, `
						UPDATE routers SET last_handshake_at = $2, status = 'online', updated_at = NOW()
						WHERE id = $1
					`, routerID, *p.LastHandshakeAt)
					break
				}
			}
		}
	}
	if !live {
		return ConfirmStage1Result{Status: "wait", Reason: "no handshake yet"}, nil
	}
	if err := s.MarkStage1Connected(ctx, orgID, routerID); err != nil && !errors.Is(err, ErrBootstrapFrozen) {
		return ConfirmStage1Result{}, err
	}
	return ConfirmStage1Result{Status: "ok"}, nil
}
