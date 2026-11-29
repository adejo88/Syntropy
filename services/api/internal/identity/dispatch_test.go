package identity

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestDispatchSessionMethodsDoNotUseTheLocalIssuer(t *testing.T) {
	local := &stubProvider{session: Session{AccessToken: "local-access"}}
	authula := &stubProvider{}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, Links: &memLinks{}, Sessions: &memSessions{},
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	ctx := context.Background()
	if _, err := d.Refresh(ctx, RefreshCommand{RefreshToken: "r"}); !errors.Is(err, ErrInvalidRefresh) || local.refreshN != 0 || authula.refreshN != 0 {
		t.Fatalf("refresh err=%v local=%d authula=%d", err, local.refreshN, authula.refreshN)
	}
	if err := d.Logout(ctx, "r"); !errors.Is(err, ErrInvalidRefresh) || local.logoutN != 0 || authula.logoutN != 0 {
		t.Fatalf("logout err=%v", err)
	}
	if _, err := d.SwitchOrganization(ctx, SwitchCommand{AccessToken: "legacy"}); !errors.Is(err, ErrInvalidCredentials) || local.switchN != 0 {
		t.Fatalf("switch err=%v local=%d", err, local.switchN)
	}
	if err := d.RevokeUser(ctx, uuid.New()); err != nil || local.revokeUserN != 0 {
		t.Fatalf("revoke user err=%v local=%d", err, local.revokeUserN)
	}
	if err := d.RevokeMembership(ctx, uuid.New(), uuid.New()); err != nil || local.revokeMemberN != 0 {
		t.Fatalf("revoke membership err=%v local=%d", err, local.revokeMemberN)
	}
	if _, err := d.StartStepUp(ctx, StepUpCommand{}); !errors.Is(err, ErrStepUpUnsupported) || local.stepN != 0 || authula.stepN != 0 {
		t.Fatal("start step-up")
	}
	if _, err := d.VerifyStepUp(ctx, StepUpCommand{}); !errors.Is(err, ErrStepUpUnsupported) || authula.stepN != 0 {
		t.Fatal("verify step-up")
	}
}

func TestUserIDBySubjectDoesNotCallAuthula(t *testing.T) {
	userID := uuid.New()
	authula := &stubProvider{}
	links := &memLinks{bySubject: map[string]uuid.UUID{"sub-1": userID}}
	d := NewDispatch(DispatchConfig{Local: &stubProvider{}, Authula: authula, Links: links})
	got, err := d.UserIDBySubject(context.Background(), "sub-1")
	if err != nil || got != userID || authula.subjectN != 0 {
		t.Fatalf("got %s err=%v authula=%d", got, err, authula.subjectN)
	}
	if _, err = d.UserIDBySubject(context.Background(), "missing"); !errors.Is(err, ErrNotLinked) {
		t.Fatal(err)
	}
}

type memLinks struct {
	bySubject map[string]uuid.UUID
	subjectOf map[uuid.UUID]string
	linked    map[uuid.UUID]bool
	err       error
	userN     int
	bindN     int
	bindErr   error
	bound     string
}

func (m *memLinks) UserID(_ context.Context, subject string) (uuid.UUID, error) {
	m.userN++
	if m.err != nil {
		return uuid.Nil, m.err
	}
	id, ok := m.bySubject[subject]
	if !ok {
		return uuid.Nil, ErrNotLinked
	}
	return id, nil
}

func (m *memLinks) Linked(_ context.Context, userID uuid.UUID) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	return m.linked[userID], nil
}

func (m *memLinks) Subject(_ context.Context, userID uuid.UUID) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	subject, ok := m.subjectOf[userID]
	if !ok || subject == "" {
		return "", ErrNotLinked
	}
	return subject, nil
}

func (m *memLinks) Bind(_ context.Context, userID uuid.UUID, subject string) error {
	m.bindN++
	if m.bindErr != nil {
		return m.bindErr
	}
	if m.linked == nil {
		m.linked = map[uuid.UUID]bool{}
	}
	m.linked[userID] = true
	m.bound = subject
	return nil
}

type memProvision struct {
	subject string
	email   string
	err     error
	n       int
}

func (m *memProvision) EnsureAccount(_ context.Context, email, password string) (string, error) {
	m.n++
	m.email = email
	if password == "" || m.err != nil {
		if m.err != nil {
			return "", m.err
		}
		return "", ErrInvalidCredentials
	}
	return m.subject, nil
}

