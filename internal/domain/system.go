package domain

import (
	"time"

	"github.com/google/uuid"
)

// NewID menghasilkan identifier UUID untuk entitas baru.
func NewID() string {
	return uuid.NewString()
}

type AuditLog struct {
	ID        string    `gorm:"primaryKey;size:36" json:"id"`
	UserID    string    `gorm:"index;size:36" json:"user_id"`
	Action    string    `gorm:"size:80;not null" json:"action"`
	Entity    string    `gorm:"size:80" json:"entity"`
	EntityID  string    `gorm:"size:80" json:"entity_id"`
	Detail    string    `gorm:"type:text" json:"detail"`
	IPAddress string    `gorm:"size:64" json:"ip_address"`
	CreatedAt time.Time `json:"created_at"`
}
type SystemLog struct {
	ID        string    `gorm:"primaryKey;size:36" json:"id"`
	Level     string    `gorm:"size:16;not null" json:"level"`
	Component string    `gorm:"size:40;not null" json:"component"`
	Message   string    `gorm:"type:text;not null" json:"message"`
	Detail    string    `gorm:"type:text" json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}
type BackgroundJob struct {
	ID          string     `gorm:"primaryKey;size:36" json:"id"`
	Type        string     `gorm:"size:40;not null;index" json:"type"`
	Payload     string     `gorm:"type:text;not null" json:"-"`
	DedupeKey   string     `gorm:"size:120;index" json:"-"`
	Status      string     `gorm:"size:24;not null;default:pending;index" json:"status"`
	Attempts    int        `gorm:"not null;default:0" json:"attempts"`
	MaxAttempts int        `gorm:"not null;default:3" json:"max_attempts"`
	AvailableAt time.Time  `gorm:"index;not null" json:"available_at"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	LastError   string     `gorm:"size:500" json:"last_error,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}
type SupplierSyncLog struct {
	ID         string     `gorm:"primaryKey;size:36" json:"id"`
	SupplierID string     `gorm:"index;size:36" json:"supplier_id"`
	Status     string     `gorm:"size:32" json:"status"`
	Records    int        `json:"records"`
	Failed     int        `json:"failed"`
	Error      string     `gorm:"size:500" json:"error,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	DurationMS int64      `json:"duration_ms"`
}
type DatabaseBackup struct {
	ID        string    `gorm:"primaryKey;size:36" json:"id"`
	Filename  string    `gorm:"size:255;not null" json:"filename"`
	SizeBytes int64     `json:"size_bytes"`
	Integrity string    `gorm:"size:32" json:"integrity"`
	Status    string    `gorm:"size:32;not null;default:completed" json:"status"`
	CreatedBy string    `gorm:"size:36" json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}
type SystemHealthLog struct {
	ID        string    `gorm:"primaryKey;size:36" json:"id"`
	Component string    `gorm:"size:40;not null" json:"component"`
	Status    string    `gorm:"size:24;not null" json:"status"`
	LatencyMS int64     `json:"latency_ms"`
	Detail    string    `gorm:"size:500" json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}
type EmailTemplate struct {
	ID        string    `gorm:"primaryKey;size:36" json:"id"`
	Code      string    `gorm:"uniqueIndex;size:80;not null" json:"code"`
	Name      string    `gorm:"size:120;not null" json:"name"`
	Subject   string    `gorm:"size:300;not null" json:"subject"`
	Body      string    `gorm:"type:text;not null" json:"body"`
	Variables string    `gorm:"type:text;not null;default:'[]'" json:"variables"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type EmailDeliveryLog struct {
	ID           string     `gorm:"primaryKey;size:36" json:"id"`
	JobID        string     `gorm:"uniqueIndex;size:36;not null" json:"job_id"`
	TemplateCode string     `gorm:"index;size:80;not null" json:"template_code"`
	Recipient    string     `gorm:"index;size:190;not null" json:"recipient"`
	Status       string     `gorm:"index;size:24;not null;default:queued" json:"status"`
	Attempts     int        `gorm:"not null;default:0" json:"attempts"`
	LastError    string     `gorm:"size:500" json:"last_error,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	AcceptedAt   *time.Time `json:"accepted_at,omitempty"`
}
