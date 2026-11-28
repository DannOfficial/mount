package service

import (
        "errors"
        "fmt"
        "strings"
        "time"

        "github.com/google/uuid"
        "gorm.io/gorm"

        "mountstore/internal/config"
        "mountstore/internal/domain"
        "mountstore/internal/email"
        "mountstore/internal/repository"
        "mountstore/internal/security"
)

const (
        ErrPINRequired    = "PIN transaksi wajib diisi"
        ErrPINInvalid     = "PIN salah"
        ErrPINInvalidFormat = "PIN harus 6 digit angka"
)

var (
        ErrInvalidCredentials = errors.New("email atau password tidak valid")
        ErrAccountSuspended   = errors.New("akun ditangguhkan")
        ErrEmailUnverified    = errors.New("email belum diverifikasi")
        ErrTokenInvalid       = errors.New("token tidak valid atau sudah kedaluwarsa")
        ErrRegistrationOff    = errors.New("registrasi sedang ditutup")
        ErrGoogleLoginOff     = errors.New("login Google sedang dinonaktifkan")
        ErrGoogleUnverified   = errors.New("email Google belum terverifikasi")
)

type AuthService struct {
        repo     *repository.Repository
        cfg      *config.Config
        settings *SettingsService
        emails   *email.Service
}

func NewAuthService(repo *repository.Repository, cfg *config.Config, settings *SettingsService, emails *email.Service) *AuthService {
        return &AuthService{repo: repo, cfg: cfg, settings: settings, emails: emails}
}

func (s *AuthService) Register(name, email, phone, password string, termsAccepted bool, referralCode string, ip, userAgent string) (*domain.User, error) {
        if !s.settings.Bool("registration_enabled", true) {
                return nil, ErrRegistrationOff
        }
        name = strings.TrimSpace(name)
        if len(name) < 2 || len(name) > 120 {
                return nil, fmt.Errorf("nama harus 2-120 karakter")
        }
        normalizedEmail, err := security.NormalizeEmail(email)
        if err != nil {
                return nil, err
        }
        normalizedPhone, err := security.NormalizePhone(phone)
        if err != nil {
                return nil, err
        }
        if err := security.ValidatePassword(password); err != nil {
                return nil, err
        }
        if !termsAccepted {
                return nil, fmt.Errorf("syarat dan ketentuan harus disetujui")
        }
        email = normalizedEmail
        phone = normalizedPhone
        if _, err := s.repo.FindUserByEmail(email); err == nil {
                return nil, fmt.Errorf("email sudah terdaftar")
        } else if !errors.Is(err, gorm.ErrRecordNotFound) {
                return nil, err
        }
        hash, err := security.HashPassword(password)
        if err != nil {
                return nil, err
        }
        verificationRequired := s.settings.Bool("email_verification_required", false)
        now := time.Now().UTC()
        referralCode = strings.ToUpper(strings.TrimSpace(referralCode))
        var referrer *domain.User
        referralEnabled := s.settings.Bool("referral_enabled", true)
        if referralCode != "" {
                if !referralEnabled {
                        return nil, fmt.Errorf("program referral sedang dinonaktifkan")
                }
                referrer, err = s.repo.FindUserByReferralCode(referralCode)
                if err != nil || referrer.ID == "" {
                        return nil, fmt.Errorf("kode referral tidak ditemukan")
                }
                if referrer.Status != domain.UserActive {
                        return nil, fmt.Errorf("kode referral tidak aktif")
                }
        }
        user := &domain.User{
                ID: uuid.NewString(), Name: name, Email: email, Phone: phone, TermsAcceptedAt: &now, PasswordHash: hash,
                Role: domain.RoleCustomer, Status: domain.UserActive,
                EmailVerified: !verificationRequired, ReferralCode: strings.ToUpper(uuid.NewString()[:8]), CreatedAt: now, UpdatedAt: now,
        }
        if referrer != nil {
                user.ReferredBy = referrer.ReferralCode
        }
        if err := s.repo.CreateUser(user); err != nil {
                return nil, fmt.Errorf("gagal membuat akun: %w", err)
        }
        if referrer != nil && referralEnabled {
                bonus := int64(s.settings.Int("referral_bonus", 5000))
                if bonus > 0 {
                        _, _ = s.repo.CreditWallet(nil, user.ID, bonus, domain.WalletKindReferral, referrer.ReferralCode, "Bonus referral dari "+referrer.Name)
                        _, _ = s.repo.CreditWallet(nil, referrer.ID, bonus, domain.WalletKindReferral, user.ReferralCode, "Bonus referral untuk mengundang "+user.Name)
                }
        }
        if verificationRequired {
                link, err := s.IssueEmailVerification(user)
                if err != nil {
                        return nil, err
                }
                if s.emails != nil {
                        _ = s.emails.QueueTemplate("auth.verify_email", user.Email, map[string]string{
                                "name": user.Name, "url": link,
                        }, "verify:"+user.ID+":"+security.HashToken(link)[:16])
                }
        }
        if s.emails != nil {
                _ = s.emails.QueueTemplate("auth.welcome", user.Email, map[string]string{
                        "name": user.Name, "url": s.cfg.AppURL + "/dashboard",
                }, "welcome:"+user.ID)
        }
        return user, nil
}

