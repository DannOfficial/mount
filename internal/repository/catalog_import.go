package repository

import (
        "errors"
        "fmt"
        "log"
        "time"

        "github.com/google/uuid"
        "gorm.io/gorm"

        "mountstore/internal/domain"
)

type ProductUpsert struct {
        Code           string
        Name           string
        Slug           string
        CategoryID     string
        Description    string
        ImageURL       string
        Brand          string
        SupplierType   string
        ProductType    string
        SupplierID     string
        SupplierSKU    string
        CapitalPrice   int64
        SellingPrice   int64
        Stock          int
        UnlimitedStock bool
        Status         string
        Visible        bool
        Featured       bool
        Popular        bool
        RequiredFields string
}

type ProductImportResult struct {
        Created int
        Updated int
}

func (r *Repository) FindProductByCodeIncludingDeleted(code string) (*domain.Product, error) {
        var product domain.Product
        err := r.DB.Unscoped().Where("code = ?", code).First(&product).Error
        return &product, err
}

func (r *Repository) ImportProducts(inputs []ProductUpsert) (ProductImportResult, error) {
        var result ProductImportResult
        err := r.DB.Transaction(func(tx *gorm.DB) error {
                var err error
                result, err = importProducts(tx, inputs)
                return err
        })
        return result, err
}

func (r *Repository) ImportSupplierProducts(supplierID string, inputs []ProductUpsert) (ProductImportResult, error) {
        var result ProductImportResult
        err := r.DB.Transaction(func(tx *gorm.DB) error {
                imported, err := importProducts(tx, inputs)
                if err != nil {
                        return err
                }
                result = imported
                now := time.Now().UTC()
                // Deactivation guard: a supplier sync may only deactivate SKUs that
                // genuinely disappeared from a healthy catalog. An empty catalog, or a
                // catalog that would wipe more than half of the supplier's current
                // products, is treated as a broken/unstable upstream response — the
                // storefront must never be emptied by a flaky supplier API.
                var existingCount int64
                if err := tx.Model(&domain.Product{}).Where("supplier_id = ?", supplierID).Count(&existingCount).Error; err != nil {
                        return err
                }
                if len(inputs) == 0 || int64(len(inputs))*2 < existingCount {
                        log.Printf("[catalog] skip deactivation for supplier %s: incoming %d SKUs vs existing %d products (guard)", supplierID, len(inputs), existingCount)
                        return nil
                }
                if err := tx.Exec("CREATE TEMP TABLE IF NOT EXISTS supplier_catalog_keep (sku TEXT PRIMARY KEY)").Error; err != nil {
                        return err
                }
                if err := tx.Exec("DELETE FROM supplier_catalog_keep").Error; err != nil {
                        return err
                }
                for start := 0; start < len(inputs); start += 500 {
                        end := start + 500
                        if end > len(inputs) {
                                end = len(inputs)
                        }
                        rows := make([]map[string]interface{}, 0, end-start)
                        for _, input := range inputs[start:end] {
                                rows = append(rows, map[string]interface{}{"sku": input.SupplierSKU})
                        }
                        if err := tx.Table("supplier_catalog_keep").Create(&rows).Error; err != nil {
                                return err
                        }
                }
                if err := tx.Model(&domain.Product{}).
                        Where("supplier_id = ? AND supplier_sku NOT IN (SELECT sku FROM supplier_catalog_keep)", supplierID).
                        Updates(map[string]interface{}{"status": "inactive", "visible": false, "updated_at": now}).Error; err != nil {
                        return err
                }
                return tx.Model(&domain.SupplierProduct{}).
                        Where("supplier_id = ? AND supplier_sku NOT IN (SELECT sku FROM supplier_catalog_keep)", supplierID).
                        Updates(map[string]interface{}{"stock": 0, "unlimited_stock": false, "status": "inactive", "last_synced_at": now}).Error
        })
        return result, err
}

