package service

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"mountstore/internal/repository"
)

var productCSVColumns = []string{
	"code", "name", "category_id", "description", "image_url", "brand", "supplier_type", "product_type", "supplier_id",
	"supplier_sku", "capital_price", "selling_price", "stock", "unlimited_stock", "status", "visible", "featured",
	"popular", "required_fields",
}

type ProductImportRow struct {
	Line           int
	Code           string
	Name           string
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
	Action         string
	Errors         []string
	input          repository.ProductUpsert
}

type ProductImportPreview struct {
	Rows    []ProductImportRow
	Valid   int
	Created int
	Updated int
}

type ProductImportResult struct {
	Created int
	Updated int
}

func parseCSVBool(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "on", "yes":
		return true, nil
	case "off", "no":
		return false, nil
	default:
		return strconv.ParseBool(strings.TrimSpace(value))
	}
}

func validateProductImageURL(value string) bool {
	if value == "" {
		return true
	}
	parsed, err := url.Parse(value)
	return err == nil && parsed.Host != "" && (parsed.Scheme == "https" || parsed.Scheme == "http")
}

func (s *AdminService) parseProductImport(reader io.Reader) (*ProductImportPreview, error) {
	csvReader := csv.NewReader(reader)
	csvReader.TrimLeadingSpace = true
	csvReader.FieldsPerRecord = -1
	header, err := csvReader.Read()
	if err != nil {
		return nil, fmt.Errorf("header CSV tidak dapat dibaca: %w", err)
	}
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff")
	}
	positions := make(map[string]int, len(header))
	for index, name := range header {
		name = strings.TrimSpace(strings.ToLower(name))
		if name == "" {
			return nil, fmt.Errorf("header CSV kosong")
		}
		if _, exists := positions[name]; exists {
			return nil, fmt.Errorf("header CSV duplikat: %s", name)
		}
		positions[name] = index
	}
	for _, required := range []string{"code", "name", "category_id", "selling_price", "stock", "status", "visible"} {
		if _, exists := positions[required]; !exists {
			return nil, fmt.Errorf("header wajib tidak ditemukan: %s", required)
		}
	}
	csvReader.FieldsPerRecord = len(header)
	categories, err := s.repo.ListCategories(false)
	if err != nil {
		return nil, err
	}
	categoryIDs := make(map[string]string, len(categories)*2)
	for _, category := range categories {
		categoryIDs[category.ID] = category.ID
		categoryIDs[category.Slug] = category.ID
	}
	suppliers, err := s.repo.ListSuppliers()
	if err != nil {
		return nil, err
	}
	supplierIDs := make(map[string]string, len(suppliers)*2)
	for _, supplier := range suppliers {
		supplierIDs[supplier.ID] = supplier.ID
		supplierIDs[supplier.Code] = supplier.ID
	}
	preview := &ProductImportPreview{Rows: make([]ProductImportRow, 0)}
	seenCodes := make(map[string]bool)
	for {
		record, readErr := csvReader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			var parseErr *csv.ParseError
			if errors.As(readErr, &parseErr) {
				return nil, fmt.Errorf("CSV baris %d: %w", parseErr.StartLine, readErr)
			}
			return nil, fmt.Errorf("CSV tidak dapat dibaca: %w", readErr)
		}
		if len(preview.Rows) >= 1000 {
			return nil, fmt.Errorf("maksimum 1000 baris per impor")
		}
		empty := true
		for _, value := range record {
			if strings.TrimSpace(value) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		line, _ := csvReader.FieldPos(0)
		value := func(name string) string {
			if index, exists := positions[name]; exists && index < len(record) {
				return strings.TrimSpace(record[index])
			}
			return ""
		}
		row := ProductImportRow{
			Line: line, Code: value("code"), Name: value("name"), CategoryID: value("category_id"),
			Description: value("description"), ImageURL: value("image_url"), Brand: value("brand"), SupplierType: value("supplier_type"),
			ProductType: value("product_type"), SupplierID: value("supplier_id"), SupplierSKU: value("supplier_sku"), Status: value("status"),
			RequiredFields: value("required_fields"),
		}
		addError := func(message string) { row.Errors = append(row.Errors, message) }
		if row.Code == "" || len([]rune(row.Code)) > 80 {
			addError("kode wajib diisi dan maksimum 80 karakter")
		}
		if row.Name == "" || len([]rune(row.Name)) > 180 {
			addError("nama wajib diisi dan maksimum 180 karakter")
		}
		if len([]rune(row.Brand)) > 100 || len([]rune(row.SupplierType)) > 100 {
			addError("merek dan tipe supplier maksimum 100 karakter")
		}
		if seenCodes[row.Code] {
			addError("kode duplikat di CSV")
		}
		seenCodes[row.Code] = true
		if categoryID, exists := categoryIDs[row.CategoryID]; exists {
			row.CategoryID = categoryID
		} else {
			addError("kategori tidak ditemukan")
		}
		if row.ProductType == "" {
			row.ProductType = "prepaid"
		}
		if row.ProductType != "prepaid" && row.ProductType != "postpaid" {
			addError("tipe produk harus prepaid atau postpaid")
		}
		if row.Status == "" {
			row.Status = "active"
		}
		if row.Status != "active" && row.Status != "draft" && row.Status != "inactive" {
			addError("status produk tidak valid")
		}
		if !validateProductImageURL(row.ImageURL) {
			addError("URL gambar harus HTTP atau HTTPS")
		}
		if supplierID, exists := supplierIDs[row.SupplierID]; row.SupplierID != "" && exists {
			row.SupplierID = supplierID
		} else if row.SupplierID != "" {
			addError("supplier tidak ditemukan")
		}
		if row.SupplierSKU != "" && row.SupplierID == "" {
			addError("supplier SKU memerlukan supplier")
		}
		if parsed, parseErr := strconv.ParseInt(value("capital_price"), 10, 64); parseErr != nil || parsed < 0 {
			addError("harga modal harus bilangan bulat nonnegatif")
		} else {
			row.CapitalPrice = parsed
		}
		if parsed, parseErr := strconv.ParseInt(value("selling_price"), 10, 64); parseErr != nil || parsed <= 0 {
			addError("harga jual harus bilangan bulat positif")
		} else {
			row.SellingPrice = parsed
		}
		if parsed, parseErr := strconv.Atoi(value("stock")); parseErr != nil || parsed < 0 {
			addError("stok harus bilangan bulat nonnegatif")
		} else {
			row.Stock = parsed
		}
		if raw := value("unlimited_stock"); raw != "" {
			if parsed, parseErr := parseCSVBool(raw); parseErr != nil {
				addError("unlimited_stock harus true/false")
			} else {
				row.UnlimitedStock = parsed
			}
		}
		if row.UnlimitedStock {
			row.Stock = 0
		}
		if parsed, parseErr := parseCSVBool(value("visible")); parseErr != nil {
			addError("visible harus true/false")
		} else {
			row.Visible = parsed
		}
		if raw := value("featured"); raw != "" {
			if parsed, parseErr := parseCSVBool(raw); parseErr != nil {
				addError("featured harus true/false")
			} else {
				row.Featured = parsed
			}
		}
		if raw := value("popular"); raw != "" {
			if parsed, parseErr := parseCSVBool(raw); parseErr != nil {
				addError("popular harus true/false")
			} else {
				row.Popular = parsed
			}
		}
		if row.RequiredFields == "" {
			row.RequiredFields = "[]"
		}
		var fields []map[string]interface{}
		if err := json.Unmarshal([]byte(row.RequiredFields), &fields); err != nil || fields == nil {
			addError("required_fields harus JSON array")
		}
		slug := slugify(row.Name + "-" + row.Code)
		if slug == "" || len([]rune(slug)) > 200 {
			addError("slug produk tidak valid")
		}
		row.Action = "create"
		if existing, findErr := s.repo.FindProductByCodeIncludingDeleted(row.Code); findErr == nil {
			if existing.DeletedAt.Valid {
				addError("kode digunakan produk yang dihapus")
			} else {
				row.Action = "update"
			}
		} else if !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return nil, findErr
		}
		if len(row.Errors) == 0 {
			preview.Valid++
			if row.Action == "create" {
				preview.Created++
			} else {
				preview.Updated++
			}
			row.input = repository.ProductUpsert{
				Code: row.Code, Name: row.Name, Slug: slug, CategoryID: row.CategoryID,
				Description: row.Description, ImageURL: row.ImageURL, Brand: row.Brand, SupplierType: row.SupplierType, ProductType: row.ProductType,
				SupplierID: row.SupplierID, SupplierSKU: row.SupplierSKU, CapitalPrice: row.CapitalPrice,
				SellingPrice: row.SellingPrice, Stock: row.Stock, UnlimitedStock: row.UnlimitedStock, Status: row.Status, Visible: row.Visible,
				Featured: row.Featured, Popular: row.Popular, RequiredFields: row.RequiredFields,
			}
		}
		preview.Rows = append(preview.Rows, row)
	}
	if len(preview.Rows) == 0 {
		return nil, fmt.Errorf("CSV tidak memiliki baris produk")
	}
	return preview, nil
}

