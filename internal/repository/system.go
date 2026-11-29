package repository

import (
        "time"

        "gorm.io/gorm"
        "gorm.io/gorm/clause"
        "mountstore/internal/domain"
)

func (r *Repository) CreateAudit(log *domain.AuditLog) error {
        return r.DB.Create(log).Error
}

func (r *Repository) ListAuditLogs(limit int) ([]domain.AuditLog, error) {
        var logs []domain.AuditLog
        err := r.DB.Order("created_at DESC").Limit(limit).Find(&logs).Error
        return logs, err
}

func (r *Repository) CreateSystemLog(log *domain.SystemLog) error {
        return r.DB.Create(log).Error
}

func (r *Repository) ListSystemLogs(limit int) ([]domain.SystemLog, error) {
        var logs []domain.SystemLog
        err := r.DB.Order("created_at DESC").Limit(limit).Find(&logs).Error
        return logs, err
}

func (r *Repository) EnqueueJob(job *domain.BackgroundJob) error {
        return enqueueJob(r.DB, job)
}

func enqueueJob(db *gorm.DB, job *domain.BackgroundJob) error {
        if job.DedupeKey == "" {
                return db.Create(job).Error
        }
        return db.Clauses(clause.OnConflict{DoNothing: true}).Create(job).Error
}

func (r *Repository) ClaimNextJob() (*domain.BackgroundJob, error) {
        var job domain.BackgroundJob
        err := r.DB.Transaction(func(tx *gorm.DB) error {
                if err := tx.Where("status = ? AND available_at <= ?", "pending", time.Now().UTC()).Order("available_at ASC").First(&job).Error; err != nil {
                        return err
                }
                now := time.Now().UTC()
                return tx.Model(&domain.BackgroundJob{}).Where("id = ? AND status = ?", job.ID, "pending").
                        Updates(map[string]interface{}{"status": "running", "started_at": now, "attempts": job.Attempts + 1}).Error
        })
        if err != nil {
                return nil, err
        }
        job.Attempts++
        return &job, nil
}

func (r *Repository) FinishJob(id string, jobErr error) error {
        now := time.Now().UTC()
        updates := map[string]interface{}{"status": "completed", "finished_at": now, "last_error": ""}
        if jobErr != nil {
                var job domain.BackgroundJob
                if err := r.DB.Select("id", "attempts", "max_attempts").Where("id = ?", id).First(&job).Error; err != nil {
                        return err
                }
                if job.Attempts < job.MaxAttempts {
                        updates["status"] = "pending"
                        updates["available_at"] = now.Add(time.Duration(job.Attempts) * time.Minute)
                        updates["started_at"] = nil
                } else {
                        updates["status"] = "failed"
                }
                updates["last_error"] = jobErr.Error()
        }
        return r.DB.Model(&domain.BackgroundJob{}).Where("id = ?", id).Updates(updates).Error
}

func (r *Repository) RetryJob(id string) error {
        return r.DB.Model(&domain.BackgroundJob{}).Where("id = ? AND status = ?", id, "failed").
                Updates(map[string]interface{}{"status": "pending", "available_at": time.Now().UTC(), "finished_at": nil, "last_error": ""}).Error
}

func (r *Repository) ListJobs(limit int) ([]domain.BackgroundJob, error) {
        var jobs []domain.BackgroundJob
        err := r.DB.Order("created_at DESC").Limit(limit).Find(&jobs).Error
        return jobs, err
}

func (r *Repository) CreateSyncLog(log *domain.SupplierSyncLog) error {
        return r.DB.Create(log).Error
}

func (r *Repository) ListSyncLogs(limit int) ([]domain.SupplierSyncLog, error) {
        var logs []domain.SupplierSyncLog
        err := r.DB.Order("started_at DESC").Limit(limit).Find(&logs).Error
        return logs, err
}

func (r *Repository) CreateBackup(backup *domain.DatabaseBackup) error {
        return r.DB.Create(backup).Error
}

func (r *Repository) ListBackups(limit int) ([]domain.DatabaseBackup, error) {
        var backups []domain.DatabaseBackup
        err := r.DB.Order("created_at DESC").Limit(limit).Find(&backups).Error
        return backups, err
}

func (r *Repository) FindBackup(id string) (*domain.DatabaseBackup, error) {
        var backup domain.DatabaseBackup
        err := r.DB.Where("id = ?", id).First(&backup).Error
        return &backup, err
}

func (r *Repository) CreateHealthLog(log *domain.SystemHealthLog) error {
        return r.DB.Create(log).Error
}

func (r *Repository) LatestHealth() ([]domain.SystemHealthLog, error) {
        var logs []domain.SystemHealthLog
        err := r.DB.Raw(`SELECT h.* FROM system_health_logs h JOIN (
                SELECT component, MAX(created_at) AS max_created FROM system_health_logs GROUP BY component
        ) latest ON latest.component = h.component AND latest.max_created = h.created_at`).Scan(&logs).Error
        return logs, err
}

type Overview struct {
        Revenue   int64 `json:"revenue"`
        Profit    int64 `json:"profit"`
        Orders    int64 `json:"orders"`
        Completed int64 `json:"completed"`
        Failed    int64 `json:"failed"`
        Pending   int64 `json:"pending"`
        Customers int64 `json:"customers"`
        Products  int64 `json:"products"`
}