func importProducts(tx *gorm.DB, inputs []ProductUpsert) (ProductImportResult, error) {
        var result ProductImportResult
        now := time.Now().UTC()
        for _, input := range inputs {
                var existing domain.Product
                err := tx.Unscoped().Where("code = ?", input.Code).First(&existing).Error
                if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
                        return result, err
                }
                if errors.Is(err, gorm.ErrRecordNotFound) && input.SupplierID != "" && input.SupplierSKU != "" {
                        err = tx.Unscoped().Where("supplier_id = ? AND supplier_sku = ?", input.SupplierID, input.SupplierSKU).First(&existing).Error
                        if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
                                return result, err
                        }
                }
                if err == nil && existing.DeletedAt.Valid {
                        return result, fmt.Errorf("kode %s digunakan produk yang dihapus", input.Code)
                }
                product := &domain.Product{
                        ID: uuid.NewString(), Code: input.Code, Name: input.Name, Slug: input.Slug,
                        CategoryID: input.CategoryID, Description: input.Description, ImageURL: input.ImageURL,
                        Brand: input.Brand, SupplierType: input.SupplierType, ProductType: input.ProductType,
                        CapitalPrice: input.CapitalPrice, SellingPrice: input.SellingPrice,
                        Stock: input.Stock, UnlimitedStock: input.UnlimitedStock, Status: input.Status, Visible: input.Visible, Featured: input.Featured,
                        Popular: input.Popular, RequiredFields: input.RequiredFields, CreatedAt: now, UpdatedAt: now,
                }
                if input.SupplierID != "" {
                        supplierID := input.SupplierID
                        product.SupplierID = &supplierID
                }
                product.SupplierSKU = input.SupplierSKU
                if err == nil {
                        product.ID = existing.ID
                        product.Sold = existing.Sold
                        product.CreatedAt = existing.CreatedAt
                        updates := map[string]interface{}{
                                "code": product.Code, "name": product.Name, "slug": product.Slug, "category_id": product.CategoryID,
                                "description": product.Description, "image_url": product.ImageURL, "brand": product.Brand,
                                "supplier_type": product.SupplierType, "product_type": product.ProductType,
                                "supplier_id": product.SupplierID, "supplier_sku": product.SupplierSKU,
                                "capital_price": product.CapitalPrice, "selling_price": product.SellingPrice, "stock": product.Stock,
                                "unlimited_stock": product.UnlimitedStock, "status": product.Status, "visible": product.Visible, "featured": product.Featured,
                                "popular": product.Popular, "required_fields": product.RequiredFields, "updated_at": now,
                        }
                        if err := tx.Model(&domain.Product{}).Where("id = ?", product.ID).Updates(updates).Error; err != nil {
                                return result, err
                        }
                        result.Updated++
                } else {
                        if err := tx.Create(product).Error; err != nil {
                                return result, err
                        }
                        if !input.Visible {
                                if err := tx.Model(product).Update("visible", false).Error; err != nil {
                                        return result, err
                                }
                                product.Visible = false
                        }
                        result.Created++
                }
                if product.SupplierID != nil && product.SupplierSKU != "" {
                        var conflict int64
                        if err := tx.Model(&domain.SupplierProduct{}).Where("supplier_id = ? AND supplier_sku = ? AND product_id <> ?", *product.SupplierID, product.SupplierSKU, product.ID).Count(&conflict).Error; err != nil {
                                return result, err
                        }
                        if conflict > 0 {
                                return result, fmt.Errorf("supplier SKU %s sudah dipetakan ke produk lain", product.SupplierSKU)
                        }
                        var mapping domain.SupplierProduct
                        err = tx.Where("supplier_id = ? AND supplier_sku = ?", *product.SupplierID, product.SupplierSKU).First(&mapping).Error
                        if errors.Is(err, gorm.ErrRecordNotFound) {
                                mapping = domain.SupplierProduct{
                                        ID: uuid.NewString(), SupplierID: *product.SupplierID, ProductID: product.ID, SupplierSKU: product.SupplierSKU,
                                        Cost: product.CapitalPrice, Stock: product.Stock, UnlimitedStock: product.UnlimitedStock,
                                        Status: "mapped", LastSyncedAt: &now,
                                }
                                if err := tx.Create(&mapping).Error; err != nil {
                                        return result, err
                                }
                        } else if err != nil {
                                return result, err
                        } else if err := tx.Model(&mapping).Updates(map[string]interface{}{
                                "product_id": product.ID, "cost": product.CapitalPrice, "stock": product.Stock,
                                "unlimited_stock": product.UnlimitedStock, "status": "mapped", "last_synced_at": now,
                        }).Error; err != nil {
                                return result, err
                        }
                }
        }
        return result, nil
}