func (s *AdminService) PreviewProductImport(reader io.Reader) (*ProductImportPreview, error) {
	return s.parseProductImport(reader)
}

func (s *AdminService) ImportProducts(reader io.Reader) (*ProductImportResult, error) {
	preview, err := s.parseProductImport(reader)
	if err != nil {
		return nil, err
	}
	if preview.Valid != len(preview.Rows) {
		return nil, fmt.Errorf("impor ditolak karena terdapat baris tidak valid")
	}
	inputs := make([]repository.ProductUpsert, 0, len(preview.Rows))
	for _, row := range preview.Rows {
		inputs = append(inputs, row.input)
	}
	result, err := s.repo.ImportProducts(inputs)
	if err != nil {
		return nil, err
	}
	return &ProductImportResult{Created: result.Created, Updated: result.Updated}, nil
}

func (s *AdminService) WriteProductCSV(writer io.Writer, search, category string) error {
	csvWriter := csv.NewWriter(writer)
	if err := csvWriter.Write(productCSVColumns); err != nil {
		return err
	}
	for offset := 0; ; offset += 500 {
		products, _, err := s.repo.ListProducts(search, category, "", true, 500, offset)
		if err != nil {
			return err
		}
		for _, product := range products {
			supplierID := ""
			if product.SupplierID != nil {
				supplierID = *product.SupplierID
			}
			record := []string{
				product.Code, product.Name, product.CategoryID, product.Description, product.ImageURL,
				product.Brand, product.SupplierType, product.ProductType, supplierID, product.SupplierSKU, strconv.FormatInt(product.CapitalPrice, 10),
				strconv.FormatInt(product.SellingPrice, 10), strconv.Itoa(product.Stock), strconv.FormatBool(product.UnlimitedStock), product.Status,
				strconv.FormatBool(product.Visible), strconv.FormatBool(product.Featured), strconv.FormatBool(product.Popular),
				product.RequiredFields,
			}
			if err := csvWriter.Write(record); err != nil {
				return err
			}
		}
		if len(products) < 500 {
			break
		}
	}
	csvWriter.Flush()
	return csvWriter.Error()
}

func csvTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func (s *AdminService) WriteOrderCSV(writer io.Writer, filter repository.OrderFilter) error {
	csvWriter := csv.NewWriter(writer)
	if err := csvWriter.Write([]string{"order_number", "user_name", "user_email", "product_name", "product_code", "quantity", "unit_price", "total", "status", "payment_status", "expires_at", "paid_at", "created_at"}); err != nil {
		return err
	}
	for offset := 0; ; offset += 500 {
		records, err := s.repo.ExportOrders(filter, 500, offset)
		if err != nil {
			return err
		}
		for _, record := range records {
			row := []string{
				record.OrderNumber, record.UserName, record.UserEmail, record.ProductName, record.ProductCode,
				strconv.Itoa(record.Quantity), strconv.FormatInt(record.UnitPrice, 10), strconv.FormatInt(record.Total, 10),
				record.Status, record.PaymentStatus, csvTime(record.ExpiresAt), csvTime(record.PaidAt), csvTime(&record.CreatedAt),
			}
			if err := csvWriter.Write(row); err != nil {
				return err
			}
		}
		if len(records) < 500 {
			break
		}
	}
	csvWriter.Flush()
	return csvWriter.Error()
}

func databaseCSVValue(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case time.Time:
		return typed.UTC().Format(time.RFC3339)
	case []byte:
		return string(typed)
	default:
		return fmt.Sprint(typed)
	}
}

