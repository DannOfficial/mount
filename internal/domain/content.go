package domain

import "time"

type Notification struct {
        ID          string     `gorm:"primaryKey;size:36" json:"id"`
        UserID      string     `gorm:"index;size:36;not null;uniqueIndex:idx_notifications_broadcast_user,priority:2" json:"user_id"`
        BroadcastID *string    `gorm:"size:36;uniqueIndex:idx_notifications_broadcast_user,priority:1" json:"broadcast_id,omitempty"`
        Type        string     `gorm:"size:40;not null" json:"type"`
        Title       string     `gorm:"size:160;not null" json:"title"`
        Message     string     `gorm:"type:text;not null" json:"message"`
        ReadAt      *time.Time `json:"read_at,omitempty"`
        CreatedAt   time.Time  `json:"created_at"`
}

type Setting struct {
        Key       string    `gorm:"primaryKey;size:120" json:"key"`
        Value     string    `gorm:"type:text;not null" json:"value"`
        Category  string    `gorm:"size:40;not null" json:"category"`
        UpdatedAt time.Time `json:"updated_at"`
}

type Broadcast struct {
        ID               string     `gorm:"primaryKey;size:36" json:"id"`
        Title            string     `gorm:"size:160;not null" json:"title"`
        Message          string     `gorm:"type:text;not null" json:"message"`
        Type             string     `gorm:"size:32;not null;default:in_app" json:"type"`
        Category         string     `gorm:"size:32;not null;default:announcement" json:"category"`
        Audience         string     `gorm:"size:40;not null;default:all" json:"audience"`
        Role             string     `gorm:"size:24;not null;default:''" json:"role,omitempty"`
        RegisteredAfter  *time.Time `json:"registered_after,omitempty"`
        RegisteredBefore *time.Time `json:"registered_before,omitempty"`
        UserIDs          string     `gorm:"type:text;not null;default:'[]'" json:"user_ids"`
        Status           string     `gorm:"size:24;not null;default:draft;index" json:"status"`
        ScheduledAt      *time.Time `json:"scheduled_at,omitempty"`
        SentAt           *time.Time `json:"sent_at,omitempty"`
        CreatedBy        string     `gorm:"size:36" json:"created_by"`
        CreatedAt        time.Time  `json:"created_at"`
        UpdatedAt        time.Time  `json:"updated_at"`
        DeletedAt        *time.Time `gorm:"index" json:"-"`
        LastError        string     `gorm:"type:text" json:"last_error,omitempty"`
}

type NotificationPreference struct {
        UserID                   string    `gorm:"primaryKey;size:36" json:"user_id"`
        PromotionalEmailDisabled bool      `gorm:"not null;default:false" json:"promotional_email_disabled"`
        UpdatedAt                time.Time `json:"updated_at"`
}

type BroadcastDelivery struct {
        ID          string     `gorm:"primaryKey;size:36" json:"id"`
        BroadcastID string     `gorm:"index;size:36;not null;uniqueIndex:idx_broadcast_delivery_recipient,priority:1" json:"broadcast_id"`
        UserID      string     `gorm:"index;size:36;not null;uniqueIndex:idx_broadcast_delivery_recipient,priority:2" json:"user_id"`
        Channel     string     `gorm:"size:16;not null;uniqueIndex:idx_broadcast_delivery_recipient,priority:3" json:"channel"`
        Status      string     `gorm:"size:24;not null;default:pending;index" json:"status"`
        Error       string     `gorm:"size:500" json:"error,omitempty"`
        CreatedAt   time.Time  `json:"created_at"`
        SentAt      *time.Time `json:"sent_at,omitempty"`
        ReadAt      *time.Time `json:"read_at,omitempty"`
}

type Marquee struct {
        ID        string     `gorm:"primaryKey;size:36" json:"id"`
        Text      string     `gorm:"size:300;not null" json:"text"`
        Link      string     `gorm:"size:500" json:"link,omitempty"`
        Direction string     `gorm:"size:16;not null;default:left" json:"direction"`
        Speed     int        `gorm:"not null;default:28" json:"speed"`
        Position  string     `gorm:"size:24;not null;default:header" json:"position"`
        Active    bool       `gorm:"not null;default:true" json:"active"`
        SortOrder int        `json:"sort_order"`
        StartsAt  *time.Time `json:"starts_at,omitempty"`
        EndsAt    *time.Time `json:"ends_at,omitempty"`
        CreatedAt time.Time  `json:"created_at"`
        UpdatedAt time.Time  `json:"updated_at"`
}

type Announcement struct {
        ID        string    `gorm:"primaryKey;size:36" json:"id"`
        Title     string    `gorm:"size:160;not null" json:"title"`
        Body      string    `gorm:"type:text" json:"body"`
        Active    bool      `json:"active"`
        CreatedAt time.Time `json:"created_at"`
        UpdatedAt time.Time `json:"updated_at"`
}

type Banner struct {
        ID          string     `gorm:"primaryKey;size:36" json:"id"`
        Title       string     `gorm:"size:160" json:"title"`
        ImageURL    string     `gorm:"size:500" json:"image_url"`
        Link        string     `gorm:"size:500" json:"link"`
        ProductSlug string     `gorm:"size:200" json:"product_slug"`
        Position    string     `gorm:"size:24;not null;default:home" json:"position"`
        Placement   int        `gorm:"not null;default:0" json:"placement"`
        Active      bool       `gorm:"not null;default:true" json:"active"`
        StartsAt    *time.Time `json:"starts_at,omitempty"`
        EndsAt      *time.Time `json:"ends_at,omitempty"`
        CreatedAt   time.Time  `json:"created_at"`
        UpdatedAt   time.Time  `json:"updated_at"`
}
