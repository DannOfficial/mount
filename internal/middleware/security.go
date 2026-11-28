package middleware

import (
        "fmt"
        "net/http"
        "strings"
        "sync"
        "time"

        "github.com/gin-gonic/gin"

        "mountstore/internal/repository"
)

const contextDatabaseGateRelease = "database_gate_release"

type ErrorHandler func(*gin.Context, int, string)

func respondWithError(c *gin.Context, status int, message string, handler ErrorHandler) {
        handler(c, status, message)
        c.Abort()
}

type databaseGateRelease struct {
        once    sync.Once
        release func()
}

func DatabaseGate(repo *repository.Repository, onError ErrorHandler) gin.HandlerFunc {
        return func(c *gin.Context) {
                if !repo.Gate.TryAcquire() {
                        c.Header("Retry-After", "5")
                        respondWithError(c, http.StatusServiceUnavailable, "Database sedang dipulihkan. Silakan coba beberapa saat lagi.", onError)
                        return
                }
                release := &databaseGateRelease{release: repo.Gate.Release}
                c.Set(contextDatabaseGateRelease, release)
                c.Next()
                release.once.Do(release.release)
        }
}

func ReleaseDatabaseGate(c *gin.Context) {
        value, ok := c.Get(contextDatabaseGateRelease)
        if !ok {
                return
        }
        release := value.(*databaseGateRelease)
        release.once.Do(release.release)
}

func SecurityHeaders() gin.HandlerFunc {
        return func(c *gin.Context) {
                c.Header("X-Content-Type-Options", "nosniff")
                c.Header("X-Frame-Options", "DENY")
                c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
                c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
                c.Header("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https:; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; script-src 'self' https://challenges.cloudflare.com; connect-src 'self' https://challenges.cloudflare.com; font-src 'self' data: https://fonts.gstatic.com; frame-src 'self' https://challenges.cloudflare.com; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
                c.Next()
        }
}

type rateEntry struct {
        count   int
        resetAt time.Time
}

type RateLimiter struct {
        mu      sync.Mutex
        entries map[string]rateEntry
        limit   int
        window  time.Duration
}

func NewRateLimiter(limit int) *RateLimiter {
        return &RateLimiter{entries: make(map[string]rateEntry), limit: limit, window: time.Minute}
}

func (r *RateLimiter) Middleware(onError ErrorHandler) gin.HandlerFunc {
        return func(c *gin.Context) {
                key := ClientIP(c) + ":" + c.FullPath()
                now := time.Now()
                r.mu.Lock()
                entry, ok := r.entries[key]
                if !ok || now.After(entry.resetAt) {
                        entry = rateEntry{count: 0, resetAt: now.Add(r.window)}
                }
                entry.count++
                r.entries[key] = entry
                if len(r.entries) > 10000 {
                        for existingKey, existing := range r.entries {
                                if now.After(existing.resetAt) {
                                        delete(r.entries, existingKey)
                                }
                        }
                }
                r.mu.Unlock()
                if entry.count > r.limit {
                        c.Header("Retry-After", fmt.Sprintf("%d", int(time.Until(entry.resetAt).Seconds())))
                        respondWithError(c, http.StatusTooManyRequests, "Terlalu banyak permintaan. Silakan tunggu sebelum mencoba lagi.", onError)
                        return
                }
                c.Next()
        }
}

func NoStore() gin.HandlerFunc {
        return func(c *gin.Context) {
                c.Header("Cache-Control", "no-store, private")
                c.Next()
        }
}

// PublicFileGuard blocks anonymous access to server metadata: source files,
// database files, environment files, internal directories and anything that
// is not a real public route. Every blocked path answers 404 so outsiders
// cannot even confirm the file exists.
func PublicFileGuard() gin.HandlerFunc {
        blockedExtensions := []string{
                ".env", ".git", ".sql", ".db", ".sqlite", ".sqlite3", ".log", ".bak", ".backup",
                ".go", ".mod", ".sum", ".yaml", ".yml", ".toml", ".ini", ".conf", ".sh", ".py",
                ".rb", ".php", ".rs", ".java", ".exe", ".dll", ".so", ".bin", ".zip", ".tar",
                ".gz", ".7z", ".rar", ".pem", ".key", ".crt", ".md", ".lock",
        }
        blockedTokens := []string{
                "/storage/", "/internal/", "/cmd/", "/migrations/", "/backups/", "/docs/",
                "/web/templates/", "/scripts/", "/.well-known/dev", "/agent-ctx/", "/node_modules/",
                "/.git", "/.env", "/vendor/", "/coverage/",
        }
        return func(c *gin.Context) {
                path := strings.ToLower(c.Request.URL.Path)
                // Path traversal / encoded traversal attempts answer 400.
                if strings.Contains(c.Request.URL.Path, "..") || strings.Contains(path, "..") {
                        c.AbortWithStatus(http.StatusBadRequest)
                        return
                }
                for _, token := range blockedTokens {
                        if strings.Contains(path, token) {
                                c.AbortWithStatus(http.StatusNotFound)
                                return
                        }
                }
                // Extension check on the last path segment only (a product
                // slug like "dana-app.py" style names is still blocked —
                // public routes never contain a dot-suffix).
                last := path
                if idx := strings.LastIndex(last, "/"); idx >= 0 {
                        last = last[idx+1:]
                }
                for _, ext := range blockedExtensions {
                        if strings.HasSuffix(last, ext) {
                                c.AbortWithStatus(http.StatusNotFound)
                                return
                        }
                }
                c.Next()
        }
}
