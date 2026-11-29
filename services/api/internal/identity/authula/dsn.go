package authula

import (
	"errors"
	"net/url"
	"strings"
)

// GuardDSN refuses a URL that could reach the Syntropy database.
// The search_path must be schema authula and nothing else. Port 5433 is the
// lab Postgres port and is refused. The error text does not contain the URL.
func GuardDSN(raw, appDSN string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("authula database url is empty")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return errors.New("authula database url must be a postgres url")
	}
	if u.Port() == "5433" {
		return errors.New("authula database url uses the lab postgres port")
	}
	name := dbName(u)
	if name == "" || name == "postgres" || name == "syntropy" || name == "syntropy_identity_test" {
		return errors.New("authula database url names a refused database")
	}
	if !dbNameOK(name) {
		return errors.New("authula database url has a refused database name")
	}
	if _, err := searchPath(u.Query().Get("options")); err != nil {
		return err
	}
	app, err := url.Parse(strings.TrimSpace(appDSN))
	if err != nil || app.Host == "" {
		return errors.New("application database url is missing")
	}
	if sameDatabase(u, app) {
		return errors.New("authula database url is the application database")
	}
	return nil
}

func searchPath(options string) (string, error) {
	if strings.TrimSpace(options) == "" {
		return "", errors.New("authula database url is missing search_path")
	}
	if strings.Contains(strings.ToLower(options), "public") {
		return "", errors.New("authula database url search_path includes public")
	}
	found := ""
	for _, part := range strings.Fields(options) {
		part = strings.TrimPrefix(part, "-c")
		key, val, ok := strings.Cut(part, "=")
		if !ok || strings.TrimSpace(key) != "search_path" {
			continue
		}
		if found != "" {
			return "", errors.New("authula database url has more than one search_path")
		}
		found = strings.Trim(strings.TrimSpace(val), `"`)
	}
	if found != "authula" {
		return "", errors.New("authula database url search_path must be authula")
	}
	return found, nil
}

func sameDatabase(a, b *url.URL) bool {
	return strings.EqualFold(a.Hostname(), b.Hostname()) && portOf(a) == portOf(b) && dbName(a) == dbName(b)
}

func portOf(u *url.URL) string {
	if u.Port() == "" {
		return "5432"
	}
	return u.Port()
}

func dbName(u *url.URL) string {
	return strings.TrimPrefix(u.Path, "/")
}

func dbNameOK(name string) bool {
	if name == "" || len(name) > 63 {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r == '_' || (r >= '0' && r <= '9'):
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}