type memStaff struct {
	principal Principal
	err       error
	verifyN   int
	memberN   int
}

func (m *memStaff) VerifyStaff(context.Context, LoginCommand) (Principal, error) {
	m.verifyN++
	if m.err != nil {
		return Principal{}, m.err
	}
	return m.principal, nil
}

func (m *memStaff) Membership(context.Context, uuid.UUID, bool) (Principal, error) {
	m.memberN++
	if m.err != nil {
		return Principal{}, m.err
	}
	return m.principal, nil
}

type memSessions struct {
	saved StaffSession
	loads map[string]StaffSession
	err   error
}

func (m *memSessions) Save(_ context.Context, row StaffSession) error {
	if m.err != nil {
		return m.err
	}
	m.saved = row
	if m.loads == nil {
		m.loads = map[string]StaffSession{}
	}
	m.loads[row.SessionID] = row
	return nil
}

func (m *memSessions) Load(_ context.Context, sessionID string) (StaffSession, error) {
	if m.err != nil {
		return StaffSession{}, m.err
	}
	row, ok := m.loads[sessionID]
	if !ok {
		return StaffSession{}, ErrInvalidCredentials
	}
	return row, nil
}

func (m *memSessions) Delete(_ context.Context, sessionID string) error {
	if m.err != nil {
		return m.err
	}
	delete(m.loads, sessionID)
	return nil
}

func (m *memSessions) DeleteUser(_ context.Context, userID uuid.UUID) error {
	if m.err != nil {
		return m.err
	}
	for id, row := range m.loads {
		if row.UserID == userID {
			delete(m.loads, id)
		}
	}
	return nil
}

func (m *memSessions) DeleteOrg(_ context.Context, userID, orgID uuid.UUID) error {
	if m.err != nil {
		return m.err
	}
	for id, row := range m.loads {
		if row.UserID == userID && row.OrgID == orgID {
			delete(m.loads, id)
		}
	}
	return nil
}

