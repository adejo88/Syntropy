package identity

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// LinkDirectory reads identity_links. An implementation must not insert a row.
type LinkDirectory interface {
	UserID(ctx context.Context, subject string) (uuid.UUID, error)
	Linked(ctx context.Context, userID uuid.UUID) (bool, error)
	// Subject is the Authula user id for a Syntropy user. Unknown is ErrNotLinked.
	Subject(ctx context.Context, userID uuid.UUID) (string, error)
}

// AccountProvisioner creates the Authula account for a password Syntropy already accepted.
type AccountProvisioner interface {
	EnsureAccount(ctx context.Context, email, password string) (string, error)
}

// LinkBinder inserts one identity_links row.
type LinkBinder interface {
	Bind(ctx context.Context, userID uuid.UUID, subject string) error
}

// StaffVerifier reads a Syntropy membership. It does not mint a token.
type StaffVerifier interface {
	VerifyStaff(ctx context.Context, cmd LoginCommand) (Principal, error)
}

// Memberships loads the Syntropy organization for a person Authula authenticated.
type Memberships interface {
	Membership(ctx context.Context, userID uuid.UUID, allowPlat bool) (Principal, error)
}

// LoginRecorder stamps last_login_at. Implementations ignore their own errors.
type LoginRecorder interface {
	RecordLogin(ctx context.Context, userID uuid.UUID)
}

// StaffSession is the Syntropy organization bound to one Authula session id.
type StaffSession struct {
	SessionID string
	UserID    uuid.UUID
	OrgID     uuid.UUID
	Role      string
	Plat      bool
}

// SessionDirectory stores and reloads that organization. Load returns
// ErrInvalidCredentials when the membership is no longer active.
// Delete of a missing row succeeds. Rebind refuses a session that is not
// already stored for that user.
type SessionDirectory interface {
	Save(ctx context.Context, row StaffSession) error
	Load(ctx context.Context, sessionID string) (StaffSession, error)
	Delete(ctx context.Context, sessionID string) error
	DeleteUser(ctx context.Context, userID uuid.UUID) error
	DeleteOrg(ctx context.Context, userID, orgID uuid.UUID) error
	SessionIDsForOrg(ctx context.Context, userID, orgID uuid.UUID) ([]string, error)
	Rebind(ctx context.Context, sessionID string, userID, orgID uuid.UUID, role string) (StaffSession, error)
}

// MembershipRole is the live role in one organization. It does not mint a token.
type MembershipRole interface {
	RoleIn(ctx context.Context, userID, orgID uuid.UUID) (string, error)
}

// SessionEnder revokes Authula sessions for a subject. It does not delete the
// Authula user. EndSession of a missing session succeeds.
type SessionEnder interface {
	EndSubject(ctx context.Context, subject string) error
	EndSession(ctx context.Context, subject, sessionID string) error
}

// Agreement is the result of a shadow password check. It does not carry a password.
type Agreement struct {
	UserID uuid.UUID
	Match  bool
}

// AgreementLog records whether the local and Authula password checks agreed.
type AgreementLog interface {
	Record(Agreement)
}

// DispatchConfig selects a validator by JWT alg and iss.
// Staff login, refresh, logout, switch, and revoke use Authula. An unknown
// email or a missing identity_links row fails closed and does not create an
// Authula user. Agent access tokens stay on the local parser. Support is a
// Syntropy grant, not a second access token.
type DispatchConfig struct {
	Local         Provider
	Authula       Provider
	Links         LinkDirectory
	Users         UserDirectory
	Agreements    AgreementLog
	Provision     AccountProvisioner
	Binder        LinkBinder
	Verifier      StaffVerifier
	Members       Memberships
	Sessions      SessionDirectory
	Roles         MembershipRole
	Ender         SessionEnder
	LocalIssuer   string
	AuthulaIssuer string
	Shadow        bool
	UseAuthula    bool
	AuthulaOnly   bool
	RejectEdDSA   bool
}

// Dispatch is an identity.Provider.
type Dispatch struct {
	local         Provider
	authula       Provider
	links         LinkDirectory
	users         UserDirectory
	agreements    AgreementLog
	provision     AccountProvisioner
	binder        LinkBinder
	verifier      StaffVerifier
	members       Memberships
	sessions      SessionDirectory
	roles         MembershipRole
	ender         SessionEnder
	localIssuer   string
	authulaIssuer string
	shadow        bool
	useAuthula    bool
	authulaOnly   bool
	rejectEdDSA   bool
}

