package repository

import (
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"mountstore/internal/domain"
	"time"
)

var (
	ErrOAuthLinkRequired    = errors.New("akun dengan email ini sudah terdaftar; gunakan metode login yang tersedia")
	ErrOAuthAccountConflict = errors.New("akun Google tidak dapat ditautkan ke pengguna ini")
	ErrOAuthRegistrationOff = errors.New("registrasi akun Google sedang ditutup")
)

func (r *Repository) FindUserByEmail(email string) (*domain.User, error) {
	var user domain.User
	err := r.DB.Where("email = ?", email).First(&user).Error
	return &user, err
}
func (r *Repository) FindUserByID(id string) (*domain.User, error) {
	var user domain.User
	err := r.DB.Where("id = ?", id).First(&user).Error
	return &user, err
}
func (r *Repository) FindOAuthAccount(provider, providerUserID string) (*domain.OAuthAccount, error) {
	var account domain.OAuthAccount
	err := r.DB.Where("provider = ? AND provider_user_id = ?", provider, providerUserID).First(&account).Error
	return &account, err
}
func (r *Repository) CompleteGoogleLogin(googleID, email, name, avatar string, registrationEnabled bool, now time.Time) (*domain.User, error) {
	var user domain.User
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var account domain.OAuthAccount
		accountErr := tx.Where("provider = ? AND provider_user_id = ?", "google", googleID).First(&account).Error
		accountExists := accountErr == nil
		if accountExists {
			if err := tx.Where("id = ?", account.UserID).First(&user).Error; err != nil {
				return err
			}
		} else {
			if !errors.Is(accountErr, gorm.ErrRecordNotFound) {
				return accountErr
			}
			userErr := tx.Where("google_id = ?", googleID).First(&user).Error
			if errors.Is(userErr, gorm.ErrRecordNotFound) {
				userErr = tx.Where("email = ?", email).First(&user).Error
				if userErr == nil {
					return ErrOAuthLinkRequired
				}
				if !errors.Is(userErr, gorm.ErrRecordNotFound) {
					return userErr
				}
				if !registrationEnabled {
					return ErrOAuthRegistrationOff
				}
				user = domain.User{
					ID: uuid.NewString(), Name: name, Email: email, GoogleID: &googleID,
					AvatarURL: avatar, Role: domain.RoleCustomer, Status: domain.UserActive,
					EmailVerified: true, CreatedAt: now, UpdatedAt: now,
				}
				if err := tx.Create(&user).Error; err != nil {
					return err
				}
			} else if userErr != nil {
				return userErr
			}
		}
		if user.GoogleID != nil && *user.GoogleID != googleID {
			return ErrOAuthAccountConflict
		}
		user.GoogleID = &googleID
		user.EmailVerified = true
		if avatar != "" {
			user.AvatarURL = avatar
		}
		user.LastLoginAt = &now
		user.UpdatedAt = now
		if err := tx.Save(&user).Error; err != nil {
			return err
		}
		if !accountExists {
			account = domain.OAuthAccount{
				ID: uuid.NewString(), UserID: user.ID, Provider: "google", ProviderUserID: googleID, CreatedAt: now,
			}
			return tx.Create(&account).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &user, nil
}
func (r *Repository) CreateUser(user *domain.User) error {
	return r.DB.Create(user).Error
}
func (r *Repository) UpdateUser(user *domain.User) error {
	return r.DB.Save(user).Error
}
func (r *Repository) ListUsers(limit, offset int, search, role, status string) ([]domain.User, int64, error) {
	query := r.DB.Model(&domain.User{})
	if search != "" {
		query = query.Where("name LIKE ? OR email LIKE ?", "%"+search+"%", "%"+search+"%")
	}
	if role != "" {
		query = query.Where("role = ?", role)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var users []domain.User
	err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&users).Error
	return users, total, err
}
func (r *Repository) CountUsers() (int64, error) {
	var count int64
	err := r.DB.Model(&domain.User{}).Count(&count).Error
	return count, err
}
func (r *Repository) CreateSession(session *domain.Session) error {
	return r.DB.Create(session).Error
}
func (r *Repository) FindSession(tokenHash string) (*domain.Session, error) {
	var session domain.Session
	err := r.DB.Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?", tokenHash, time.Now().UTC()).First(&session).Error
	return &session, err
}
func (r *Repository) RevokeSession(id string) error {
	now := time.Now().UTC()
	return r.DB.Model(&domain.Session{}).Where("id = ?", id).Update("revoked_at", now).Error
}
func (r *Repository) RevokeAllSessions(userID string) error {
	now := time.Now().UTC()
	return r.DB.Model(&domain.Session{}).Where("user_id = ? AND revoked_at IS NULL", userID).Update("revoked_at", now).Error
}
func (r *Repository) ListSessions(userID string) ([]domain.Session, error) {
	var sessions []domain.Session
	err := r.DB.Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, time.Now().UTC()).Order("created_at DESC").Find(&sessions).Error
	return sessions, err
}
func (r *Repository) RecordLogin(history *domain.LoginHistory) error {
	return r.DB.Create(history).Error
}
func (r *Repository) LoginHistory(userID string, limit int) ([]domain.LoginHistory, error) {
	var history []domain.LoginHistory
	err := r.DB.Where("user_id = ?", userID).Order("created_at DESC").Limit(limit).Find(&history).Error
	return history, err
}
func (r *Repository) CreateEmailVerification(token *domain.EmailVerification) error {
	return r.DB.Create(token).Error
}
func (r *Repository) FindEmailVerification(tokenHash string) (*domain.EmailVerification, error) {
	var token domain.EmailVerification
	err := r.DB.Where("token_hash = ? AND used_at IS NULL AND expires_at > ?", tokenHash, time.Now().UTC()).First(&token).Error
	return &token, err
}
func (r *Repository) MarkEmailVerificationUsed(id string) error {
	now := time.Now().UTC()
	return r.DB.Model(&domain.EmailVerification{}).Where("id = ?", id).Update("used_at", now).Error
}
func (r *Repository) CreatePasswordReset(token *domain.PasswordReset) error {
	return r.DB.Create(token).Error
}
func (r *Repository) FindPasswordReset(tokenHash string) (*domain.PasswordReset, error) {
	var token domain.PasswordReset
	err := r.DB.Where("token_hash = ? AND used_at IS NULL AND expires_at > ?", tokenHash, time.Now().UTC()).First(&token).Error
	return &token, err
}
func (r *Repository) MarkPasswordResetUsed(id string) error {
	now := time.Now().UTC()
	return r.DB.Model(&domain.PasswordReset{}).Where("id = ?", id).Update("used_at", now).Error
}
func (r *Repository) EnsureTwoFactorSettings(userID string) error {
	return r.DB.FirstOrCreate(&domain.TwoFactorSettings{UserID: userID}, domain.TwoFactorSettings{UserID: userID}).Error
}

func (r *Repository) FirstAdmin() *domain.User {
	var user domain.User
	if err := r.DB.Where("role = ?", domain.RoleAdmin).Order("created_at ASC").First(&user).Error; err != nil {
		return nil
	}
	return &user
}

// InvalidateEmailVerifications menandai semua token verifikasi aktif milik
// user sebagai terpakai (dipakai saat kirim ulang token baru).
func (r *Repository) InvalidateEmailVerifications(userID string) error {
	return r.DB.Model(&domain.EmailVerification{}).
		Where("user_id = ? AND used_at IS NULL", userID).
		Update("used_at", time.Now().UTC()).Error
}
