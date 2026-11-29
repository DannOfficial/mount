package middleware

import (
        "crypto/hmac"
        "crypto/sha256"
        "encoding/base64"
        "encoding/json"
        "net/http"
        "strings"
        "time"

        "github.com/gin-gonic/gin"

        "mountstore/internal/domain"
        "mountstore/internal/security"
)

// sessionCookiePrefix menandai cookie sesi bertanda-tangan (signed).
// Cookie lawas tanpa prefiks tetap didukung (kompatibilitas mundur).
const sessionCookiePrefix = "v1."

// signedSessionPayload adalah data yang dibawa cookie sesi. Pada host
// serverless (Vercel) penyimpanan sesi di database bersifat sementara —
// setiap cold start menghapus tabel sessions. Dengan payload yang
// ditandatangani HMAC, sesi tetap valid tanpa lookup database, selama
// APP_SECRET konsisten antar instance.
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

// parseSignedSession memverifikasi dan mengurai cookie sesi bertanda
// tangan. Mengembalikan nil bila cookie bukan format v1 (pemanggil
// jatuh ke jalur legacy) atau tanda tangan/kedaluwarsa tidak valid.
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

// SetSignedSessionCookie menerbitkan cookie sesi bertanda tangan. Token
// acak tetap disimpan di database (mode server penuh: bisa dicabut);
// tanda tangan memungkinkan validasi stateless saat database sesi hilang.
func SetSignedSessionCookie(c *gin.Context, secret, token, userID, csrf string, expires time.Time, production bool) {
        cookie := signSession(secret, signedSessionPayload{
                Token: token, UserID: userID, CSRF: csrf, Exp: expires.Unix(),
        })
        if cookie == "" {
                // Tanpa APP_SECRET kita tidak boleh menerbitkan sesi stateless —
                // gunakan cookie legacy (hanya valid dengan DB session).
                cookie = token
        }
        c.SetSameSite(http.SameSiteLaxMode)
        c.SetCookie(SessionCookie, cookie, int(time.Until(expires).Seconds()), "/", "", production, true)
}

// resolveSession mengubah cookie menjadi sesi. Prioritas: baris sesi di
// database (bisa dicabut, menyimpan IP/UA). Bila tidak ada (cold start
// serverless), gunakan payload bertanda tangan sebagai sesi stateless.
func resolveSession(repo interface {
        FindSession(hash string) (*domain.Session, error)
        FindUserByID(id string) (*domain.User, error)
}, secret, cookie string) (*domain.Session, *domain.User) {
        if cookie == "" {
                return nil, nil
        }
        if payload := parseSignedSession(secret, cookie); payload != nil {
                if session, err := repo.FindSession(security.HashToken(payload.Token)); err == nil && session.ExpiresAt.After(time.Now().UTC()) {
                        // Sesi database ditemukan: gunakan baris asli (bisa dicabut).
                        if user, err := repo.FindUserByID(session.UserID); err == nil && user.Status == domain.UserActive {
                                return session, user
                        }
                        return nil, nil
                }
                // Mode stateless: database tidak punya baris sesi (host serverless).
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
        // Cookie legacy (tanpa tanda tangan): hanya valid melalui database.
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