func (s *AuthService) Login(email, password, ip, userAgent string) (*domain.User, error) {
        email = strings.ToLower(strings.TrimSpace(email))
        user, err := s.repo.FindUserByEmail(email)
        if err != nil || !security.VerifyPassword(password, user.PasswordHash) {
                s.recordLogin("", email, false, ip, userAgent, "invalid_credentials")
                return nil, ErrInvalidCredentials
        }
        if user.Status != domain.UserActive {
                s.recordLogin(user.ID, email, false, ip, userAgent, "account_"+user.Status)
                return nil, ErrAccountSuspended
        }
        if s.settings.Bool("email_verification_required", false) && !user.EmailVerified {
                s.recordLogin(user.ID, email, false, ip, userAgent, "email_unverified")
                return nil, ErrEmailUnverified
        }
        now := time.Now().UTC()
        user.LastLoginAt = &now
        if err := s.repo.UpdateUser(user); err != nil {
                return nil, err
        }
        s.recordLogin(user.ID, email, true, ip, userAgent, "password")
        return user, nil
}

func (s *AuthService) LoginWithGoogle(googleID, email, name, avatar string, emailVerified bool, ip, userAgent string) (*domain.User, error) {
        if !s.settings.GoogleLoginEnabled() {
                return nil, ErrGoogleLoginOff
        }
        if !emailVerified {
                return nil, ErrGoogleUnverified
        }
        googleID = strings.TrimSpace(googleID)
        if googleID == "" {
                return nil, fmt.Errorf("profil Google tidak lengkap")
        }
        normalizedEmail, err := security.NormalizeEmail(email)
        if err != nil {
                return nil, fmt.Errorf("email Google tidak valid")
        }
        email = normalizedEmail
        name = strings.TrimSpace(name)
        if name == "" {
                name = strings.SplitN(email, "@", 2)[0]
        }
        if len([]rune(name)) < 2 {
                name = "Pengguna Google"
        }
        name = truncate(name, 120)
        user, err := s.repo.CompleteGoogleLogin(googleID, email, name, avatar, s.settings.Bool("registration_enabled", true), time.Now().UTC())
        if errors.Is(err, repository.ErrOAuthLinkRequired) || errors.Is(err, repository.ErrOAuthAccountConflict) {
                return nil, err
        }
        if errors.Is(err, repository.ErrOAuthRegistrationOff) {
                return nil, ErrRegistrationOff
        }
        if err != nil {
                return nil, err
        }
        if user.Status != domain.UserActive {
                return nil, ErrAccountSuspended
        }
        s.recordLogin(user.ID, user.Email, true, ip, userAgent, "google")
        return user, nil
}