func (r *Repository) Overview() (Overview, error) {
        var result Overview
        err := r.DB.Raw(`SELECT
                COALESCE(SUM(CASE WHEN o.payment_status = 'paid' THEN o.total ELSE 0 END), 0) AS revenue,
                COALESCE(SUM(CASE WHEN o.payment_status = 'paid' THEN o.total - (p.capital_price * o.quantity) ELSE 0 END), 0) AS profit,
                COUNT(*) AS orders,
                COALESCE(SUM(CASE WHEN o.status = 'completed' THEN 1 ELSE 0 END), 0) AS completed,
                COALESCE(SUM(CASE WHEN o.status = 'failed' THEN 1 ELSE 0 END), 0) AS failed,
                COALESCE(SUM(CASE WHEN o.status IN ('pending_payment', 'paid', 'processing') THEN 1 ELSE 0 END), 0) AS pending,
                (SELECT COUNT(*) FROM users WHERE role = 'customer') AS customers,
                (SELECT COUNT(*) FROM products WHERE status = 'active') AS products
                FROM orders o JOIN products p ON p.id = o.product_id`).Scan(&result).Error
        return result, err
}

func (r *Repository) RecentOrders(limit int) ([]domain.Order, error) {
        var orders []domain.Order
        err := r.DB.Order("created_at DESC").Limit(limit).Find(&orders).Error
        return orders, err
}

// ChartPoint adalah satu titik data grafik harian (pendapatan/pesanan).
type ChartPoint struct {
        Day     string `json:"day"`
        Revenue int64  `json:"revenue"`
        Orders  int64  `json:"orders"`
}

// ChartSlice adalah satu baris agregat (status pesanan / produk terlaris /
// kategori terlaris).
type ChartSlice struct {
        Label  string `json:"label"`
        Value  int64  `json:"value"`
        Revenue int64 `json:"revenue"`
}

// DashboardCharts mengembalikan seluruh agregat untuk grafik halaman
// ringkasan admin: tren 14 hari, breakdown status, produk & kategori
// terlaris, serta metode pembayaran terpopuler.
func (r *Repository) DashboardCharts() (daily []ChartPoint, statuses []ChartSlice, topProducts []ChartSlice, topCategories []ChartSlice, err error) {
        type dailyRow struct {
                Day     string
                Revenue int64
                Orders  int64
        }
        var rows []dailyRow
        if err = r.DB.Raw(`
                SELECT strftime('%Y-%m-%d', created_at, 'localtime') AS day,
                       COALESCE(SUM(CASE WHEN payment_status = 'paid' THEN total ELSE 0 END), 0) AS revenue,
                       COUNT(*) AS orders
                FROM orders
                WHERE created_at >= date('now', 'localtime', '-13 days', 'start of day')
                GROUP BY day ORDER BY day`).Scan(&rows).Error; err != nil {
                return nil, nil, nil, nil, err
        }
        byDay := make(map[string]dailyRow, len(rows))
        for _, row := range rows {
                byDay[row.Day] = row
        }
        daily = make([]ChartPoint, 0, 14)
        for i := 13; i >= 0; i-- {
                day := time.Now().AddDate(0, 0, -i).Format("2006-01-02")
                point := ChartPoint{Day: day}
                if row, ok := byDay[day]; ok {
                        point.Revenue = row.Revenue
                        point.Orders = row.Orders
                }
                daily = append(daily, point)
        }
        if err = r.DB.Raw(`
                SELECT COALESCE(status, 'unknown') AS label, COUNT(*) AS value
                FROM orders GROUP BY status ORDER BY value DESC`).Scan(&statuses).Error; err != nil {
                return nil, nil, nil, nil, err
        }
        if err = r.DB.Raw(`
                SELECT COALESCE(p.name, '(tanpa produk)') AS label, COUNT(*) AS value,
                       COALESCE(SUM(CASE WHEN o.payment_status = 'paid' THEN o.total ELSE 0 END), 0) AS revenue
                FROM orders o JOIN products p ON p.id = o.product_id
                GROUP BY p.id ORDER BY value DESC LIMIT 6`).Scan(&topProducts).Error; err != nil {
                return nil, nil, nil, nil, err
        }
        if err = r.DB.Raw(`
                SELECT COALESCE(c.name, '(tanpa kategori)') AS label, COUNT(*) AS value,
                       COALESCE(SUM(CASE WHEN o.payment_status = 'paid' THEN o.total ELSE 0 END), 0) AS revenue
                FROM orders o
                JOIN products p ON p.id = o.product_id
                LEFT JOIN categories c ON c.id = p.category_id
                GROUP BY c.id ORDER BY value DESC LIMIT 6`).Scan(&topCategories).Error; err != nil {
                return nil, nil, nil, nil, err
        }
        return daily, statuses, topProducts, topCategories, nil
}

func (r *Repository) DatabaseSize() (int64, error) {
        var pages, pageSize int64
        if err := r.DB.Raw("PRAGMA page_count").Scan(&pages).Error; err != nil {
                return 0, err
        }
        if err := r.DB.Raw("PRAGMA page_size").Scan(&pageSize).Error; err != nil {
                return 0, err
        }
        return pages * pageSize, nil
}