func (s *AdminService) WriteDatabaseExport(writer io.Writer, table, format, search string) error {
	first, err := s.ExplorePage(table, search, 1, 0)
	if err != nil {
		return err
	}
	if format == "csv" {
		csvWriter := csv.NewWriter(writer)
		if err := csvWriter.Write(first.Columns); err != nil {
			return err
		}
		for offset := 0; ; offset += 200 {
			result, err := s.ExplorePage(table, search, 200, offset)
			if err != nil {
				return err
			}
			for _, row := range result.Rows {
				record := make([]string, 0, len(first.Columns))
				for _, column := range first.Columns {
					record = append(record, databaseCSVValue(row[column]))
				}
				if err := csvWriter.Write(record); err != nil {
					return err
				}
			}
			if len(result.Rows) < 200 {
				break
			}
		}
		csvWriter.Flush()
		return csvWriter.Error()
	}
	if format != "json" {
		return fmt.Errorf("format ekspor harus csv atau json")
	}
	tableJSON, _ := json.Marshal(table)
	if _, err := fmt.Fprintf(writer, "{\"table\":%s,\"count\":%d,\"rows\":[", tableJSON, first.Total); err != nil {
		return err
	}
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	written := false
	for offset := 0; ; offset += 200 {
		result, err := s.ExplorePage(table, search, 200, offset)
		if err != nil {
			return err
		}
		for _, row := range result.Rows {
			if written {
				if _, err := io.WriteString(writer, ","); err != nil {
					return err
				}
			}
			if err := encoder.Encode(row); err != nil {
				return err
			}
			written = true
		}
		if len(result.Rows) < 200 {
			break
		}
	}
	_, err = io.WriteString(writer, "]}")
	return err
}

func (s *AdminService) BackupPath(id string) (string, error) {
	backup, err := s.repo.FindBackup(id)
	if err != nil {
		return "", err
	}
	if backup.Status != "completed" || backup.Integrity != "ok" {
		return "", fmt.Errorf("backup belum siap diunduh")
	}
	if backup.Filename == "" || backup.Filename == "." || backup.Filename == ".." || strings.ContainsAny(backup.Filename, `/\`) {
		return "", fmt.Errorf("nama backup tidak valid")
	}
	backupDir, err := filepath.Abs(filepath.Join(filepath.Dir(s.cfg.DBPath), "backups"))
	if err != nil {
		return "", err
	}
	path := filepath.Join(backupDir, backup.Filename)
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("backup bukan file reguler")
	}
	canonicalDir, err := filepath.EvalSymlinks(backupDir)
	if err != nil {
		return "", err
	}
	canonicalPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if filepath.Dir(canonicalPath) != canonicalDir {
		return "", fmt.Errorf("lokasi backup tidak valid")
	}
	return canonicalPath, nil
}

func ProductCSVColumns() []string {
	return append([]string(nil), productCSVColumns...)
}

func DatabaseExportTables() []string {
	return []string{"categories", "products", "orders", "payments", "notifications", "audit_logs", "system_logs", "suppliers", "supplier_sync_logs", "broadcasts", "marquees", "database_backups", "email_templates", "email_delivery_logs"}
}
