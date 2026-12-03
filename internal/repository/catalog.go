package repository

import (
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"mountstore/internal/domain"
	"strings"
)

var ErrCategoryInUse = errors.New("kategori masih memiliki produk")
var ErrCategoryHasChildren = errors.New("kategori masih memiliki sub-kategori")

type ProductView struct {
	domain.Product
	CategoryName string `gorm:"column:category_name" json:"category_name"`
	SupplierName string `gorm:"column:supplier_name" json:"-"`
}

func productViewQuery(db *gorm.DB) *gorm.DB {
	return db.Table("products").
		Select("products.*, categories.name AS category_name, COALESCE(suppliers.name, '') AS supplier_name").
		Where("products.deleted_at IS NULL").
		Joins("JOIN categories ON categories.id = products.category_id AND categories.deleted_at IS NULL").
		Joins("LEFT JOIN suppliers ON suppliers.id = products.supplier_id")
}
func (r *Repository) ListCategories(activeOnly bool) ([]domain.Category, error) {
	var categories []domain.Category
	query := r.DB.Model(&domain.Category{})
	if activeOnly {
		query = query.Where("active = ?", true)
	}
	err := query.Order("sort_order ASC, name ASC").Find(&categories).Error
	return categories, err
}
func (r *Repository) FindCategory(id string) (*domain.Category, error) {
	var category domain.Category
	err := r.DB.Where("id = ?", id).First(&category).Error
	return &category, err
}
func (r *Repository) FindCategoryBySlug(slug string) (*domain.Category, error) {
	var category domain.Category
	err := r.DB.Unscoped().Where("slug = ?", slug).First(&category).Error
	return &category, err
}
func (r *Repository) SaveCategory(category *domain.Category) error {
	return r.DB.Save(category).Error
}

// CategoryProductCounts menghitung jumlah produk aktif per kategori untuk panel admin.
func (r *Repository) CategoryProductCounts() (map[string]int64, error) {
	type row struct {
		CategoryID string
		Total      int64
	}
	var rows []row
	if err := r.DB.Model(&domain.Product{}).
		Select("category_id, COUNT(*) as total").
		Where("status = ?", "active").
		Group("category_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	counts := make(map[string]int64, len(rows))
	for _, item := range rows {
		counts[item.CategoryID] = item.Total
	}
	return counts, nil
}
func (r *Repository) DeleteCategory(id string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var category domain.Category
		if err := tx.First(&category, "id = ?", id).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&domain.Product{}).Where("category_id = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrCategoryInUse
		}
		// Kategori induk dengan sub-kategori tidak boleh dihapus langsung —
		// hapus/pindahkan sub-kategorinya terlebih dahulu.
		var children int64
		if err := tx.Model(&domain.Category{}).Where("parent_id = ?", id).Count(&children).Error; err != nil {
			return err
		}
		if children > 0 {
			return ErrCategoryHasChildren
		}
		return tx.Delete(&category).Error
	})
}
func (r *Repository) ListProducts(search, category, sort string, includeHidden bool, limit, offset int) ([]ProductView, int64, error) {
	query := productViewQuery(r.DB)
	countQuery := r.DB.Model(&domain.Product{})
	if !includeHidden {
		query = query.Where("products.visible = ? AND products.status = ? AND (products.stock > 0 OR products.unlimited_stock = ?)", true, "active", true)
		countQuery = countQuery.Where("visible = ? AND status = ? AND (stock > 0 OR unlimited_stock = ?)", true, "active", true)
	}
	if search != "" {
		like := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(products.name) LIKE ? OR LOWER(products.description) LIKE ? OR LOWER(products.code) LIKE ?", like, like, like)
		countQuery = countQuery.Where("LOWER(name) LIKE ? OR LOWER(description) LIKE ? OR LOWER(code) LIKE ?", like, like, like)
	}
	if category != "" {
		query = query.Where("products.category_id = ?", category)
		countQuery = countQuery.Where("category_id = ?", category)
	}
	var total int64
	if err := countQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	switch sort {
	case "price_asc":
		query = query.Order("products.selling_price ASC")
	case "price_desc":
		query = query.Order("products.selling_price DESC")
	case "popular":
		query = query.Order("products.sold DESC, products.name ASC")
	case "newest":
		query = query.Order("products.created_at DESC")
	case "featured":
		query = query.Order("products.featured DESC, products.popular DESC, products.sold DESC")
	default:
		query = query.Order("products.featured DESC, products.created_at DESC")
	}
	var products []ProductView
	err := query.Limit(limit).Offset(offset).Scan(&products).Error
	return products, total, err
}