func (s *AuthService) CreateSession(userID, ip, userAgent string) (token, csrf string, expires time.Time, err error) {
        token, err = security.RandomToken(32)
        if err != nil {
                return "", "", time.Time{}, err
        }
        csrf, err = security.RandomToken(24)
        if err != nil {
                return "", "", time.Time{}, err
        }
        expires = time.Now().UTC().Add(time.Duration(s.settings.Int("session_hours", 168)) * time.Hour)
        session := &domain.Session{
                ID: uuid.NewString(), UserID: userID, TokenHash: security.HashToken(token), CSRFToken: csrf,
                ExpiresAt: expires, CreatedAt: time.Now().UTC(), IPAddress: ip, UserAgent: userAgent,
        }
        if err := s.repo.CreateSession(session); err != nil {
                return "", "", time.Time{}, err
        }
        if limit := s.settings.Int("max_active_sessions", 2); limit > 0 {
                _ = s.repo.RevokeOldestSessions(userID, limit)
        }
        return token, csrf, expires, nil
}

func (s *AuthService) SetPIN(userID, pin string) error {
        if len(pin) != 6 {
                return fmt.Errorf("%s", ErrPINInvalidFormat)
        }
        hash, err := security.HashPassword(pin)
        if err != nil {
                return err
        }
        return s.repo.UpdateUserPIN(userID, hash)
}

func (s *AuthService) ChangePIN(userID, current, next string) error {
        user, err := s.repo.FindUserByID(userID)
        if err != nil {
                return err
        }
        if user.PINHash == "" {
                return s.SetPIN(userID, next)
        }
        if !security.VerifyPassword(current, user.PINHash) {
                return fmt.Errorf("%s", ErrPINInvalid)
        }
        return s.SetPIN(userID, next)
}

func (s *AuthService) DisablePIN(userID, current string) error {
        user, err := s.repo.FindUserByID(userID)
        if err != nil {
                return err
        }
        if user.PINHash == "" {
                return nil
        }
        if !security.VerifyPassword(current, user.PINHash) {
                return fmt.Errorf("%s", ErrPINInvalid)
        }
        return s.repo.UpdateUserPIN(userID, "")
}

func (s *AuthService) VerifyPIN(userID, pin string) (bool, error) {
        user, err := s.repo.FindUserByID(userID)
        if err != nil {
                return false, err
        }
        if user.PINHash == "" {
                return true, nil
        }
        if pin == "" {
                return false, fmt.Errorf("%s", ErrPINRequired)
        }
        return security.VerifyPassword(pin, user.PINHash), nil
}

func (s *AuthService) Logout(sessionID string) error {
        return s.repo.RevokeSession(sessionID)
}

func (s *AuthService) IssueEmailVerification(user *domain.User) (string, error) {
        token, err := security.RandomToken(32)
        if err != nil {
                return "", err
        }
        verification := &domain.EmailVerification{
                ID: uuid.NewString(), UserID: user.ID, TokenHash: security.HashToken(token),
                ExpiresAt: time.Now().UTC().Add(24 * time.Hour), CreatedAt: time.Now().UTC(),
        }
        if err := s.repo.CreateEmailVerification(verification); err != nil {
                return "", err
        }
        return s.cfg.AppURL + "/verify-email?token=" + token, nil
}

func (s *AuthService) VerifyEmail(token string) error {
        verification, err := s.repo.FindEmailVerification(security.HashToken(token))
        if err != nil {
                return ErrTokenInvalid
        }
        user, err := s.repo.FindUserByID(verification.UserID)
        if err != nil {
                return ErrTokenInvalid
        }
        user.EmailVerified = true
        user.UpdatedAt = time.Now().UTC()
        if err := s.repo.UpdateUser(user); err != nil {
                return err
        }
        return s.repo.MarkEmailVerificationUsed(verification.ID)
}

func (s *AuthService) RequestPasswordReset(email, ip string) error {
        user, err := s.repo.FindUserByEmail(strings.ToLower(strings.TrimSpace(email)))
        if err != nil {
                return nil
        }
        token, err := security.RandomToken(32)
        if err != nil {
                return err
        }
        reset := &domain.PasswordReset{
                ID: uuid.NewString(), UserID: user.ID, TokenHash: security.HashToken(token),
                ExpiresAt: time.Now().UTC().Add(time.Hour), CreatedAt: time.Now().UTC(),
        }
        if err := s.repo.CreatePasswordReset(reset); err != nil {
                return err
        }
        if s.emails != nil {
                link := s.cfg.AppURL + "/reset-password?token=" + token
                _ = s.emails.QueueTemplate("auth.password_reset", user.Email, map[string]string{
                        "name": user.Name, "url": link,
                }, "reset:"+reset.ID)
        }
        s.recordLogin(user.ID, user.Email, true, ip, "", "password_reset_requested")
        return nil
}

