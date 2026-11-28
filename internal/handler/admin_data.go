package handler

import (
        "encoding/csv"
        "fmt"
        "mime"
        "net/http"
        "net/url"
        "os"
        "path/filepath"
        "strings"
        "time"

        "github.com/gin-gonic/gin"

        "mountstore/internal/middleware"
        "mountstore/internal/repository"
        "mountstore/internal/service"
)

func (h *Handler) adminProductsImport(c *gin.Context) {
        h.render(c, "admin/products_import.html", pageData{
                "Title": "Impor Produk", "PageClass": "admin-page", "Columns": service.ProductCSVColumns(),
                "Error": c.Query("error"), "Success": c.Query("success"),
        })
}

func (h *Handler) adminProductsImportSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
        if err := c.Request.ParseMultipartForm(2 << 20); err != nil {
                h.redirect(c, "/admin/products/import?error="+url.QueryEscape("File CSV maksimum 2 MB atau format upload tidak valid"))
                return
        }
        fileHeader, err := c.FormFile("file")
        if err != nil {
                h.redirect(c, "/admin/products/import?error="+url.QueryEscape("File CSV wajib diunggah"))
                return
        }
        if fileHeader.Size > 2<<20 {
                h.redirect(c, "/admin/products/import?error="+url.QueryEscape("File CSV maksimum 2 MB"))
                return
        }
        file, err := fileHeader.Open()
        if err != nil {
                h.redirect(c, "/admin/products/import?error="+url.QueryEscape("File CSV tidak dapat dibaca"))
                return
        }
        defer file.Close()
        if c.PostForm("action") == "preview" {
                preview, err := h.admin.PreviewProductImport(file)
                if err != nil {
                        h.redirect(c, "/admin/products/import?error="+url.QueryEscape(err.Error()))
                        return
                }
                h.render(c, "admin/products_import.html", pageData{
                        "Title": "Preview Impor Produk", "PageClass": "admin-page", "Columns": service.ProductCSVColumns(),
                        "Preview": preview, "DryRun": true,
                })
                return
        }
        result, err := h.admin.ImportProducts(file)
        if err != nil {
                h.redirect(c, "/admin/products/import?error="+url.QueryEscape(err.Error()))
                return
        }
        message := fmt.Sprintf("Impor selesai: %d produk baru dan %d diperbarui.", result.Created, result.Updated)
        h.admin.Audit(admin.ID, "product.import", "products", "", message, middleware.ClientIP(c))
        h.redirect(c, "/admin/products?success="+url.QueryEscape(message))
}

func (h *Handler) adminProductsExport(c *gin.Context) {
        search := strings.TrimSpace(c.Query("q"))
        if runes := []rune(search); len(runes) > 120 {
                search = string(runes[:120])
        }
        filename := "mount-store-products-" + time.Now().UTC().Format("20060102-150405") + ".csv"
        c.Header("Content-Type", "text/csv; charset=utf-8")
        c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
        c.Header("Cache-Control", "no-store")
        if err := h.admin.WriteProductCSV(c.Writer, search, c.Query("category")); err != nil {
                c.Error(err)
                return
        }
        h.admin.Audit(middleware.CurrentUser(c).ID, "product.export", "products", "", "CSV", middleware.ClientIP(c))
}

func (h *Handler) adminProductsImportTemplate(c *gin.Context) {
        c.Header("Content-Type", "text/csv; charset=utf-8")
        c.Header("Content-Disposition", `attachment; filename="mount-store-product-import-template.csv"`)
        c.Header("Cache-Control", "no-store")
        writer := csv.NewWriter(c.Writer)
        _ = writer.Write(service.ProductCSVColumns())
        writer.Flush()
        _ = writer.Error()
}

func parseDateFilter(c *gin.Context, key string, end bool) (*time.Time, error) {
        value := strings.TrimSpace(c.Query(key))
        if value == "" {
                return nil, nil
        }
        location := time.FixedZone("WIB", 7*3600)
        parsed, err := time.ParseInLocation("2006-01-02", value, location)
        if err != nil {
                return nil, fmt.Errorf("format tanggal %s tidak valid", key)
        }
        if end {
                parsed = parsed.Add(24*time.Hour - time.Nanosecond)
        }
        utc := parsed.UTC()
        return &utc, nil
}

func (h *Handler) adminOrderFilter(c *gin.Context) (repository.OrderFilter, error) {
        createdFrom, err := parseDateFilter(c, "created_from", false)
        if err != nil {
                return repository.OrderFilter{}, err
        }
        createdTo, err := parseDateFilter(c, "created_to", true)
        if err != nil {
                return repository.OrderFilter{}, err
        }
        if createdFrom != nil && createdTo != nil && createdFrom.After(*createdTo) {
                return repository.OrderFilter{}, fmt.Errorf("tanggal awal harus sebelum tanggal akhir")
        }
        search := strings.TrimSpace(c.Query("q"))
        if runes := []rune(search); len(runes) > 120 {
                search = string(runes[:120])
        }
        return repository.OrderFilter{
                Search: search, Status: c.Query("status"), PaymentStatus: c.Query("payment_status"),
                CreatedFrom: createdFrom, CreatedTo: createdTo,
                JokiOnly: c.Query("joki") == "1",
        }, nil
}

func (h *Handler) adminOrdersExport(c *gin.Context) {
        filter, err := h.adminOrderFilter(c)
        if err != nil {
                c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
                return
        }
        filename := "mount-store-orders-" + time.Now().UTC().Format("20060102-150405") + ".csv"
        c.Header("Content-Type", "text/csv; charset=utf-8")
        c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
        c.Header("Cache-Control", "no-store")
        if err := h.admin.WriteOrderCSV(c.Writer, filter); err != nil {
                c.Error(err)
                return
        }
        h.admin.Audit(middleware.CurrentUser(c).ID, "order.export", "orders", "", "CSV", middleware.ClientIP(c))
}

func (h *Handler) adminBackupDownload(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        path, err := h.admin.BackupPath(c.Param("id"))
        if err != nil {
                h.errorPage(c, http.StatusNotFound, "Backup tidak tersedia untuk diunduh.")
                return
        }
        file, err := os.Open(path)
        if err != nil {
                h.errorPage(c, http.StatusNotFound, "Backup tidak tersedia untuk diunduh.")
                return
        }
        defer file.Close()
        info, err := file.Stat()
        if err != nil || !info.Mode().IsRegular() {
                h.errorPage(c, http.StatusNotFound, "Backup tidak tersedia untuk diunduh.")
                return
        }
        filename := filepath.Base(path)
        c.Header("Content-Type", "application/vnd.sqlite3")
        c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
        c.Header("Cache-Control", "no-store")
        c.Header("X-Content-Type-Options", "nosniff")
        h.admin.Audit(admin.ID, "database.backup.download", "database", c.Param("id"), "", middleware.ClientIP(c))
        http.ServeContent(c.Writer, c.Request, filename, info.ModTime(), file)
}