type BrandCard struct {
	BrandSlug string `gorm:"column:brand_slug" json:"brand_slug"`
	Name      string `gorm:"column:name" json:"name"`
	Image     string `gorm:"column:image_url" json:"image_url"`
	Items     int64  `gorm:"column:items" json:"items"`
	Featured  bool   `gorm:"column:featured" json:"featured"`
	Popular   bool   `gorm:"column:popular" json:"popular"`
	MinPrice  int64  `gorm:"column:min_price" json:"min_price"`
	Region    string `gorm:"-" json:"region"`
}

var regionSuffixes = []struct {
	keyword string
	flag    string
}{
	{"-united-states", "us"}, {"-usa", "us"},
	{"-global", "global"},
	{"-malaysia", "my"}, {"-filipina", "ph"}, {"-philippines", "ph"},
	{"-singapura", "sg"}, {"-singapore", "sg"},
	{"-thailand", "th"}, {"-taiwan", "tw"}, {"-vietnam", "vn"},
	{"-indonesia", "id"}, {"-brazil", "br"}, {"-eropa-tenggara", "sea"},
	{"-europe", "eu"}, {"-eu", "eu"}, {"-latam", "latam"},
	{"-middle-east", "me"}, {"-kamboja", "kh"}, {"-bangladesh", "bd"},
	{"-russia", "ru"}, {"-turkey", "tr"}, {"-myanmar", "mm"}, {"-korea", "kr"},
	{"-sea", "sea"},
}

