package worker

import (
        "context"
        "encoding/json"
        "errors"
        "fmt"
        "github.com/google/uuid"
        "gorm.io/gorm"
        "log"
        "mountstore/internal/config"
        "mountstore/internal/domain"
        "mountstore/internal/email"
        "mountstore/internal/repository"
        "mountstore/internal/service"
        "time"
)

type Worker struct {
        repo     *repository.Repository
        cfg      *config.Config
        commerce *service.CommerceService
        email    *email.Service
        notify   *service.NotificationService
        interval time.Duration
}

func New(repo *repository.Repository, cfg *config.Config, commerce *service.CommerceService, emailService *email.Service, notify *service.NotificationService) *Worker {
        return &Worker{repo: repo, cfg: cfg, commerce: commerce, email: emailService, notify: notify, interval: time.Duration(cfg.WorkerIntervalSeconds) * time.Second}
}
func (w *Worker) Start(ctx context.Context) {
        go w.loop(ctx)
}
func (w *Worker) loop(ctx context.Context) {
        ticker := time.NewTicker(w.interval)
        scheduler := time.NewTicker(time.Minute)
        defer ticker.Stop()
        defer scheduler.Stop()
        w.runDue(ctx)
        w.monitor(ctx)
        for {
                select {
                case <-ctx.Done():
                        return
                case <-ticker.C:
                        w.runDue(ctx)
                        w.monitor(ctx)
                case <-scheduler.C:
                        w.schedule(ctx)
                }
        }
}
func (w *Worker) runDue(ctx context.Context) {
        if !w.repo.Gate.TryAcquire() {
                return
        }
        defer w.repo.Gate.Release()
        for i := 0; i < 10; i++ {
                job, err := w.repo.ClaimNextJob()
                if errors.Is(err, gorm.ErrRecordNotFound) {
                        return
                }
                if err != nil {
                        log.Printf("worker claim: %v", err)
                        return
                }
                start := time.Now()
                jobErr := w.handle(ctx, job)
                _ = w.repo.CreateSystemLog(&domain.SystemLog{
                        ID: uuid.NewString(), Level: map[bool]string{true: "error", false: "info"}[jobErr != nil],
                        Component: "worker", Message: job.Type, Detail: fmt.Sprintf("duration_ms=%d error=%v", time.Since(start).Milliseconds(), jobErr), CreatedAt: time.Now().UTC(),
                })
                if err := w.repo.FinishJob(job.ID, jobErr); err != nil {
                        log.Printf("worker finish: %v", err)
                }
        }
}
func (w *Worker) handle(ctx context.Context, job *domain.BackgroundJob) error {
        switch job.Type {
        case "order.process":
                var payload struct {
                        OrderID string `json:"order_id"`
                }
                if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
                        return err
                }
                return w.commerce.ProcessOrder(ctx, payload.OrderID)
        case "payment.reconcile":
                return w.commerce.ReconcilePayments(ctx)
        case "payout.monitor":
                return w.commerce.MonitorPayouts(ctx)
        case "supplier.sync":
                var payload struct {
                        SupplierID string `json:"supplier_id"`
                }
                if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
                        return err
                }
                return w.commerce.SyncSupplier(ctx, payload.SupplierID)
        case "supplier.health":
                var payload struct {
                        SupplierID string `json:"supplier_id"`
                }
                if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
                        return err
                }
                _, err := w.commerce.TestSupplier(ctx, payload.SupplierID)
                return err
        case "email.send":
                err := w.email.Deliver(ctx, job.Payload)
                w.email.RecordResult(job.ID, job.Attempts, err)
                return err
        case "broadcast.send":
                var payload struct {
                        BroadcastID string `json:"broadcast_id"`
                }
                if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
                        return err
                }
                broadcast, err := w.repo.FindBroadcast(payload.BroadcastID)
                if err != nil {
                        return err
                }
                if broadcast.Status == "scheduled" && (broadcast.ScheduledAt == nil || time.Now().UTC().Before(*broadcast.ScheduledAt)) {
                        return nil
                }
                err = w.notify.Broadcast(broadcast)
                _ = w.repo.CompleteBroadcast(broadcast.ID, err)
                return err
        default:
                return fmt.Errorf("unknown job type: %s", job.Type)
        }
}
func (w *Worker) monitor(ctx context.Context) {
        if !w.repo.Gate.TryAcquire() {
                return
        }
        defer w.repo.Gate.Release()
        orders, err := w.repo.PendingOrders(25)
        if err == nil {
                for i := range orders {
                        if time.Since(orders[i].UpdatedAt) < time.Minute {
                                continue
                        }
                        if orders[i].NextStatusCheckAt != nil && time.Now().Before(*orders[i].NextStatusCheckAt) {
                                continue
                        }
                        payload, _ := json.Marshal(map[string]string{"order_id": orders[i].ID})
                        var existing int64
                        _ = w.repo.DB.Model(&domain.BackgroundJob{}).Where("type = ? AND status IN ? AND payload = ?", "order.process", []string{"pending", "running"}, string(payload)).Count(&existing).Error
                        if existing == 0 {
                                now := time.Now().UTC()
                                _ = w.repo.EnqueueJob(&domain.BackgroundJob{ID: uuid.NewString(), Type: "order.process", Payload: string(payload), Status: "pending", MaxAttempts: 8, AvailableAt: now, CreatedAt: now, UpdatedAt: now})
                        }
                }
        }
        payments, err := w.repo.PendingPayments(25)
        if err == nil && len(payments) > 0 {
                now := time.Now().UTC()
                payload, _ := json.Marshal(map[string]string{})
                var existing int64
                _ = w.repo.DB.Model(&domain.BackgroundJob{}).Where("type = ? AND status IN ?", "payment.reconcile", []string{"pending", "running"}).Count(&existing).Error
                if existing == 0 {
                        _ = w.repo.EnqueueJob(&domain.BackgroundJob{ID: uuid.NewString(), Type: "payment.reconcile", Payload: string(payload), Status: "pending", MaxAttempts: 3, AvailableAt: now, CreatedAt: now, UpdatedAt: now})
                }
        }
        // Monitor pencairan hotelmurah: status order hotelmurah dicek otomatis
        // (QRIS dipantau sampai lunas / gagal → refund saldo admin).
        payouts, err := w.commerce.PendingPayouts(20)
        if err == nil && len(payouts) > 0 {
                now := time.Now().UTC()
                payload, _ := json.Marshal(map[string]string{})
                var existing int64
                _ = w.repo.DB.Model(&domain.BackgroundJob{}).Where("type = ? AND status IN ?", "payout.monitor", []string{"pending", "running"}).Count(&existing).Error
                if existing == 0 {
                        _ = w.repo.EnqueueJob(&domain.BackgroundJob{ID: uuid.NewString(), Type: "payout.monitor", Payload: string(payload), Status: "pending", MaxAttempts: 3, AvailableAt: now, CreatedAt: now, UpdatedAt: now})
                }
        }
}
func (w *Worker) schedule(ctx context.Context) {
        if !w.repo.Gate.TryAcquire() {
                return
        }
        defer w.repo.Gate.Release()
        suppliers, err := w.repo.ListSuppliers()
        if err == nil {
                for i := range suppliers {
                        if !suppliers[i].Enabled {
                                continue
                        }
                        if suppliers[i].LastSyncAt != nil && time.Since(*suppliers[i].LastSyncAt) < time.Duration(w.cfg.SyncIntervalMinutes)*time.Minute {
                                continue
                        }
                        payload, _ := json.Marshal(map[string]string{"supplier_id": suppliers[i].ID})
                        var existing int64
                        _ = w.repo.DB.Model(&domain.BackgroundJob{}).Where("type = ? AND status IN ? AND payload = ?", "supplier.sync", []string{"pending", "running"}, string(payload)).Count(&existing).Error
                        if existing == 0 {
                                now := time.Now().UTC()
                                _ = w.repo.EnqueueJob(&domain.BackgroundJob{ID: uuid.NewString(), Type: "supplier.sync", Payload: string(payload), Status: "pending", MaxAttempts: 3, AvailableAt: now, CreatedAt: now, UpdatedAt: now})
                        }
                }
        }
        broadcasts, _ := w.repo.ListBroadcasts(100)
        for i := range broadcasts {
                if broadcasts[i].Status == "scheduled" && broadcasts[i].ScheduledAt != nil && !time.Now().Before(*broadcasts[i].ScheduledAt) {
                        payload, _ := json.Marshal(map[string]string{"broadcast_id": broadcasts[i].ID})
                        now := time.Now().UTC()
                        _ = w.repo.EnqueueJob(&domain.BackgroundJob{ID: uuid.NewString(), Type: "broadcast.send", Payload: string(payload), DedupeKey: fmt.Sprintf("broadcast:%s:%d", broadcasts[i].ID, broadcasts[i].ScheduledAt.UnixNano()), Status: "pending", MaxAttempts: 5, AvailableAt: now, CreatedAt: now, UpdatedAt: now})
                }
        }
}
