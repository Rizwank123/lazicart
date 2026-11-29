// Package identity carries the authenticated caller identity from the API
// gateway to the downstream services.
//
// The gateway verifies the JWT and removes any identity header supplied by the
// client before setting its own, so services can rely on the header as long as
// they are only reachable through the gateway.
package identity

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
)

// HeaderUserID carries the authenticated caller identity.
const HeaderUserID = "X-User-Id"

// HeaderUserRole carries the role from the verified JWT.
const HeaderUserRole = "X-User-Role"

// HeaderUserJTI carries the session identifier from the verified JWT.
const HeaderUserJTI = "X-User-Jti"

// HeaderIdentitySignature authenticates the identity headers injected by the
// gateway. HeaderIdentityTimestamp bounds the signature replay window.
const (
	HeaderIdentitySignature = "X-Identity-Signature"
	HeaderIdentityTimestamp = "X-Identity-Timestamp"
)

const maxIdentityClockSkew = 60 * time.Second

// CallerID returns the authenticated caller id, or an empty string when the
// request did not pass through the gateway.
func CallerID(c echo.Context) string {
	if c == nil || c.Request() == nil {
		return ""
	}
	return strings.TrimSpace(c.Request().Header.Get(HeaderUserID))
}

// CallerRole returns the role carried by the verified gateway identity.
func CallerRole(c echo.Context) string {
	if c == nil || c.Request() == nil {
		return ""
	}
	return strings.TrimSpace(c.Request().Header.Get(HeaderUserRole))
}

// CallerJTI returns the session identifier carried by the verified identity.
func CallerJTI(c echo.Context) string {
	if c == nil || c.Request() == nil {
		return ""
	}
	return strings.TrimSpace(c.Request().Header.Get(HeaderUserJTI))
}

// SignHeaders replaces the identity headers with a signed gateway assertion.
// Client-supplied assertion headers must be removed before this is called.
func SignHeaders(headers http.Header, secret, userID, role, jti string, now time.Time) {
	headers.Del(HeaderIdentitySignature)
	headers.Del(HeaderIdentityTimestamp)

	userID = strings.TrimSpace(userID)
	role = strings.TrimSpace(role)
	jti = strings.TrimSpace(jti)
	timestamp := strconv.FormatInt(now.UTC().Unix(), 10)
	headers.Set(HeaderUserID, userID)
	headers.Set(HeaderUserRole, role)
	headers.Set(HeaderUserJTI, jti)
	headers.Set(HeaderIdentityTimestamp, timestamp)
	headers.Set(HeaderIdentitySignature, signIdentity(secret, timestamp, userID, role, jti))
}

// VerifyHeaders reports whether the identity assertion was signed by the
// gateway and is still inside the allowed replay window.
func VerifyHeaders(headers http.Header, secret string, now time.Time) bool {
	if strings.TrimSpace(secret) == "" {
		return false
	}
	timestamp := strings.TrimSpace(headers.Get(HeaderIdentityTimestamp))
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	issuedAt := time.Unix(seconds, 0)
	skew := now.UTC().Sub(issuedAt)
	if skew < -maxIdentityClockSkew || skew > maxIdentityClockSkew {
		return false
	}

	userID := strings.TrimSpace(headers.Get(HeaderUserID))
	role := strings.TrimSpace(headers.Get(HeaderUserRole))
	jti := strings.TrimSpace(headers.Get(HeaderUserJTI))
	if userID == "" || role == "" || jti == "" {
		return false
	}
	provided, err := hex.DecodeString(strings.TrimSpace(headers.Get(HeaderIdentitySignature)))
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(signIdentity(secret, timestamp, userID, role, jti))
	if err != nil {
		return false
	}
	return hmac.Equal(provided, expected)
}

// VerificationMiddleware rejects identity-bearing requests that did not pass
// through a gateway configured with the same shared secret.
func VerificationMiddleware(secret string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if c == nil || c.Request() == nil || !VerifyHeaders(c.Request().Header, secret, time.Now()) {
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid gateway identity")
			}
			return next(c)
		}
	}
}

func signIdentity(secret, timestamp, userID, role, jti string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strings.Join([]string{timestamp, userID, role, jti}, "\n")))
	return hex.EncodeToString(mac.Sum(nil))
}

// Owns reports whether the caller owns the given user id.
//
// An empty caller id means the request was not routed through the gateway, for
// example an internal call or a service reached directly. Such a request is
// not rejected here because the gateway is the component responsible for
// authentication.
func Owns(c echo.Context, userID string) bool {
	caller := CallerID(c)
	if caller == "" {
		return true
	}
	return strings.EqualFold(caller, userID)
}

// RequireOwnership rejects the request when the caller does not own the
// resource. It returns nil when the request did not come through the gateway.
func RequireOwnership(c echo.Context, userID string) error {
	if Owns(c, userID) {
		return nil
	}
	return echo.NewHTTPError(http.StatusForbidden, "you cannot access another user's data")
}

// RequireOwnershipUUID is [RequireOwnership] for a resource owner that is
// stored as a UUID.
func RequireOwnershipUUID(c echo.Context, userID uuid.UUID) error {
	return RequireOwnership(c, userID.String())
}

// RequireOwnershipOptional is [RequireOwnership] for a resource owner that may
// be absent, for example a notification that is not tied to a user.
//
// A resource without an owner is not owned by anybody, so it is only
// reachable by callers that are not identified at all.
func RequireOwnershipOptional(c echo.Context, userID *uuid.UUID) error {
	if userID == nil {
		if CallerID(c) == "" {
			return nil
		}
		return echo.NewHTTPError(http.StatusForbidden, "you cannot access another user's data")
	}
	return RequireOwnershipUUID(c, *userID)
}
