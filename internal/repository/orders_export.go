package repository

import (
        "strings"
        "time"

        "gorm.io/gorm"

        "mountstore/internal/domain"
)

type OrderFilter struct {
        UserID        string
        Search        string
        Status        string
        PaymentStatus string
        CreatedFrom   *time.Time
        CreatedTo     *time.Time
        JokiOnly      bool
}

type OrderExportRecord struct {
        OrderNumber   string     `gorm:"column:order_number"`
        UserName      string     `gorm:"column:user_name"`
        UserEmail     string     `gorm:"column:user_email"`
        ProductName   string     `gorm:"column:product_name"`
        ProductCode   string     `gorm:"column:product_code"`
        Quantity      int        `gorm:"column:quantity"`
        UnitPrice     int64      `gorm:"column:unit_price"`
        Total         int64      `gorm:"column:total"`
        Status        string     `gorm:"column:status"`
        PaymentStatus string     `gorm:"column:payment_status"`
        ExpiresAt     *time.Time `gorm:"column:expires_at"`
        PaidAt        *time.Time `gorm:"column:paid_at"`
        CreatedAt     time.Time  `gorm:"column:created_at"`
}

func filteredOrders(db *gorm.DB, filter OrderFilter) *gorm.DB {
        query := db.Model(&domain.Order{})
        if filter.UserID != "" {
                query = query.Where("orders.user_id = ?", filter.UserID)
        }
        if filter.Status != "" {
                query = query.Where("orders.status = ?", filter.Status)
        }
        if filter.PaymentStatus != "" {
                query = query.Where("orders.payment_status = ?", filter.PaymentStatus)
        }
        if filter.CreatedFrom != nil {
                query = query.Where("orders.created_at >= ?", *filter.CreatedFrom)
        }
        if filter.CreatedTo != nil {
                query = query.Where("orders.created_at <= ?", *filter.CreatedTo)
        }
        if search := strings.TrimSpace(filter.Search); search != "" {
                like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(search)) + "%"
                query = query.Joins("JOIN users ON users.id = orders.user_id").
                        Joins("LEFT JOIN products ON products.id = orders.product_id").
                        Where(`LOWER(orders.order_number) LIKE ? ESCAPE '\' OR LOWER(users.name) LIKE ? ESCAPE '\' OR LOWER(users.email) LIKE ? ESCAPE '\' OR LOWER(products.name) LIKE ? ESCAPE '\' OR LOWER(products.code) LIKE ? ESCAPE '\'`, like, like, like, like, like)
        } else if filter.JokiOnly {
                query = query.Joins("LEFT JOIN products ON products.id = orders.product_id")
        }
        if filter.JokiOnly {
                query = query.Where("LOWER(COALESCE(products.brand_slug, '')) LIKE ?", "joki%")
        }
        return query
}

func (r *Repository) ListOrdersFiltered(filter OrderFilter, limit, offset int) ([]domain.Order, int64, error) {
        query := filteredOrders(r.DB, filter)
        var total int64
        if err := query.Count(&total).Error; err != nil {
                return nil, 0, err
        }
        var orders []domain.Order
        err := query.Order("orders.created_at DESC").Limit(limit).Offset(offset).Find(&orders).Error
        return orders, total, err
}

func (r *Repository) ExportOrders(filter OrderFilter, limit, offset int) ([]OrderExportRecord, error) {
        query := filteredOrders(r.DB, filter)
        if strings.TrimSpace(filter.Search) == "" {
                query = query.Joins("JOIN users ON users.id = orders.user_id").
                        Joins("LEFT JOIN products ON products.id = orders.product_id")
        }
        query = query.Select("orders.order_number, users.name AS user_name, users.email AS user_email, COALESCE(products.name, '') AS product_name, COALESCE(products.code, '') AS product_code, orders.quantity, orders.unit_price, orders.total, orders.status, orders.payment_status, orders.expires_at, orders.paid_at, orders.created_at").
                Order("orders.created_at DESC").Limit(limit).Offset(offset)
        var records []OrderExportRecord
        err := query.Scan(&records).Error
        return records, err
}