// NewDispatch builds a dispatcher. Empty issuers fail closed on ValidateAccess.
func NewDispatch(cfg DispatchConfig) *Dispatch {
	return &Dispatch{
		local:         cfg.Local,
		authula:       cfg.Authula,
		links:         cfg.Links,
		users:         cfg.Users,
		agreements:    cfg.Agreements,
		provision:     cfg.Provision,
		binder:        cfg.Binder,
		verifier:      cfg.Verifier,
		members:       cfg.Members,
		sessions:      cfg.Sessions,
		roles:         cfg.Roles,
		ender:         cfg.Ender,
		localIssuer:   cfg.LocalIssuer,
		authulaIssuer: cfg.AuthulaIssuer,
		shadow:        cfg.Shadow,
		useAuthula:    cfg.UseAuthula,
		authulaOnly:   cfg.AuthulaOnly,
		rejectEdDSA:   cfg.RejectEdDSA,
	}
}

var _ Provider = (*Dispatch)(nil)

// Login signs a linked staff user in with Authula. An unknown email, a missing
// link, and a provider failure do not create an Authula user and do not mint a
// local session.
func (d *Dispatch) Login(ctx context.Context, cmd LoginCommand) (Session, error) {
	if d == nil || d.authula == nil || d.users == nil || d.links == nil {
		return Session{}, ErrProviderUnavailable
	}
	user, err := d.users.Find(ctx, cmd.Email)
	if err != nil {
		if errors.Is(err, ErrNotLinked) {
			return Session{}, ErrInvalidCredentials
		}
		return Session{}, err
	}
	linked, err := d.links.Linked(ctx, user.ID)
	if err != nil {
		return Session{}, err
	}
	if !linked {
		return Session{}, ErrInvalidCredentials
	}
	sess, err := d.authula.Login(ctx, cmd)
	if err != nil {
		return Session{}, err
	}
	return d.remember(ctx, sess, cmd.AllowPlat)
}

func (d *Dispatch) remember(ctx context.Context, sess Session, allowPlat bool) (Session, error) {
	if d.members != nil {
		staff, err := d.members.Membership(ctx, sess.Principal.UserID, allowPlat)
		if err != nil {
			return Session{}, err
		}
		sess.Principal.OrgID = staff.OrgID
		sess.Principal.Role = staff.Role
		sess.Principal.Plat = staff.Plat
		if staff.Email != "" {
			sess.Principal.Email = staff.Email
		}
	}
	if d.sessions != nil {
		if sess.Principal.SessionID == "" || sess.Principal.OrgID == uuid.Nil {
			return Session{}, ErrProviderUnavailable
		}
		if err := d.sessions.Save(ctx, StaffSession{
			SessionID: sess.Principal.SessionID,
			UserID:    sess.Principal.UserID,
			OrgID:     sess.Principal.OrgID,
			Role:      sess.Principal.Role,
			Plat:      sess.Principal.Plat,
		}); err != nil {
			return Session{}, err
		}
	}
	if rec, ok := d.local.(LoginRecorder); ok {
		rec.RecordLogin(ctx, sess.Principal.UserID)
	}
	return sess, nil
}

// Refresh accepts an Authula EdDSA refresh token. Any other token is rejected.
func (d *Dispatch) Refresh(ctx context.Context, cmd RefreshCommand) (Session, error) {
	if d == nil || d.authula == nil {
		return Session{}, ErrProviderUnavailable
	}
	if tokenAlg(cmd.RefreshToken) != "EdDSA" {
		return Session{}, ErrInvalidRefresh
	}
	sess, err := d.authula.Refresh(ctx, cmd)
	if err != nil {
		return Session{}, err
	}
	return d.rememberRefresh(ctx, cmd, sess)
}

func (d *Dispatch) rememberRefresh(ctx context.Context, cmd RefreshCommand, sess Session) (Session, error) {
	if d.sessions == nil {
		return sess, nil
	}
	prevID := unverifiedClaim(cmd.RefreshToken, "session_id")
	row, err := d.sessions.Load(ctx, prevID)
	if err != nil {
		return d.remember(ctx, sess, cmd.AllowPlat)
	}
	row.SessionID = sess.Principal.SessionID
	row.UserID = sess.Principal.UserID
	if d.members != nil {
		if staff, merr := d.members.Membership(ctx, sess.Principal.UserID, cmd.AllowPlat); merr == nil {
			row.Plat = staff.Plat
		}
	}
	sess.Principal.OrgID = row.OrgID
	sess.Principal.Role = row.Role
	sess.Principal.Plat = row.Plat
	if err := d.sessions.Save(ctx, row); err != nil {
		return Session{}, err
	}
	return sess, nil
}

