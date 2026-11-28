package domain

import "time"

const (
        RoleCustomer = "customer"
        RoleAdmin    = "admin"

        UserActive    = "active"
        UserSuspended = "suspended"
)

type User struct {
        ID              string     `gorm:"primaryKey;size:36" json:"id"`
        Name            string     `gorm:"size:120;not null" json:"name"`
        Email           string     `gorm:"uniqueIndex;size:190;not null" json:"email"`
        Phone           string     `gorm:"index;size:20;not null;default:''" json:"phone"`
        TermsAcceptedAt *time.Time `json:"terms_accepted_at,omitempty"`
        PasswordHash    string     `gorm:"size:255" json:"-"`
        Role            string     `gorm:"size:24;not null;default:customer" json:"role"`
        Status          string     `gorm:"size:24;not null;default:active" json:"status"`
        EmailVerified   bool       `gorm:"not null;default:false" json:"email_verified"`
        GoogleID        *string    `gorm:"uniqueIndex;size:120" json:"-"`
        AvatarURL       string     `gorm:"size:500" json:"avatar_url,omitempty"`
        Balance         int64      `gorm:"not null;default:0" json:"balance"`
        PINHash         string     `gorm:"size:255;not null;default:''" json:"-"`
        ReferralCode    string     `gorm:"size:24;index;not null;default:''" json:"referral_code"`
        ReferredBy      string     `gorm:"size:24;not null;default:''" json:"-"`
        ResellerUntil   *time.Time `json:"reseller_until,omitempty"`
        LastLoginAt     *time.Time `json:"last_login_at,omitempty"`
        CreatedAt       time.Time  `json:"created_at"`
        UpdatedAt       time.Time  `json:"updated_at"`
}

func (u *User) IsReseller() bool {
        if u == nil || u.ResellerUntil == nil {
                return false
        }
        return u.ResellerUntil.After(time.Now())
}

type Session struct {
        ID        string     `gorm:"primaryKey;size:36" json:"-"`
        UserID    string     `gorm:"index;size:36;not null" json:"-"`
        TokenHash string     `gorm:"uniqueIndex;size:64;not null" json:"-"`
        CSRFToken string     `gorm:"size:64;not null" json:"-"`
        ExpiresAt time.Time  `gorm:"index;not null" json:"-"`
        CreatedAt time.Time  `json:"created_at"`
        RevokedAt *time.Time `json:"-"`
        UserAgent string     `gorm:"size:300" json:"-"`
        IPAddress string     `gorm:"size:64" json:"-"`
}

func (Session) TableName() string { return "user_sessions" }

type EmailVerification struct {
        ID        string `gorm:"primaryKey;size:36"`
        UserID    string `gorm:"index;size:36;not null"`
        TokenHash string `gorm:"uniqueIndex;size:64;not null"`
        ExpiresAt time.Time
        UsedAt    *time.Time
        CreatedAt time.Time
}

type PasswordReset struct {
        ID        string `gorm:"primaryKey;size:36"`
        UserID    string `gorm:"index;size:36;not null"`
        TokenHash string `gorm:"uniqueIndex;size:64;not null"`
        ExpiresAt time.Time
        UsedAt    *time.Time
        CreatedAt time.Time
}

type LoginHistory struct {
        ID        string `gorm:"primaryKey;size:36"`
        UserID    string `gorm:"index;size:36"`
        Email     string `gorm:"size:190;index"`
        Success   bool
        IPAddress string `gorm:"size:64"`
        UserAgent string `gorm:"size:300"`
        Reason    string `gorm:"size:120"`
        CreatedAt time.Time
}

type OAuthAccount struct {
        ID             string `gorm:"primaryKey;size:36"`
        UserID         string `gorm:"index;size:36;not null"`
        Provider       string `gorm:"size:32;not null"`
        ProviderUserID string `gorm:"size:120;not null"`
        CreatedAt      time.Time
}

func (OAuthAccount) TableName() string { return "oauth_accounts" }

type TwoFactorSettings struct {
        UserID    string `gorm:"primaryKey;size:36"`
        Enabled   bool
        Secret    string `gorm:"size:255"`
        UpdatedAt time.Time
}

type WalletTransaction struct {
        ID           string    `gorm:"primaryKey;size:36" json:"id"`
        UserID       string    `gorm:"index:idx_wallet_user_time;size:36;not null" json:"user_id"`
        Kind         string    `gorm:"size:32;not null" json:"kind"`
        Amount       int64     `gorm:"not null" json:"amount"`
        BalanceAfter int64     `gorm:"not null" json:"balance_after"`
        Reference    string    `gorm:"size:80;index" json:"reference,omitempty"`
        Note        string    `gorm:"size:300" json:"note,omitempty"`
        CreatedAt    time.Time `gorm:"index:idx_wallet_user_time" json:"created_at"`
}

func (WalletTransaction) TableName() string { return "wallet_transactions" }

const (
        WalletKindTopup      = "topup"
        WalletKindPurchase  = "purchase"
        WalletKindRefund    = "refund"
        WalletKindReferral  = "referral"
        WalletKindAdminSend = "admin_send"
        WalletKindAdjust    = "adjust"
)

type Voucher struct {
        ID            string     `gorm:"primaryKey;size:36" json:"id"`
        Code          string     `gorm:"uniqueIndex;size:40;not null" json:"code"`
        Kind          string     `gorm:"size:16;not null;default:percent" json:"kind"`
        Value         int64      `gorm:"not null" json:"value"`
        MaxDiscount   int64      `json:"max_discount"`
        MinSpend      int64      `json:"min_spend"`
        UsageLimit    int        `json:"usage_limit"`
        PerUserLimit  int        `json:"per_user_limit"`
        UsedCount     int        `json:"used_count"`
        Active        bool       `gorm:"not null;default:true" json:"active"`
        StartsAt      *time.Time `json:"starts_at,omitempty"`
        ExpiresAt     *time.Time `json:"expires_at,omitempty"`
        Note          string     `gorm:"size:300" json:"note,omitempty"`
        CreatedAt     time.Time  `json:"created_at"`
        UpdatedAt     time.Time  `json:"updated_at"`
}

type VoucherRedemption struct {
        ID        string    `gorm:"primaryKey;size:36" json:"id"`
        VoucherID string    `gorm:"index;size:36;not null" json:"voucher_id"`
        UserID    string    `gorm:"index;size:36" json:"user_id"`
        OrderID   string    `gorm:"index;size:36;not null" json:"order_id"`
        Code      string    `gorm:"size:40" json:"code"`
        Discount  int64     `gorm:"not null" json:"discount"`
        CreatedAt time.Time `json:"created_at"`
}

func (VoucherRedemption) TableName() string { return "voucher_redemptions" }