func RegionOfSlug(slug string) string {
	lower := strings.ToLower(slug)
	for _, entry := range regionSuffixes {
		if strings.Contains(lower, entry.keyword) {
			return entry.flag
		}
	}
	return "id"
}
func (r *Repository) ListBrandCards(search, categoryID string, featuredOnly, popularOnly bool, limit, offset int) ([]BrandCard, int64, error) {
	base := r.DB.Table("products").
		Select("products.brand_slug AS brand_slug, MIN(products.brand) AS name, MIN(products.image_url) AS image_url, COUNT(*) AS items, MAX(products.featured) AS featured, MAX(products.popular) AS popular, MIN(CASE WHEN products.selling_price >= 500 THEN products.selling_price END) AS min_price").
		Where("products.deleted_at IS NULL AND products.visible = 1 AND products.status = 'active' AND products.brand_slug != ''").
		Group("products.brand_slug")
	if search != "" {
		like := "%" + strings.ToLower(search) + "%"
		base = base.Where("LOWER(products.brand) LIKE ? OR LOWER(products.brand_slug) LIKE ?", like, like)
	}
	if categoryID != "" {
		base = base.Where("products.category_id = ?", categoryID)
	}
	if featuredOnly {
		base = base.Where("products.featured = 1")
	}
	if popularOnly {
		base = base.Where("products.popular = 1")
	}
	var total int64
	if err := r.DB.Table("(?) AS brands", base).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var brands []BrandCard
	err := r.DB.Table("(?) AS brands", base).
		Order("featured DESC, items DESC, name ASC").
		Limit(limit).Offset(offset).
		Scan(&brands).Error
	for i := range brands {
		brands[i].Region = RegionOfSlug(brands[i].BrandSlug)
	}
	return brands, total, err
}
func (r *Repository) FindProductsByBrandSlug(brandSlug string) ([]ProductView, error) {
	var products []ProductView
	err := productViewQuery(r.DB).
		Where("products.brand_slug = ? AND products.visible = 1 AND products.status = 'active'", brandSlug).
		Order("products.selling_price ASC, products.name ASC").
		Scan(&products).Error
	return products, err
}
func (r *Repository) FindProductBySlug(slug string) (*ProductView, error) {
	var product ProductView
	err := productViewQuery(r.DB).Where("products.slug = ?", slug).Take(&product).Error
	return &product, err
}
func (r *Repository) FindProduct(id string) (*domain.Product, error) {
	var product domain.Product
	err := r.DB.Where("id = ?", id).First(&product).Error
	return &product, err
}
func (r *Repository) FindProductIncludingDeleted(id string) (*domain.Product, error) {
	var product domain.Product
	err := r.DB.Unscoped().Where("id = ?", id).First(&product).Error
	return &product, err
}
func (r *Repository) FindProductBySupplierSKU(supplierID, sku string) (*domain.Product, error) {
	var product domain.Product
	err := r.DB.Unscoped().Where("supplier_id = ? AND supplier_sku = ?", supplierID, sku).First(&product).Error
	return &product, err
}
func (r *Repository) SaveProduct(product *domain.Product) error {
	visible := product.Visible
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(product).Error; err != nil {
			return err
		}
		if !visible {
			return tx.Model(product).Update("visible", false).Error
		}
		return nil
	})
}
func (r *Repository) DeleteProduct(id string) error {
	return r.DB.Delete(&domain.Product{}, "id = ?", id).Error
}
func (r *Repository) FeaturedProducts(limit int) ([]ProductView, error) {
	available := func() *gorm.DB {
		return productViewQuery(r.DB).Where("products.visible = ? AND products.status = ? AND (products.stock > 0 OR products.unlimited_stock = ?)", true, "active", true)
	}
	var products []ProductView
	if err := available().Where("products.featured = ?", true).Order("products.sold DESC, products.created_at DESC").Limit(limit).Scan(&products).Error; err != nil {
		return nil, err
	}
	if len(products) == 0 {
		if err := available().Order("products.sold DESC, products.created_at DESC, products.name ASC").Limit(limit).Scan(&products).Error; err != nil {
			return nil, err
		}
	}
	return products, nil
}
func (r *Repository) PopularProducts(limit int) ([]ProductView, error) {
	var products []ProductView
	err := productViewQuery(r.DB).Where("products.visible = ? AND products.status = ? AND products.popular = ? AND (products.stock > 0 OR products.unlimited_stock = ?)", true, "active", true, true).
		Order("products.sold DESC").Limit(limit).Scan(&products).Error
	return products, err
}
func (r *Repository) ListSuppliers() ([]domain.Supplier, error) {
	var suppliers []domain.Supplier
	err := r.DB.Order("priority ASC, name ASC").Find(&suppliers).Error
	return suppliers, err
}
func (r *Repository) FindSupplier(id string) (*domain.Supplier, error) {
	var supplier domain.Supplier
	err := r.DB.Where("id = ?", id).First(&supplier).Error
	return &supplier, err
}
func (r *Repository) SaveSupplier(supplier *domain.Supplier) error {
	return r.DB.Save(supplier).Error
}
func (r *Repository) ListSupplierProducts(supplierID string, limit int) ([]domain.SupplierProduct, error) {
	var products []domain.SupplierProduct
	query := r.DB.Model(&domain.SupplierProduct{})
	if supplierID != "" {
		query = query.Where("supplier_id = ?", supplierID)
	}
	err := query.Order("last_synced_at DESC").Limit(limit).Find(&products).Error
	return products, err
}
func (r *Repository) SaveSupplierProduct(product *domain.SupplierProduct) error {
	var existing domain.SupplierProduct
	err := r.DB.Where("supplier_id = ? AND supplier_sku = ?", product.SupplierID, product.SupplierSKU).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if product.ID == "" {
			product.ID = uuid.NewString()
		}
		return r.DB.Create(product).Error
	}
	if err != nil {
		return err
	}
	updates := map[string]interface{}{
		"cost": product.Cost, "stock": product.Stock, "unlimited_stock": product.UnlimitedStock,
		"status": product.Status, "last_synced_at": product.LastSyncedAt,
	}
	if product.ProductID != "" {
		updates["product_id"] = product.ProductID
	}
	return r.DB.Model(&existing).Updates(updates).Error
}