// Logout ends an Authula refresh token and deletes that identity_sessions row.
// An empty token is an access-only logout. Any other token is rejected.
func (d *Dispatch) Logout(ctx context.Context, refreshToken string) error {
	if d == nil || d.authula == nil {
		return ErrProviderUnavailable
	}
	if strings.TrimSpace(refreshToken) == "" {
		return nil
	}
	if tokenAlg(refreshToken) != "EdDSA" {
		return ErrInvalidRefresh
	}
	if err := d.authula.Logout(ctx, refreshToken); err != nil {
		return err
	}
	if d.sessions == nil {
		return nil
	}
	sessionID := unverifiedClaim(refreshToken, "session_id")
	if sessionID == "" {
		return nil
	}
	return d.sessions.Delete(ctx, sessionID)
}

// ValidateAccess sends HS256 with the Syntropy issuer to the local parser and
// EdDSA with the Authula issuer to Authula. Any other pair fails closed.
// A failure from the chosen validator is returned as-is. The other key is not tried.
func (d *Dispatch) ValidateAccess(ctx context.Context, raw string) (Principal, error) {
	if d == nil {
		return Principal{}, ErrProviderUnavailable
	}
	route, err := tokenRoute(raw, d.localIssuer, d.authulaIssuer)
	if err != nil {
		return Principal{}, err
	}
	switch route {
	case routeLocal:
		if d.local == nil {
			return Principal{}, ErrProviderUnavailable
		}
		principal, err := d.local.ValidateAccess(ctx, raw)
		if err != nil {
			return Principal{}, err
		}
		if principal.Typ == "agent" {
			return principal, nil
		}
		return Principal{}, ErrInvalidCredentials
	case routeAuthula:
		if d.authula == nil {
			return Principal{}, ErrProviderUnavailable
		}
		principal, err := d.authula.ValidateAccess(ctx, raw)
		if err != nil || d.sessions == nil {
			return principal, err
		}
		row, err := d.sessions.Load(ctx, principal.SessionID)
		if err != nil {
			return Principal{}, err
		}
		principal.OrgID = row.OrgID
		principal.Role = row.Role
		principal.Plat = row.Plat
		return principal, nil
	default:
		return Principal{}, ErrInvalidCredentials
	}
}

// SwitchOrganization keeps an EdDSA access token and rebinds its session row.
// Plat stays false. A non-EdDSA staff token is rejected.
func (d *Dispatch) SwitchOrganization(ctx context.Context, cmd SwitchCommand) (Session, error) {
	if d == nil {
		return Session{}, ErrProviderUnavailable
	}
	if tokenAlg(cmd.AccessToken) != "EdDSA" {
		return Session{}, ErrInvalidCredentials
	}
	return d.switchEdDSA(ctx, cmd)
}

func (d *Dispatch) switchEdDSA(ctx context.Context, cmd SwitchCommand) (Session, error) {
	sessionID := strings.TrimSpace(cmd.SessionID)
	if sessionID == "" {
		sessionID = unverifiedClaim(cmd.AccessToken, "session_id")
	}
	if sessionID == "" || d.sessions == nil || d.roles == nil {
		return Session{}, ErrProviderUnavailable
	}
	role, err := d.roles.RoleIn(ctx, cmd.UserID, cmd.OrgID)
	if err != nil {
		return Session{}, err
	}
	row, err := d.sessions.Rebind(ctx, sessionID, cmd.UserID, cmd.OrgID, role)
	if err != nil {
		return Session{}, err
	}
	return Session{
		AccessToken: cmd.AccessToken,
		ExpiresIn:   accessExpiresIn(cmd.AccessToken),
		Principal: Principal{
			Provider:  ProviderAuthula,
			UserID:    cmd.UserID,
			OrgID:     row.OrgID,
			Role:      row.Role,
			Email:     cmd.Email,
			Typ:       "member",
			Plat:      false,
			SessionID: sessionID,
		},
	}, nil
}

// RevokeUser ends every Authula session for a linked user and deletes that
// user's identity_sessions rows. The Authula user record stays.
func (d *Dispatch) RevokeUser(ctx context.Context, userID uuid.UUID) error {
	if d == nil {
		return ErrProviderUnavailable
	}
	if err := d.endLinkedUser(ctx, userID); err != nil {
		return err
	}
	if d.sessions == nil {
		return nil
	}
	return d.sessions.DeleteUser(ctx, userID)
}

// RevokeMembership ends the Authula sessions bound to one organization and
// deletes those identity_sessions rows. It does not delete the Authula user.
func (d *Dispatch) RevokeMembership(ctx context.Context, userID, orgID uuid.UUID) error {
	if d == nil {
		return ErrProviderUnavailable
	}
	return d.endLinkedOrg(ctx, userID, orgID)
}