func (s *AuthService) ResetPassword(token, password string) error {
        if err := security.ValidatePassword(password); err != nil {
                return err
        }
        reset, err := s.repo.FindPasswordReset(security.HashToken(token))
        if err != nil {
                return ErrTokenInvalid
        }
        user, err := s.repo.FindUserByID(reset.UserID)
        if err != nil {
                return ErrTokenInvalid
        }
        hash, err := security.HashPassword(password)
        if err != nil {
                return err
        }
        user.PasswordHash = hash
        user.UpdatedAt = time.Now().UTC()
        if err := s.repo.UpdateUser(user); err != nil {
                return err
        }
        if err := s.repo.MarkPasswordResetUsed(reset.ID); err != nil {
                return err
        }
        return s.repo.RevokeAllSessions(user.ID)
}

func (s *AuthService) ChangePassword(userID, current, next string) error {
        user, err := s.repo.FindUserByID(userID)
        if err != nil {
                return err
        }
        if !security.VerifyPassword(current, user.PasswordHash) {
                return ErrInvalidCredentials
        }
        if err := security.ValidatePassword(next); err != nil {
                return err
        }
        hash, err := security.HashPassword(next)
        if err != nil {
                return err
        }
        user.PasswordHash = hash
        user.UpdatedAt = time.Now().UTC()
        return s.repo.UpdateUser(user)
}

func (s *AuthService) BootstrapAdmin() error {
        if s.cfg.AdminEmail == "" || s.cfg.AdminPassword == "" {
                return nil
        }
        // ADMIN_EMAIL mendukung beberapa akun admin sekaligus, dipisah koma
        // (mis. "danigtps@gmail.com,admin@mountstore.id"). Setiap akun dipromosikan
        // ke role admin; jika belum ada, dibuat dengan password dari ADMIN_PASSWORD.
        for _, raw := range strings.Split(s.cfg.AdminEmail, ",") {
                email := strings.ToLower(strings.TrimSpace(raw))
                if email == "" {
                        continue
                }
                if err := s.bootstrapAdminAccount(email); err != nil {
                        return err
                }
        }
        return nil
}

func (s *AuthService) bootstrapAdminAccount(email string) error {
        if existing, err := s.repo.FindUserByEmail(email); err == nil {
                update := false
                if existing.Role != domain.RoleAdmin || !existing.EmailVerified {
                        existing.Role = domain.RoleAdmin
                        existing.EmailVerified = true
                        update = true
                }
                // Pastikan password akun admin bootstrap selalu cocok dengan
                // ADMIN_PASSWORD (mis. DaniGTPS01) supaya login pasti berhasil.
                if existing.PasswordHash == "" || !security.VerifyPassword(s.cfg.AdminPassword, existing.PasswordHash) {
                        hash, err := security.HashPassword(s.cfg.AdminPassword)
                        if err != nil {
                                return err
                        }
                        existing.PasswordHash = hash
                        update = true
                }
                if !update {
                        return nil
                }
                existing.UpdatedAt = time.Now().UTC()
                return s.repo.UpdateUser(existing)
        }
        hash, err := security.HashPassword(s.cfg.AdminPassword)
        if err != nil {
                return err
        }
        now := time.Now().UTC()
        return s.repo.CreateUser(&domain.User{
                ID: uuid.NewString(), Name: s.cfg.AdminName, Email: email,
                PasswordHash: hash, Role: domain.RoleAdmin, Status: domain.UserActive,
                EmailVerified: true, CreatedAt: now, UpdatedAt: now,
        })
}

func (s *AuthService) recordLogin(userID, email string, success bool, ip, userAgent, reason string) {
        _ = s.repo.RecordLogin(&domain.LoginHistory{
                ID: uuid.NewString(), UserID: userID, Email: email, Success: success,
                IPAddress: ip, UserAgent: userAgent, Reason: reason, CreatedAt: time.Now().UTC(),
        })
}
