package httpapi

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"time"
)

const (
	// SecureSessionCookieName and SecureCSRFCookieName are used with an HTTPS
	// canonical origin (the __Host- prefix requires Secure, Path=/, and no Domain).
	SecureSessionCookieName = "__Host-kyro_session"
	SecureCSRFCookieName    = "__Host-kyro_csrf"
	// DevSessionCookieName and DevCSRFCookieName are used only with an HTTP
	// local/test origin.
	DevSessionCookieName = "kyro_session_dev"
	DevCSRFCookieName    = "kyro_csrf_dev"
)

// CookiePolicy describes the pair of session cookies for one origin scheme.
type CookiePolicy struct {
	SessionName string
	CSRFName    string
	Secure      bool
}

// CookiePolicyForOrigin derives the cookie policy from the canonical public
// origin. HTTPS always selects __Host- cookies with Secure=true; plain HTTP
// selects development cookies with Secure=false. Invalid origins are rejected
// rather than silently mapped to a weaker policy.
func CookiePolicyForOrigin(origin string) (CookiePolicy, error) {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.Host == "" ||
		parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return CookiePolicy{}, errors.New("public origin must be a canonical http(s) origin")
	}
	switch parsed.Scheme {
	case "https":
		return CookiePolicy{
			SessionName: SecureSessionCookieName,
			CSRFName:    SecureCSRFCookieName,
			Secure:      true,
		}, nil
	case "http":
		return CookiePolicy{
			SessionName: DevSessionCookieName,
			CSRFName:    DevCSRFCookieName,
			Secure:      false,
		}, nil
	default:
		return CookiePolicy{}, errors.New("public origin must use http or https")
	}
}

func writeCookie(w http.ResponseWriter, name, value string, expires time.Time, policy CookiePolicy) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Expires:  expires.UTC(),
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   policy.Secure,
		SameSite: http.SameSiteStrictMode,
	})
}

func clearCookie(w http.ResponseWriter, name string, policy CookiePolicy) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(1, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   policy.Secure,
		SameSite: http.SameSiteStrictMode,
	})
}

type cookiePresence int

const (
	cookieMissing cookiePresence = iota
	cookieSingle
	cookieDuplicate
)

// lookupCookie distinguishes a missing cookie from a duplicate/invalid set.
func lookupCookie(r *http.Request, name string) (string, cookiePresence) {
	var value string
	found := false
	for _, cookie := range r.Cookies() {
		if cookie.Name != name {
			continue
		}
		if found {
			return "", cookieDuplicate
		}
		value = cookie.Value
		found = true
	}
	if !found {
		return "", cookieMissing
	}
	return value, cookieSingle
}

// singleCookie returns a cookie value only when exactly one cookie with that
// name is present. Duplicate names are treated as invalid input.
func singleCookie(r *http.Request, name string) (string, bool) {
	value, presence := lookupCookie(r, name)
	return value, presence == cookieSingle
}

// validSessionToken accepts only the canonical unpadded base64url encoding of
// a 32-byte opaque session token.
func validSessionToken(value string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return false
	}
	return base64.RawURLEncoding.EncodeToString(decoded) == value
}
