package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"mountstore/internal/domain"
	"mountstore/internal/security"
	"net/http"
	"strings"
	"time"
)

const sessionCookiePrefix = "v1."

type signedSessionPayload struct {
	Token  string `json:"t"`
	UserID string `json:"u"`
	CSRF   string `json:"c"`
	Exp    int64  `json:"x"`
}

func signSession(secret string, payload signedSessionPayload) string {
	if secret == "" {
		return ""
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	body := base64.RawURLEncoding.EncodeToString(encoded)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("mount_session_v1" + body))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return sessionCookiePrefix + body + "." + signature
}
func parseSignedSession(secret, cookie string) *signedSessionPayload {
	if !strings.HasPrefix(cookie, sessionCookiePrefix) || secret == "" {
		return nil
	}
	rest := strings.TrimPrefix(cookie, sessionCookiePrefix)
	parts := strings.SplitN(rest, ".", 2)
	if len(parts) != 2 {
		return nil
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("mount_session_v1" + parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(parts[1])) {
		return nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil
	}
	var payload signedSessionPayload
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return nil
	}
	if payload.Token == "" || payload.UserID == "" || payload.CSRF == "" {
		return nil
	}
	if time.Now().UTC().Unix() >= payload.Exp {
		return nil
	}
	return &payload
}
func SetSignedSessionCookie(c *gin.Context, secret, token, userID, csrf string, expires time.Time, production bool) {
	cookie := signSession(secret, signedSessionPayload{
		Token: token, UserID: userID, CSRF: csrf, Exp: expires.Unix(),
	})
	if cookie == "" {
		cookie = token
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(SessionCookie, cookie, int(time.Until(expires).Seconds()), "/", "", production, true)
}
func resolveSession(repo interface {
	FindSession(hash string) (*domain.Session, error)
	FindUserByID(id string) (*domain.User, error)
}, secret, cookie string) (*domain.Session, *domain.User) {
	if cookie == "" {
		return nil, nil
	}
	if payload := parseSignedSession(secret, cookie); payload != nil {
		if session, err := repo.FindSession(security.HashToken(payload.Token)); err == nil && session.ExpiresAt.After(time.Now().UTC()) {
			if user, err := repo.FindUserByID(session.UserID); err == nil && user.Status == domain.UserActive {
				return session, user
			}
			return nil, nil
		}
		user, err := repo.FindUserByID(payload.UserID)
		if err != nil || user.Status != domain.UserActive {
			return nil, nil
		}
		expires := time.Unix(payload.Exp, 0).UTC()
		stateless := &domain.Session{
			UserID:    payload.UserID,
			TokenHash: security.HashToken(payload.Token),
			CSRFToken: payload.CSRF,
			ExpiresAt: expires,
			CreatedAt: expires.Add(-time.Hour),
		}
		return stateless, user
	}
	session, err := repo.FindSession(security.HashToken(cookie))
	if err != nil || !session.ExpiresAt.After(time.Now().UTC()) {
		return nil, nil
	}
	user, err := repo.FindUserByID(session.UserID)
	if err != nil || user.Status != domain.UserActive {
		return nil, nil
	}
	return session, user
}