func (m *memSessions) SessionIDsForOrg(_ context.Context, userID, orgID uuid.UUID) ([]string, error) {
	if m.err != nil {
		return nil, m.err
	}
	var ids []string
	for id, row := range m.loads {
		if row.UserID == userID && row.OrgID == orgID {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (m *memSessions) Rebind(_ context.Context, sessionID string, userID, orgID uuid.UUID, role string) (StaffSession, error) {
	if m.err != nil {
		return StaffSession{}, m.err
	}
	row, ok := m.loads[sessionID]
	if !ok || row.UserID != userID {
		return StaffSession{}, ErrInvalidCredentials
	}
	row.OrgID = orgID
	row.Role = role
	row.Plat = false
	m.loads[sessionID] = row
	m.saved = row
	return row, nil
}

type memLog struct {
	items []Agreement
}

func (m *memLog) Record(a Agreement) { m.items = append(m.items, a) }

type stubProvider struct {
	session       Session
	principal     Principal
	loginErr      error
	refreshErr    error
	validateErr   error
	subject       uuid.UUID
	subjectErr    error
	loginN        int
	refreshN      int
	logoutN       int
	validateN     int
	switchN       int
	revokeUserN   int
	revokeMemberN int
	stepN         int
	subjectN      int
	blockValidate bool
}

func (s *stubProvider) Login(context.Context, LoginCommand) (Session, error) {
	s.loginN++
	if s.loginErr != nil {
		return Session{}, s.loginErr
	}
	return s.session, nil
}

func (s *stubProvider) Refresh(context.Context, RefreshCommand) (Session, error) {
	s.refreshN++
	if s.refreshErr != nil {
		return Session{}, s.refreshErr
	}
	return s.session, nil
}

func (s *stubProvider) Logout(context.Context, string) error {
	s.logoutN++
	return nil
}

func (s *stubProvider) ValidateAccess(context.Context, string) (Principal, error) {
	if s.blockValidate {
		return Principal{}, errors.New("wrong validator")
	}
	s.validateN++
	if s.validateErr != nil {
		return Principal{}, s.validateErr
	}
	return s.principal, nil
}

func (s *stubProvider) SwitchOrganization(context.Context, SwitchCommand) (Session, error) {
	s.switchN++
	return s.session, nil
}

func (s *stubProvider) RevokeUser(context.Context, uuid.UUID) error {
	s.revokeUserN++
	return nil
}

func (s *stubProvider) RevokeMembership(context.Context, uuid.UUID, uuid.UUID) error {
	s.revokeMemberN++
	return nil
}

func (s *stubProvider) StartStepUp(context.Context, StepUpCommand) (StepUp, error) {
	s.stepN++
	return StepUp{}, ErrStepUpUnsupported
}

func (s *stubProvider) VerifyStepUp(context.Context, StepUpCommand) (StepUp, error) {
	s.stepN++
	return StepUp{}, ErrStepUpUnsupported
}

func TestFlagLocalKeepsLinkedUserOnBcrypt(t *testing.T) {
	userID := uuid.New()
	local := &stubProvider{session: Session{AccessToken: "local-access", Principal: Principal{UserID: userID}}}
	authula := &stubProvider{session: Session{AccessToken: "authula-access"}}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, Users: &memUsers{byEmail: map[string]DirectoryUser{
			"linked@example.com": {ID: userID},
		}},
		Links:       &memLinks{linked: map[uuid.UUID]bool{userID: true}},
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	got, err := d.Login(context.Background(), LoginCommand{Email: "linked@example.com", Password: "secret"})
	if err != nil || got.AccessToken != "authula-access" || authula.loginN != 1 || local.loginN != 0 {
		t.Fatalf("linked login %+v err=%v local=%d authula=%d", got, err, local.loginN, authula.loginN)
	}
}

func TestFlagAuthulaRoutesLinkedLogin(t *testing.T) {
	userID := uuid.New()
	local := &stubProvider{session: Session{AccessToken: "local-access", Principal: Principal{UserID: userID}}}
	authula := &stubProvider{session: Session{AccessToken: "authula-access", Principal: Principal{Provider: ProviderAuthula, UserID: userID}}}
	users := &memUsers{byEmail: map[string]DirectoryUser{
		"linked@example.com":   {ID: userID},
		"totp@example.com":     {ID: userID, LocalTOTP: true},
		"unlinked@example.com": {ID: uuid.New()},
	}}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, Users: users, UseAuthula: true, Shadow: true,
		Links:       &memLinks{linked: map[uuid.UUID]bool{userID: true}},
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	ctx := context.Background()
	got, err := d.Login(ctx, LoginCommand{Email: "linked@example.com", Password: "secret"})
	if err != nil || got.AccessToken != "authula-access" || local.loginN != 0 || authula.loginN != 1 {
		t.Fatalf("linked %+v err=%v local=%d authula=%d", got, err, local.loginN, authula.loginN)
	}
	if _, err = d.Login(ctx, LoginCommand{Email: "unknown@example.com", Password: "secret"}); !errors.Is(err, ErrInvalidCredentials) || authula.loginN != 1 || local.loginN != 0 {
		t.Fatalf("unknown err=%v local=%d authula=%d", err, local.loginN, authula.loginN)
	}
	if _, err = d.Login(ctx, LoginCommand{Email: "unlinked@example.com", Password: "secret"}); !errors.Is(err, ErrInvalidCredentials) || authula.loginN != 1 || local.loginN != 0 {
		t.Fatalf("unlinked err=%v local=%d authula=%d", err, local.loginN, authula.loginN)
	}
	got, err = d.Login(ctx, LoginCommand{Email: "totp@example.com", Password: "secret", TOTPCode: "123456"})
	if err != nil || got.AccessToken != "authula-access" || authula.loginN != 2 || local.loginN != 0 {
		t.Fatalf("linked totp user %+v err=%v local=%d authula=%d", got, err, local.loginN, authula.loginN)
	}
}

func TestFlagAuthulaLinksStaffOnLogin(t *testing.T) {
	userID := uuid.New()
	orgID := uuid.New()
	local := &stubProvider{session: Session{AccessToken: "local-access"}}
	authula := &stubProvider{session: Session{
		AccessToken: "authula-access",
		Principal:   Principal{Provider: ProviderAuthula, UserID: userID, SessionID: "sess-1", Typ: "member"},
	}}
	links := &memLinks{linked: map[uuid.UUID]bool{}}
	provision := &memProvision{subject: "subject-1"}
	staff := &memStaff{principal: Principal{UserID: userID, OrgID: orgID, Role: "owner", Email: "staff@example.com", Plat: true}}
	sessions := &memSessions{}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, Users: &memUsers{byEmail: map[string]DirectoryUser{
			"staff@example.com": {ID: userID},
		}},
		Links: links, Provision: provision, Binder: links, Verifier: staff, Members: staff, Sessions: sessions,
		UseAuthula: true, LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	_, err := d.Login(context.Background(), LoginCommand{Email: "staff@example.com", Password: "secret", AllowPlat: true})
	if !errors.Is(err, ErrInvalidCredentials) || local.loginN != 0 || authula.loginN != 0 || provision.n != 0 || links.bindN != 0 {
		t.Fatalf("unlinked login err=%v local=%d authula=%d provision=%d bind=%d", err, local.loginN, authula.loginN, provision.n, links.bindN)
	}
}

func TestFlagAuthulaDoesNotLinkABadPassword(t *testing.T) {
	userID := uuid.New()
	local := &stubProvider{}
	authula := &stubProvider{}
	links := &memLinks{linked: map[uuid.UUID]bool{}}
	provision := &memProvision{subject: "subject-1"}
	staff := &memStaff{err: ErrInvalidCredentials}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, Users: &memUsers{byEmail: map[string]DirectoryUser{
			"staff@example.com": {ID: userID},
		}},
		Links: links, Provision: provision, Binder: links, Verifier: staff,
		UseAuthula: true, LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	_, err := d.Login(context.Background(), LoginCommand{Email: "staff@example.com", Password: "wrong"})
	if !errors.Is(err, ErrInvalidCredentials) || provision.n != 0 || links.bindN != 0 || authula.loginN != 0 || local.loginN != 0 {
		t.Fatalf("err=%v provision=%d bind=%d authula=%d local=%d", err, provision.n, links.bindN, authula.loginN, local.loginN)
	}
}

func TestAuthulaAccessCarriesSyntropyOrg(t *testing.T) {
	orgID := uuid.New()
	userID := uuid.New()
	authula := &stubProvider{principal: Principal{Provider: ProviderAuthula, UserID: userID, SessionID: "sess-9", Typ: "member"}}
	sessions := &memSessions{loads: map[string]StaffSession{
		"sess-9": {SessionID: "sess-9", UserID: userID, OrgID: orgID, Role: "admin", Plat: false},
	}}
	d := NewDispatch(DispatchConfig{
		Local: &stubProvider{}, Authula: authula, Sessions: sessions,
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	got, err := d.ValidateAccess(context.Background(), unsignedToken("EdDSA", "authula"))
	if err != nil || got.OrgID != orgID || got.Role != "admin" || got.Plat || got.UserID != userID {
		t.Fatalf("principal %+v err=%v", got, err)
	}
}

func TestFlagAuthulaDoesNotFallThroughWhenProviderIsDown(t *testing.T) {
	userID := uuid.New()
	local := &stubProvider{session: Session{AccessToken: "local-access"}}
	authula := &stubProvider{loginErr: ErrProviderUnavailable}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, UseAuthula: true,
		Users:       &memUsers{byEmail: map[string]DirectoryUser{"linked@example.com": {ID: userID}}},
		Links:       &memLinks{linked: map[uuid.UUID]bool{userID: true}},
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	_, err := d.Login(context.Background(), LoginCommand{Email: "linked@example.com", Password: "secret"})
	if !errors.Is(err, ErrProviderUnavailable) || local.loginN != 0 || strings.Contains(err.Error(), "dial") {
		t.Fatalf("err=%v local=%d", err, local.loginN)
	}

	d.authula = nil
	_, err = d.Login(context.Background(), LoginCommand{Email: "linked@example.com", Password: "secret"})
	if !errors.Is(err, ErrProviderUnavailable) || local.loginN != 0 {
		t.Fatalf("nil adapter err=%v local=%d", err, local.loginN)
	}

	lookup := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, UseAuthula: true,
		Users:       &memUsers{err: ErrProviderUnavailable},
		Links:       &memLinks{},
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	_, err = lookup.Login(context.Background(), LoginCommand{Email: "linked@example.com", Password: "secret"})
	if !errors.Is(err, ErrProviderUnavailable) || local.loginN != 0 || authula.loginN != 1 {
		t.Fatalf("lookup err=%v local=%d authula=%d", err, local.loginN, authula.loginN)
	}
}

func TestEdDSARefreshFollowsTheFlag(t *testing.T) {
	raw := unsignedToken("EdDSA", "authula")
	local := &stubProvider{session: Session{AccessToken: "local-access"}}
	authula := &stubProvider{session: Session{AccessToken: "authula-access"}}
	off := NewDispatch(DispatchConfig{Local: local, Authula: authula, LocalIssuer: "syntropy", AuthulaIssuer: "authula"})
	if _, err := off.Refresh(context.Background(), RefreshCommand{RefreshToken: raw}); err != nil || local.refreshN != 0 || authula.refreshN != 1 {
		t.Fatalf("eddsa refresh local=%d authula=%d err=%v", local.refreshN, authula.refreshN, err)
	}
	on := NewDispatch(DispatchConfig{Local: local, Authula: authula, LocalIssuer: "syntropy", AuthulaIssuer: "authula"})
	if _, err := on.Refresh(context.Background(), RefreshCommand{RefreshToken: raw}); err != nil || authula.refreshN != 2 {
		t.Fatalf("second eddsa refresh authula=%d err=%v", authula.refreshN, err)
	}
	if _, err := on.Refresh(context.Background(), RefreshCommand{RefreshToken: "r"}); !errors.Is(err, ErrInvalidRefresh) || local.refreshN != 0 {
		t.Fatalf("non-jwt refresh local=%d err=%v", local.refreshN, err)
	}
	down := NewDispatch(DispatchConfig{Local: local, UseAuthula: true, LocalIssuer: "syntropy", AuthulaIssuer: "authula"})
	if _, err := down.Refresh(context.Background(), RefreshCommand{RefreshToken: raw}); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatal(err)
	}
	if err := down.Logout(context.Background(), raw); !errors.Is(err, ErrProviderUnavailable) || local.logoutN != 0 {
		t.Fatalf("logout err=%v local=%d", err, local.logoutN)
	}
}

func TestEdDSAValidationUsesAuthula(t *testing.T) {
	raw := unsignedToken("EdDSA", "authula")
	local := &stubProvider{}
	authula := &stubProvider{principal: Principal{Provider: ProviderAuthula, Typ: "member"}}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula,
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	got, err := d.ValidateAccess(context.Background(), raw)
	if err != nil || got.Provider != ProviderAuthula || local.validateN != 0 || authula.validateN != 1 {
		t.Fatalf("principal %+v err=%v local=%d authula=%d", got, err, local.validateN, authula.validateN)
	}
	accept := NewDispatch(DispatchConfig{
		Local: local, AuthulaIssuer: "authula", LocalIssuer: "syntropy",
	})
	_, err = accept.ValidateAccess(context.Background(), raw)
	if !errors.Is(err, ErrProviderUnavailable) || local.validateN != 0 {
		t.Fatalf("nil adapter err=%v local=%d", err, local.validateN)
	}
}

func unsignedToken(alg, iss string) string {
	return unsignedClaims(alg, iss, nil)
}

func unsignedClaims(alg, iss string, extra map[string]string) string {
	h := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"` + alg + `","typ":"JWT"}`))
	payload := `{"iss":"` + iss + `"`
	for key, value := range extra {
		payload += `,"` + key + `":"` + value + `"`
	}
	payload += `}`
	p := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return h + "." + p + ".sig"
}

type memUsers struct {
	byEmail map[string]DirectoryUser
	err     error
}

func (m *memUsers) Find(_ context.Context, email string) (DirectoryUser, error) {
	if m.err != nil {
		return DirectoryUser{}, m.err
	}
	user, ok := m.byEmail[email]
	if !ok {
		return DirectoryUser{}, ErrNotLinked
	}
	return user, nil
}

func (s *stubProvider) UserIDBySubject(context.Context, string) (uuid.UUID, error) {
	s.subjectN++
	if s.subjectErr != nil {
		return uuid.Nil, s.subjectErr
	}
	if s.subject == uuid.Nil {
		return uuid.Nil, ErrNotLinked
	}
	return s.subject, nil
}

type memRoles struct {
	byOrg map[uuid.UUID]string
	err   error
}

func (m *memRoles) RoleIn(_ context.Context, _, orgID uuid.UUID) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	role, ok := m.byOrg[orgID]
	if !ok {
		return "", ErrMemberInactive
	}
	return role, nil
}

type memEnder struct {
	subjects []string
	sessions []string
	stub     *stubProvider
	err      error
}

func (m *memEnder) EndSubject(_ context.Context, subject string) error {
	m.subjects = append(m.subjects, subject)
	if m.stub != nil {
		m.stub.refreshErr = ErrInvalidRefresh
	}
	return m.err
}

func (m *memEnder) EndSession(_ context.Context, _, sessionID string) error {
	m.sessions = append(m.sessions, sessionID)
	if m.stub != nil {
		m.stub.refreshErr = ErrInvalidRefresh
	}
	return m.err
}

func TestEdDSASwitchKeepsTheTokenAndLiveRole(t *testing.T) {
	userID := uuid.New()
	orgA, orgB := uuid.New(), uuid.New()
	access := unsignedClaims("EdDSA", "authula", map[string]string{"session_id": "sess-a"})
	local := &stubProvider{session: Session{AccessToken: "hs256-access", RefreshToken: "hs256-refresh"}}
	authula := &stubProvider{principal: Principal{Provider: ProviderAuthula, UserID: userID, SessionID: "sess-a", Typ: "member"}}
	sessions := &memSessions{loads: map[string]StaffSession{
		"sess-a": {SessionID: "sess-a", UserID: userID, OrgID: orgA, Role: "owner", Plat: true},
	}}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, UseAuthula: true,
		Users:    &memUsers{byEmail: map[string]DirectoryUser{"owner@example.com": {ID: userID}}},
		Links:    &memLinks{linked: map[uuid.UUID]bool{userID: true}, subjectOf: map[uuid.UUID]string{userID: "subject-1"}},
		Roles:    &memRoles{byOrg: map[uuid.UUID]string{orgB: "cashier"}},
		Sessions: sessions, LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	got, err := d.SwitchOrganization(context.Background(), SwitchCommand{
		UserID: userID, OrgID: orgB, Email: "owner@example.com", SessionID: "sess-a", AccessToken: access,
	})
	if err != nil || got.AccessToken != access || got.RefreshToken != "" || got.Principal.Plat || got.Principal.Role != "cashier" || got.Principal.OrgID != orgB {
		t.Fatalf("switch %+v err=%v", got, err)
	}
	if local.switchN != 0 || authula.switchN != 0 {
		t.Fatalf("minted a replacement local=%d authula=%d", local.switchN, authula.switchN)
	}
	principal, err := d.ValidateAccess(context.Background(), access)
	if err != nil || principal.OrgID != orgB || principal.Role != "cashier" || principal.Plat || principal.Provider != ProviderAuthula {
		t.Fatalf("validated %+v err=%v", principal, err)
	}
	if tokenAlg(got.AccessToken) != "EdDSA" {
		t.Fatal("switched token is not EdDSA")
	}

	totp := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, UseAuthula: true,
		Users:    &memUsers{byEmail: map[string]DirectoryUser{"totp@example.com": {ID: userID, LocalTOTP: true}}},
		Links:    &memLinks{linked: map[uuid.UUID]bool{userID: true}},
		Roles:    &memRoles{byOrg: map[uuid.UUID]string{orgB: "cashier"}},
		Sessions: sessions, LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	kept, err := totp.SwitchOrganization(context.Background(), SwitchCommand{
		UserID: userID, OrgID: orgB, Email: "totp@example.com", AccessToken: access,
	})
	if err != nil || kept.AccessToken != access || local.switchN != 0 || tokenAlg(kept.AccessToken) != "EdDSA" {
		t.Fatalf("second switch %+v err=%v switch=%d", kept, err, local.switchN)
	}
}

func TestEdDSALogoutDeletesTheSessionRow(t *testing.T) {
	userID := uuid.New()
	refresh := unsignedClaims("EdDSA", "authula", map[string]string{"session_id": "sess-out"})
	local := &stubProvider{}
	authula := &stubProvider{}
	sessions := &memSessions{loads: map[string]StaffSession{
		"sess-out": {SessionID: "sess-out", UserID: userID, OrgID: uuid.New(), Role: "owner"},
	}}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, Sessions: sessions, UseAuthula: true,
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	if err := d.Logout(context.Background(), refresh); err != nil || authula.logoutN != 1 || local.logoutN != 0 {
		t.Fatalf("logout err=%v authula=%d local=%d", err, authula.logoutN, local.logoutN)
	}
	if _, err := sessions.Load(context.Background(), "sess-out"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal(err)
	}
}

func TestRevokeLinkedUserEndsAuthulaRefresh(t *testing.T) {
	userID := uuid.New()
	orgA, orgB := uuid.New(), uuid.New()
	refresh := unsignedClaims("EdDSA", "authula", map[string]string{"session_id": "sess-a"})
	local := &stubProvider{}
	authula := &stubProvider{session: Session{AccessToken: "authula-access"}}
	ender := &memEnder{stub: authula}
	sessions := &memSessions{loads: map[string]StaffSession{
		"sess-a": {SessionID: "sess-a", UserID: userID, OrgID: orgA, Role: "owner"},
		"sess-b": {SessionID: "sess-b", UserID: userID, OrgID: orgB, Role: "admin"},
	}}
	links := &memLinks{linked: map[uuid.UUID]bool{userID: true}, subjectOf: map[uuid.UUID]string{userID: "subject-1"}}
	d := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, Links: links, Sessions: sessions, Ender: ender, UseAuthula: true,
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	if err := d.RevokeUser(context.Background(), userID); err != nil || local.revokeUserN != 0 || len(ender.subjects) != 1 || ender.subjects[0] != "subject-1" {
		t.Fatalf("revoke err=%v local=%d subjects=%v", err, local.revokeUserN, ender.subjects)
	}
	if _, err := d.Refresh(context.Background(), RefreshCommand{RefreshToken: refresh}); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatal(err)
	}
	if _, err := sessions.Load(context.Background(), "sess-a"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("user session remained")
	}
	if _, err := sessions.Load(context.Background(), "sess-b"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("second session remained")
	}

	other := uuid.New()
	kept := &memSessions{loads: map[string]StaffSession{
		"sess-keep": {SessionID: "sess-keep", UserID: other, OrgID: orgA, Role: "owner"},
	}}
	unlinked := NewDispatch(DispatchConfig{
		Local: local, Authula: authula, Sessions: kept, Ender: ender, UseAuthula: true,
		Links: &memLinks{}, LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	before := len(ender.subjects)
	if err := unlinked.RevokeUser(context.Background(), other); err != nil || local.revokeUserN != 0 || len(ender.subjects) != before {
		t.Fatalf("unlinked err=%v local=%d subjects=%v", err, local.revokeUserN, ender.subjects)
	}
	if _, err := kept.Load(context.Background(), "sess-keep"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("unlinked identity session remained")
	}
}

func TestRevokeMembershipDropsOnlyThatOrg(t *testing.T) {
	userID := uuid.New()
	orgA, orgB := uuid.New(), uuid.New()
	local := &stubProvider{}
	ender := &memEnder{}
	sessions := &memSessions{loads: map[string]StaffSession{
		"sess-a": {SessionID: "sess-a", UserID: userID, OrgID: orgA, Role: "owner"},
		"sess-b": {SessionID: "sess-b", UserID: userID, OrgID: orgB, Role: "admin"},
	}}
	d := NewDispatch(DispatchConfig{
		Local: local, Links: &memLinks{linked: map[uuid.UUID]bool{userID: true}, subjectOf: map[uuid.UUID]string{userID: "subject-1"}},
		Sessions: sessions, Ender: ender, UseAuthula: true,
		LocalIssuer: "syntropy", AuthulaIssuer: "authula",
	})
	if err := d.RevokeMembership(context.Background(), userID, orgA); err != nil || local.revokeMemberN != 0 {
		t.Fatalf("err=%v local=%d", err, local.revokeMemberN)
	}
	if len(ender.subjects) != 0 || len(ender.sessions) != 1 || ender.sessions[0] != "sess-a" {
		t.Fatalf("ender subjects=%v sessions=%v", ender.subjects, ender.sessions)
	}
	if _, err := sessions.Load(context.Background(), "sess-a"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("org session remained")
	}
	row, err := sessions.Load(context.Background(), "sess-b")
	if err != nil || row.OrgID != orgB {
		t.Fatalf("other org %+v err=%v", row, err)
	}
}
