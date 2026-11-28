package repository

import (
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mountstore/internal/domain"
)

func (r *Repository) ListEmailTemplates() ([]domain.EmailTemplate, error) {
	var templates []domain.EmailTemplate
	err := r.DB.Order("code ASC").Find(&templates).Error
	return templates, err
}

func (r *Repository) FindEmailTemplate(code string) (*domain.EmailTemplate, error) {
	var template domain.EmailTemplate
	err := r.DB.Where("code = ?", code).First(&template).Error
	return &template, err
}

func (r *Repository) SaveEmailTemplate(template *domain.EmailTemplate) error {
	return r.DB.Save(template).Error
}

func (r *Repository) EnqueueEmailDelivery(log *domain.EmailDeliveryLog, job *domain.BackgroundJob) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if job.DedupeKey != "" {
			var existing int64
			if err := tx.Model(&domain.BackgroundJob{}).Where("dedupe_key = ?", job.DedupeKey).Count(&existing).Error; err != nil {
				return err
			}
			if existing > 0 {
				return nil
			}
		}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(job)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		return tx.Create(log).Error
	})
}

func (r *Repository) UpdateEmailDeliveryResult(jobID string, attempts int, status, lastError string, acceptedAt *time.Time) error {
	return r.DB.Model(&domain.EmailDeliveryLog{}).Where("job_id = ?", jobID).Updates(map[string]interface{}{
		"status": status, "attempts": attempts, "last_error": lastError,
		"accepted_at": acceptedAt, "updated_at": time.Now().UTC(),
	}).Error
}

type EmailDeliveryFilter struct {
	Search       string
	Status       string
	TemplateCode string
}

func (r *Repository) ListEmailDeliveryLogs(filter EmailDeliveryFilter, limit, offset int) ([]domain.EmailDeliveryLog, int64, error) {
	query := r.DB.Model(&domain.EmailDeliveryLog{})
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.TemplateCode != "" {
		query = query.Where("template_code = ?", filter.TemplateCode)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(search)) + "%"
		query = query.Where(`LOWER(recipient) LIKE ? ESCAPE '\' OR LOWER(template_code) LIKE ? ESCAPE '\'`, like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []domain.EmailDeliveryLog
	err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&logs).Error
	return logs, total, err
}

func (r *Repository) RetryEmailDelivery(id string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var delivery domain.EmailDeliveryLog
		if err := tx.Where("id = ?", id).First(&delivery).Error; err != nil {
			return err
		}
		if delivery.Status != "failed" {
			return gorm.ErrRecordNotFound
		}
		result := tx.Model(&domain.BackgroundJob{}).Where("id = ? AND status = ?", delivery.JobID, "failed").Updates(map[string]interface{}{
			"status": "pending", "attempts": 0, "available_at": time.Now().UTC(),
			"started_at": nil, "finished_at": nil, "last_error": "", "updated_at": time.Now().UTC(),
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Model(&domain.EmailDeliveryLog{}).Where("id = ?", id).Updates(map[string]interface{}{
			"status": "queued", "attempts": 0, "last_error": "", "accepted_at": nil, "updated_at": time.Now().UTC(),
		}).Error
	})
}