func (d *Dispatch) endLinkedUser(ctx context.Context, userID uuid.UUID) error {
	linked, subject, err := d.linkedSubject(ctx, userID)
	if err != nil || !linked {
		return err
	}
	if d.ender == nil {
		return ErrProviderUnavailable
	}
	return d.ender.EndSubject(ctx, subject)
}

func (d *Dispatch) endLinkedOrg(ctx context.Context, userID, orgID uuid.UUID) error {
	linked, subject, err := d.linkedSubject(ctx, userID)
	if err != nil {
		return err
	}
	if d.sessions == nil {
		return ErrProviderUnavailable
	}
	if linked {
		if d.ender == nil {
			return ErrProviderUnavailable
		}
		ids, err := d.sessions.SessionIDsForOrg(ctx, userID, orgID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := d.ender.EndSession(ctx, subject, id); err != nil {
				return err
			}
		}
	}
	return d.sessions.DeleteOrg(ctx, userID, orgID)
}

func (d *Dispatch) linkedSubject(ctx context.Context, userID uuid.UUID) (bool, string, error) {
	if d.links == nil {
		return false, "", ErrProviderUnavailable
	}
	linked, err := d.links.Linked(ctx, userID)
	if err != nil {
		return false, "", err
	}
	if !linked {
		return false, "", nil
	}
	subject, err := d.links.Subject(ctx, userID)
	if errors.Is(err, ErrNotLinked) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	if strings.TrimSpace(subject) == "" {
		return false, "", ErrProviderUnavailable
	}
	return true, subject, nil
}

// StartStepUp is not a staff session. Authula TOTP is the authenticator.
func (d *Dispatch) StartStepUp(context.Context, StepUpCommand) (StepUp, error) {
	return StepUp{}, ErrStepUpUnsupported
}

// VerifyStepUp is not a staff session.
func (d *Dispatch) VerifyStepUp(context.Context, StepUpCommand) (StepUp, error) {
	return StepUp{}, ErrStepUpUnsupported
}

// UserIDBySubject reads the link table. It does not call Authula.
func (d *Dispatch) UserIDBySubject(ctx context.Context, subject string) (uuid.UUID, error) {
	if d == nil || d.links == nil {
		return uuid.Nil, ErrNotLinked
	}
	return d.links.UserID(ctx, subject)
}

const (
	routeLocal   = "local"
	routeAuthula = "authula"
)

// tokenRoute looks at alg and iss only. It does not check a signature.
func tokenRoute(raw, localIssuer, authulaIssuer string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || localIssuer == "" || localIssuer == authulaIssuer {
		return "", ErrInvalidCredentials
	}
	parser := jwt.NewParser()
	tok, _, err := parser.ParseUnverified(raw, jwt.MapClaims{})
	if err != nil || tok == nil {
		return "", ErrInvalidCredentials
	}
	alg, _ := tok.Header["alg"].(string)
	claims, _ := tok.Claims.(jwt.MapClaims)
	iss, _ := claims["iss"].(string)
	switch {
	case alg == "HS256" && iss == localIssuer:
		return routeLocal, nil
	case alg == "EdDSA" && authulaIssuer != "" && iss == authulaIssuer:
		return routeAuthula, nil
	default:
		return "", ErrInvalidCredentials
	}
}

// tokenAlg reads the unverified JWT alg. A value that is not a JWT is empty.
func unverifiedClaim(raw, key string) string {
	raw = strings.TrimSpace(raw)
	tok, _, err := jwt.NewParser().ParseUnverified(raw, jwt.MapClaims{})
	if err != nil || tok == nil {
		return ""
	}
	claims, _ := tok.Claims.(jwt.MapClaims)
	value, _ := claims[key].(string)
	return value
}

func accessExpiresIn(raw string) int {
	tok, _, err := jwt.NewParser().ParseUnverified(strings.TrimSpace(raw), jwt.MapClaims{})
	if err != nil || tok == nil {
		return 0
	}
	claims, _ := tok.Claims.(jwt.MapClaims)
	exp, ok := claims["exp"].(float64)
	if !ok || exp <= 0 {
		return 0
	}
	left := int(exp) - int(time.Now().Unix())
	if left < 0 {
		return 0
	}
	return left
}

func tokenAlg(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	tok, _, err := jwt.NewParser().ParseUnverified(raw, jwt.MapClaims{})
	if err != nil || tok == nil {
		return ""
	}
	alg, _ := tok.Header["alg"].(string)
	return alg
}
