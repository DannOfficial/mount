package middleware

import (
        "crypto/subtle"
        "errors"
        "mime"
        "net/http"
        "time"

        "github.com/gin-gonic/gin"
        "mountstore/internal/domain"
        "mountstore/internal/repository"
)

const (
        SessionCookie        = "mount_session"
        ContextUser          = "auth_user"
        ContextSession       = "auth_session"
        maxCSRFMultipartBody = 2 << 20
)

func OptionalAuth(repo *repository.Repository, appSecret string) gin.HandlerFunc {
        return func(c *gin.Context) {
                cookie, err := c.Cookie(SessionCookie)
                if err != nil || cookie == "" {
                        c.Next()
                        return
                }
                if session, user := resolveSession(repo, appSecret, cookie); session != nil {
                        c.Set(ContextUser, user)
                        c.Set(ContextSession, session)
                }
                c.Next()
        }
}

func Auth(repo *repository.Repository, appSecret string, onError ErrorHandler) gin.HandlerFunc {
        return func(c *gin.Context) {
                cookie, err := c.Cookie(SessionCookie)
                if err != nil || cookie == "" {
                        respondWithError(c, http.StatusUnauthorized, "Silakan masuk untuk mengakses halaman ini.", onError)
                        return
                }
                session, user := resolveSession(repo, appSecret, cookie)
                if session == nil {
                        respondWithError(c, http.StatusUnauthorized, "Sesi Anda telah berakhir. Silakan masuk kembali.", onError)
                        return
                }
                c.Set(ContextUser, user)
                c.Set(ContextSession, session)
                c.Next()
        }
}

func Admin(repo *repository.Repository, onError ErrorHandler) gin.HandlerFunc {
        return func(c *gin.Context) {
                user, ok := c.Get(ContextUser)
                if !ok || user.(*domain.User).Role != domain.RoleAdmin {
                        respondWithError(c, http.StatusForbidden, "Anda tidak memiliki izin admin.", onError)
                        return
                }
                c.Next()
        }
}

func CSRF(onError ErrorHandler) gin.HandlerFunc {
        return func(c *gin.Context) {
                if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead || c.Request.Method == http.MethodOptions {
                        c.Next()
                        return
                }
                sessionValue, ok := c.Get(ContextSession)
                if !ok {
                        c.Next()
                        return
                }
                session := sessionValue.(*domain.Session)
                token := c.GetHeader("X-CSRF-Token")
                if token == "" {
                        mediaType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
                        if mediaType == "multipart/form-data" {
                                c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxCSRFMultipartBody)
                                err := c.Request.ParseMultipartForm(1 << 20)
                                if c.Request.MultipartForm != nil {
                                        defer c.Request.MultipartForm.RemoveAll()
                                }
                                if err != nil {
                                        var limitError *http.MaxBytesError
                                        if errors.As(err, &limitError) {
                                                respondWithError(c, http.StatusRequestEntityTooLarge, "Ukuran upload maksimal 2 MB.", onError)
                                                return
                                        }
                                        respondWithError(c, http.StatusBadRequest, "Format upload tidak valid.", onError)
                                        return
                                }
                        } else {
                                _ = c.Request.ParseForm()
                        }
                        token = c.Request.PostForm.Get("_csrf")
                }
                if subtle.ConstantTimeCompare([]byte(token), []byte(session.CSRFToken)) != 1 {
                        respondWithError(c, http.StatusForbidden, "Token keamanan tidak valid. Muat ulang halaman lalu coba lagi.", onError)
                        return
                }
                c.Next()
        }
}

func CurrentUser(c *gin.Context) *domain.User {
        value, ok := c.Get(ContextUser)
        if !ok {
                return nil
        }
        return value.(*domain.User)
}

func CurrentSession(c *gin.Context) *domain.Session {
        value, ok := c.Get(ContextSession)
        if !ok {
                return nil
        }
        return value.(*domain.Session)
}

func SetSessionCookie(c *gin.Context, token string, expires time.Time, production bool) {
        c.SetSameSite(http.SameSiteLaxMode)
        c.SetCookie(SessionCookie, token, int(time.Until(expires).Seconds()), "/", "", production, true)
}

func ClearSessionCookie(c *gin.Context, production bool) {
        c.SetSameSite(http.SameSiteLaxMode)
        c.SetCookie(SessionCookie, "", -1, "/", "", production, true)
}

func ClientIP(c *gin.Context) string {
        return c.ClientIP()
}
