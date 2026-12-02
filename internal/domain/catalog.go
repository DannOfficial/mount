package domain

import (
	"gorm.io/gorm"
	"time"
)

type Category struct {
	ID          string         `gorm:"primaryKey;size:36" json:"id"`
	Name        string         `gorm:"size:100;not null" json:"name"`
	Slug        string         `gorm:"uniqueIndex;size:120;not null" json:"slug"`
	Description string         `gorm:"size:500" json:"description"`
	Icon        string         `gorm:"size:80" json:"icon"`
	SortOrder   int            `json:"sort_order"`
	Active      bool           `gorm:"not null;default:true" json:"active"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}
type Product struct {
	ID              string         `gorm:"primaryKey;size:36" json:"id"`
	Code            string         `gorm:"uniqueIndex;size:80;not null" json:"code"`
	Name            string         `gorm:"size:180;not null;index" json:"name"`
	Slug            string         `gorm:"uniqueIndex;size:200;not null" json:"slug"`
	CategoryID      string         `gorm:"index;size:36;not null" json:"category_id"`
	Description     string         `gorm:"type:text" json:"description"`
	ImageURL        string         `gorm:"size:500" json:"image_url"`
	Brand           string         `gorm:"size:100;index" json:"brand"`
	SupplierType    string         `gorm:"size:100" json:"supplier_type"`
	ProductType     string         `gorm:"size:32;not null;default:prepaid" json:"product_type"`
	FulfillmentMode string         `gorm:"size:16;not null;default:auto" json:"fulfillment_mode"`
	SupplierID      *string        `gorm:"index;size:36" json:"-"`
	SupplierSKU     string         `gorm:"size:120" json:"-"`
	CapitalPrice    int64          `gorm:"not null;default:0" json:"-"`
	SellingPrice    int64          `gorm:"not null;default:0" json:"selling_price"`
	Stock           int            `gorm:"not null;default:0" json:"stock"`
	UnlimitedStock  bool           `gorm:"not null;default:false" json:"unlimited_stock"`
	Sold            int64          `gorm:"not null;default:0" json:"sold"`
	Status          string         `gorm:"size:24;not null;default:active;index" json:"status"`
	Visible         bool           `gorm:"not null;default:true" json:"visible"`
	Featured        bool           `gorm:"not null;default:false" json:"featured"`
	Popular         bool           `gorm:"not null;default:false" json:"popular"`
	RequiredFields  string         `gorm:"type:text;default:'[]'" json:"required_fields"`
	BrandSlug       string         `gorm:"column:brand_slug;size:120;index" json:"brand_slug"`
	GroupName       string         `gorm:"column:group_name;size:120" json:"group_name"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

func (p Product) HasSupplier(id string) bool {
	return p.SupplierID != nil && *p.SupplierID == id
}

type Supplier struct {
	ID             string     `gorm:"primaryKey;size:36" json:"id"`
	Code           string     `gorm:"uniqueIndex;size:32;not null" json:"code"`
	Name           string     `gorm:"size:100;not null" json:"name"`
	Enabled        bool       `gorm:"not null;default:false" json:"enabled"`
	Priority       int        `gorm:"not null;default:100" json:"priority"`
	Primary        bool       `gorm:"column:is_primary;not null;default:false" json:"primary"`
	BaseURL        string     `gorm:"size:300" json:"base_url"`
	Status         string     `gorm:"size:32;not null;default:unconfigured" json:"status"`
	Balance        int64      `gorm:"not null;default:0" json:"balance"`
	LastCheckAt    *time.Time `json:"last_check_at,omitempty"`
	LastSyncAt     *time.Time `json:"last_sync_at,omitempty"`
	LastError      string     `gorm:"size:500" json:"last_error,omitempty"`
	TimeoutSeconds int        `gorm:"not null;default:20" json:"timeout_seconds"`
	RetryCount     int        `gorm:"not null;default:2" json:"retry_count"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}
type SupplierProduct struct {
	ID             string     `gorm:"primaryKey;size:36" json:"id"`
	SupplierID     string     `gorm:"index:idx_supplier_sku,unique;size:36;not null" json:"supplier_id"`
	ProductID      string     `gorm:"index;size:36" json:"product_id"`
	SupplierSKU    string     `gorm:"index:idx_supplier_sku,unique;size:120;not null" json:"supplier_sku"`
	Cost           int64      `json:"cost"`
	Stock          int        `json:"stock"`
	UnlimitedStock bool       `json:"unlimited_stock"`
	Status         string     `gorm:"size:32" json:"status"`
	LastSyncedAt   *time.Time `json:"last_synced_at,omitempty"`
}
