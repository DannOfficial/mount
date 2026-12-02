package handler

import (
        "encoding/json"
        "fmt"
        "github.com/gin-gonic/gin"
        "github.com/google/uuid"
        "io"
        "mime"
        "mountstore/internal/domain"
        "mountstore/internal/middleware"
        "mountstore/internal/payment/qrisv2"
        "mountstore/internal/security"
        "mountstore/internal/service"
        "net/http"
        "net/url"
        "os"
        "path/filepath"
        "strconv"
        "strings"
        "time"
)

func (h *Handler) adminOverview(c *gin.Context) {
        overview, _ := h.repo.Overview()
        orders, _, _ := h.repo.ListOrders("", "", 8, 0)
        jobs, _ := h.repo.ListJobs(8)
        health, _ := h.repo.LatestHealth()
        size, _ := h.repo.DatabaseSize()
        daily, statuses, topProducts, topCategories, _ := h.repo.DashboardCharts()
        aov := int64(0)
        if overview.Orders > 0 {
                aov = overview.Revenue / overview.Orders
        }
        completion := 0
        if overview.Orders > 0 {
                completion = int(overview.Completed * 100 / overview.Orders)
        }
        dailyJSON, _ := json.Marshal(daily)
        h.render(c, "admin/overview.html", pageData{
                "Title": "Ringkasan Operasional", "PageClass": "admin-page", "Overview": overview,
                "RecentOrders": h.orderViews(orders), "Jobs": jobs, "Health": health, "DatabaseSize": size,
                "ChartDaily":    string(dailyJSON),
                "ChartStatuses": statuses, "ChartTopProducts": topProducts, "ChartTopCategories": topCategories,
                "AOV": aov, "CompletionRate": completion,
        })
}
func (h *Handler) adminProducts(c *gin.Context) {
        page := pageNumber(c.Query("page"), 1)
        products, total, err := h.repo.ListProducts(c.Query("q"), c.Query("category"), "", true, 20, (page-1)*20)
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Produk tidak dapat dimuat.")
                return
        }
        query := c.Request.URL.Query()
        query.Del("page")
        exportURL := "/admin/products/export"
        if encoded := query.Encode(); encoded != "" {
                exportURL += "?" + encoded
        }
        data := pageData{"Title": "Produk", "PageClass": "admin-page", "Products": products, "Total": total, "Page": page, "Search": c.Query("q"), "Category": c.Query("category"), "ExportURL": exportURL, "Success": successMessage(c.Query("success")), "Error": c.Query("error")}
        h.render(c, "admin/products.html", paginate(c, data, page, total, 20))
}
func (h *Handler) adminProductForm(c *gin.Context) {
        product := &domain.Product{Status: "active", ProductType: "prepaid", Visible: true, RequiredFields: "[]"}
        if c.Param("id") != "" {
                if found, err := h.repo.FindProduct(c.Param("id")); err == nil {
                        product = found
                }
        }
        categories, _ := h.repo.ListCategories(false)
        suppliers, _ := h.repo.ListSuppliers()
        h.render(c, "admin/product_form.html", pageData{
                "Title": "Form Produk", "PageClass": "admin-page", "Product": product,
                "Categories": categories, "Suppliers": suppliers, "Fields": parseProductFields(product.RequiredFields), "Error": c.Query("error"),
        })
}
func (h *Handler) adminProductSave(c *gin.Context) {
        user := middleware.CurrentUser(c)
        input := service.ProductInput{
                Code: c.PostForm("code"), Name: c.PostForm("name"), CategoryID: c.PostForm("category_id"),
                Description: c.PostForm("description"), ImageURL: c.PostForm("image_url"), Brand: c.PostForm("brand"), SupplierType: c.PostForm("supplier_type"), ProductType: c.PostForm("product_type"),
                SupplierID: c.PostForm("supplier_id"), SupplierSKU: strings.TrimSpace(c.PostForm("supplier_sku")),
                CapitalPrice: formInt64(c, "capital_price", 0), SellingPrice: formInt64(c, "selling_price", 0),
                Stock: formInt(c, "stock", 0), UnlimitedStock: formBool(c, "unlimited_stock"), Status: c.PostForm("status"), Visible: formBool(c, "visible"),
                Featured: formBool(c, "featured"), Popular: formBool(c, "popular"), RequiredFields: c.PostForm("required_fields"),
                FulfillmentMode: c.PostForm("fulfillment_mode"),
        }
        if !validHTTPURL(input.ImageURL) && !validInternalURL(input.ImageURL) {
                input.ImageURL = ""
        }
        id := c.Param("id")
        product, err := h.admin.SaveProduct(id, input)
        if err != nil {
                categories, _ := h.repo.ListCategories(false)
                suppliers, _ := h.repo.ListSuppliers()
                supplierID := input.SupplierID
                var supplierRef *string
                if supplierID != "" {
                        supplierRef = &supplierID
                }
                h.render(c, "admin/product_form.html", pageData{"Title": "Form Produk", "PageClass": "admin-page", "Product": &domain.Product{
                        ID: id, Code: input.Code, Name: input.Name, CategoryID: input.CategoryID, Description: input.Description,
                        ImageURL: input.ImageURL, Brand: input.Brand, SupplierType: input.SupplierType, ProductType: input.ProductType, SupplierID: supplierRef, SupplierSKU: input.SupplierSKU,
                        CapitalPrice: input.CapitalPrice, SellingPrice: input.SellingPrice, Stock: input.Stock, UnlimitedStock: input.UnlimitedStock, Status: input.Status,
                        Visible: input.Visible, Featured: input.Featured, Popular: input.Popular, RequiredFields: input.RequiredFields,
                }, "Categories": categories, "Suppliers": suppliers, "Fields": parseProductFields(input.RequiredFields), "Error": err.Error()})
                return
        }
        h.admin.Audit(user.ID, map[bool]string{true: "product.create", false: "product.update"}[id == ""], "product", product.ID, "", middleware.ClientIP(c))
        h.redirect(c, "/admin/products?success=1")
}
func (h *Handler) adminProductDelete(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if c.PostForm("confirmation") != "HAPUS" {
                h.redirect(c, "/admin/products/"+c.Param("id")+"/edit?error=Ketik+HAPUS+untuk+mengonfirmasi+penghapusan")
                return
        }
        if err := h.admin.DeleteProduct(c.Param("id")); err != nil {
                h.redirect(c, "/admin/products/"+c.Param("id")+"/edit?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "product.delete", "product", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/products?success=1")
}
func (h *Handler) adminCategories(c *gin.Context) {
        categories, _ := h.repo.ListCategories(false)
        var edit *domain.Category
        if id := c.Query("edit"); id != "" {
                if found, err := h.repo.FindCategory(id); err == nil {
                        edit = found
                }
        }
        h.render(c, "admin/categories.html", pageData{"Title": "Kategori", "PageClass": "admin-page", "Categories": categories, "Edit": edit, "Success": successMessage(c.Query("success")), "Error": c.Query("error")})
}
func (h *Handler) adminCategorySave(c *gin.Context) {
        user := middleware.CurrentUser(c)
        category, err := h.admin.SaveCategory(c.PostForm("id"), service.CategoryInput{
                Name: c.PostForm("name"), Description: c.PostForm("description"), Icon: c.PostForm("icon"),
                SortOrder: formInt(c, "sort_order", 0), Active: formBool(c, "active"),
        })
        if err != nil {
                h.redirect(c, "/admin/categories?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(user.ID, "category.save", "category", category.ID, "", middleware.ClientIP(c))
        h.redirect(c, "/admin/categories?success=1")
}
func (h *Handler) adminCategoryDelete(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if c.PostForm("confirmation") != "HAPUS" {
                h.redirect(c, "/admin/categories?error=Ketik+HAPUS+untuk+mengonfirmasi+penghapusan")
                return
        }
        if err := h.admin.DeleteCategory(c.Param("id")); err != nil {
                h.redirect(c, "/admin/categories?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "category.delete", "category", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/categories?success=1")
}
func (h *Handler) adminSuppliers(c *gin.Context) {
        suppliers, _ := h.repo.ListSuppliers()
        logs, _ := h.repo.ListSyncLogs(20)
        h.render(c, "admin/suppliers.html", pageData{"Title": "Supplier", "PageClass": "admin-page", "Suppliers": suppliers, "Logs": logs, "Error": c.Query("error"), "Success": successMessage(c.Query("success"))})
}
func (h *Handler) adminSupplierSave(c *gin.Context) {
        user := middleware.CurrentUser(c)
        supplier, err := h.admin.SaveSupplier(c.Param("id"), service.SupplierInput{
                Enabled: formBool(c, "enabled"), Priority: formInt(c, "priority", 99), Primary: formBool(c, "primary"),
                BaseURL: c.PostForm("base_url"), TimeoutSeconds: formInt(c, "timeout_seconds", 30), RetryCount: formInt(c, "retry_count", 1),
        })
        if err != nil {
                h.redirect(c, "/admin/suppliers?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(user.ID, "supplier.update", "supplier", supplier.ID, "", middleware.ClientIP(c))
        h.redirect(c, "/admin/suppliers?success=1")
}
func (h *Handler) adminSupplierTest(c *gin.Context) {
        user := middleware.CurrentUser(c)
        health, err := h.commerce.TestSupplier(c.Request.Context(), c.Param("id"))
        message := fmt.Sprintf("Health check selesai; saldo %s.", formatMoney(health.Balance))
        if err != nil {
                h.redirect(c, "/admin/suppliers?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(user.ID, "supplier.test", "supplier", c.Param("id"), message, middleware.ClientIP(c))
        h.redirect(c, "/admin/suppliers?success="+url.QueryEscape(message))
}
func (h *Handler) adminSupplierSync(c *gin.Context) {
        user := middleware.CurrentUser(c)
        if err := h.commerce.SyncSupplier(c.Request.Context(), c.Param("id")); err != nil {
                h.redirect(c, "/admin/suppliers?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(user.ID, "supplier.sync", "supplier", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/suppliers?success=Katalog+supplier+berhasil+disinkronkan")
}
func (h *Handler) adminOrders(c *gin.Context) {
        filter, err := h.adminOrderFilter(c)
        if err != nil {
                h.redirect(c, "/admin/orders?error="+url.QueryEscape(err.Error()))
                return
        }
        page := pageNumber(c.Query("page"), 1)
        orders, total, err := h.repo.ListOrdersFiltered(filter, 30, (page-1)*30)
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Pesanan tidak dapat dimuat.")
                return
        }
        query := c.Request.URL.Query()
        query.Del("page")
        exportQuery := query.Encode()
        exportURL := "/admin/orders/export"
        if exportQuery != "" {
                exportURL += "?" + exportQuery
        }
        data := pageData{
                "Title": "Pesanan", "PageClass": "admin-page", "Orders": h.orderViews(orders),
                "Total": total, "Page": page, "Search": filter.Search, "Status": filter.Status,
                "PaymentStatus": filter.PaymentStatus, "CreatedFrom": c.Query("created_from"),
                "CreatedTo": c.Query("created_to"), "ExportURL": exportURL, "Error": c.Query("error"),
                "JokiFilter": filter.JokiOnly,
        }
        h.render(c, "admin/orders.html", paginate(c, data, page, total, 30))
}
func (h *Handler) adminOrderDetail(c *gin.Context) {
        order, err := h.repo.FindOrder(c.Param("id"), "")
        if err != nil {
                h.errorPage(c, http.StatusNotFound, "Pesanan tidak ditemukan.")
                return
        }
        user, _ := h.repo.FindUserByID(order.UserID)
        product, _ := h.repo.FindProductIncludingDeleted(order.ProductID)
        payment, _ := h.repo.FindPaymentByOrder(order.ID)
        logs, _ := h.repo.ListSupplierLogs(order.ID, 50)
        var refunds []domain.Refund
        _ = h.repo.DB.Where("order_id = ?", order.ID).Find(&refunds).Error
        data := pageData{"Title": order.OrderNumber, "PageClass": "admin-page", "Order": order, "Customer": user, "Product": product, "Payment": payment, "Logs": logs, "Refunds": refunds,
                "Error": c.Query("error"), "Success": successMessage(c.Query("success"))}
        data["DataFields"] = labeledCustomerData(product, order)
        data["Timeline"], _ = h.repo.ListOrderEvents(order.ID, 100)
        if isJokiOrder(product) || order.FulfillmentMode == domain.FulfillmentManual {
                data["IsManual"] = true
        }
        // Kontak pelanggan + tautan WhatsApp langsung untuk komunikasi manual.
        contactName, contactPhone := orderContact(order, user)
        data["ContactName"] = contactName
        data["ContactPhone"] = contactPhone
        if wa := whatsappLink(contactPhone); wa != "" {
                data["WhatsAppLink"] = wa
        }
        // Merchant QRIS untuk panel QR di detail pesanan admin.
        qrisMerchant := h.settings.String("qris_v2_merchant_name", "")
        if qrisMerchant == "" {
                if qrisString := strings.TrimSpace(h.settings.String("qris_v2_string", "")); qrisString != "" {
                        if name, _ := qrisv2.MerchantName(qrisString); name != "" {
                                qrisMerchant = name
                        }
                }
        }
        data["QRISMerchant"] = qrisMerchant
        h.render(c, "admin/order_detail.html", data)
}
func labeledCustomerData(product *domain.Product, order *domain.Order) []map[string]string {
        var fields []struct {
                Name  string `json:"name"`
                Label string `json:"label"`
        }
        if product != nil {
                _ = json.Unmarshal([]byte(product.RequiredFields), &fields)
        }
        labels := make(map[string]string, len(fields)+8)
        for _, field := range fields {
                if field.Label != "" {
                        labels[field.Name] = field.Label
                }
        }
        for key, label := range map[string]string{
                "guest_email": "Email", "guest_phone": "No. HP", "phone": "No. HP", "whatsapp": "WhatsApp",
                "wa": "WhatsApp", "user_id": "User ID", "zone_id": "Zone ID", "id": "Data Akun",
                "other_id": "Password", "more_id": "Login Via",
        } {
                if labels[key] == "" {
                        labels[key] = label
                }
        }
        var data map[string]string
        _ = json.Unmarshal([]byte(order.CustomerData), &data)
        orderKeys := []string{"id", "other_id", "more_id", "user_id", "zone_id", "customer_no", "username", "phone", "whatsapp", "wa", "guest_email", "guest_phone"}
        var rows []map[string]string
        for _, key := range orderKeys {
                if value := strings.TrimSpace(data[key]); value != "" {
                        label := labels[key]
                        if label == "" {
                                label = key
                        }
                        rows = append(rows, map[string]string{"Label": label, "Value": value})
                }
        }
        for key, value := range data {
                matched := false
                for _, existing := range orderKeys {
                        if existing == key {
                                matched = true
                                break
                        }
                }
                if !matched && strings.TrimSpace(value) != "" {
                        rows = append(rows, map[string]string{"Label": key, "Value": value})
                }
        }
        return rows
}
// orderContact mengambil nama & nomor HP pelanggan dari data pesanan atau
// profil akun (nomor sudah dinormalisasi saat checkout/profil).
func orderContact(order *domain.Order, user *domain.User) (string, string) {
        var data map[string]string
        _ = json.Unmarshal([]byte(order.CustomerData), &data)
        name := strings.TrimSpace(data["contact_name"])
        phone := ""
        for _, key := range []string{"guest_phone", "phone", "whatsapp", "wa"} {
                if value := strings.TrimSpace(data[key]); value != "" {
                        phone = value
                        break
                }
        }
        if user != nil {
                if name == "" {
                        name = user.Name
                }
                if phone == "" {
                        phone = user.Phone
                }
        }
        if phone != "" {
                if normalized, err := security.NormalizePhone(phone); err == nil {
                        phone = normalized
                }
        }
        return name, phone
}

// whatsappLink menghasilkan tautan wa.me dari nomor terformat internasional.
func whatsappLink(phone string) string {
        phone = strings.TrimSpace(phone)
        if phone == "" {
                return ""
        }
        digits := ""
        for _, r := range phone {
                if r >= '0' && r <= '9' {
                        digits += string(r)
                }
        }
        if len(digits) < 8 {
                return ""
        }
        return "https://wa.me/" + digits
}

func isJokiOrder(product *domain.Product) bool {
        if product == nil {
                return false
        }
        haystack := strings.ToLower(product.Brand + " " + product.BrandSlug + " " + product.Name)
        return strings.Contains(haystack, "joki")
}
func (h *Handler) adminCustomers(c *gin.Context) {
        page := pageNumber(c.Query("page"), 1)
        users, total, err := h.repo.ListUsers(30, (page-1)*30, c.Query("q"), c.Query("role"), c.Query("status"))
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Pelanggan tidak dapat dimuat.")
                return
        }
        data := pageData{"Title": "Pelanggan", "PageClass": "admin-page", "Users": users, "Total": total, "Page": page, "Search": c.Query("q"), "Role": c.Query("role"), "UserStatus": c.Query("status")}
        h.render(c, "admin/customers.html", paginate(c, data, page, total, 30))
}
func (h *Handler) adminCustomerDetail(c *gin.Context) {
        user, err := h.repo.FindUserByID(c.Param("id"))
        if err != nil {
                h.errorPage(c, http.StatusNotFound, "Pengguna tidak ditemukan.")
                return
        }
        page := pageNumber(c.Query("page"), 1)
        orders, total, _ := h.repo.ListOrders(user.ID, "", 20, (page-1)*20)
        history, _ := h.repo.LoginHistory(user.ID, 30)
        sessions, _ := h.repo.ListSessions(user.ID)
        balance, _ := h.repo.WalletBalance(user.ID)
        data := pageData{"Title": user.Name, "PageClass": "admin-page", "Customer": user, "Orders": orders, "OrderTotal": total, "Page": page, "History": history, "Sessions": sessions, "Balance": balance, "Error": c.Query("error"), "Success": successMessage(c.Query("success"))}
        h.render(c, "admin/customer_detail.html", paginate(c, data, page, total, 20))
}
func (h *Handler) adminCustomerSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        user, err := h.repo.FindUserByID(c.Param("id"))
        if err != nil {
                h.errorPage(c, http.StatusNotFound, "Pengguna tidak ditemukan.")
                return
        }
        _ = c.Request.ParseForm()
        changed := false
        if rawName := c.PostForm("name"); strings.TrimSpace(rawName) != "" {
                name := strings.TrimSpace(rawName)
                if len(name) < 2 || len(name) > 120 {
                        h.redirect(c, "/admin/customers/"+user.ID+"?error=Nama+harus+2-120+karakter")
                        return
                }
                user.Name = name
                changed = true
        }
        if email := strings.ToLower(strings.TrimSpace(c.PostForm("email"))); email != "" && email != strings.ToLower(user.Email) {
                if !strings.Contains(email, "@") || len(email) > 160 {
                        h.redirect(c, "/admin/customers/"+user.ID+"?error=Format+email+tidak+valid")
                        return
                }
                if existing, err := h.repo.FindUserByEmail(email); err == nil && existing.ID != user.ID {
                        h.redirect(c, "/admin/customers/"+user.ID+"?error=Email+sudah+dipakai+akun+lain")
                        return
                }
                user.Email = email
                changed = true
        }
        if phone := strings.TrimSpace(c.PostForm("phone")); phone != user.Phone {
                if len(phone) > 32 {
                        h.redirect(c, "/admin/customers/"+user.ID+"?error=Nomor+telepon+terlalu+panjang")
                        return
                }
                user.Phone = phone
                changed = true
        }
        status := strings.TrimSpace(c.PostForm("status"))
        if status != "" {
                if status != domain.UserActive && status != domain.UserSuspended {
                        h.redirect(c, "/admin/customers/"+user.ID+"?error=Status+tidak+valid")
                        return
                }
                user.Status = status
                changed = true
        }
        if !changed {
                h.redirect(c, "/admin/customers/"+user.ID+"?success=1")
                return
        }
        user.UpdatedAt = time.Now().UTC()
        if err := h.repo.UpdateUser(user); err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Perubahan pengguna gagal disimpan.")
                return
        }
        if status == domain.UserSuspended {
                _ = h.repo.RevokeAllSessions(user.ID)
        }
        h.admin.Audit(admin.ID, "customer.save", "user", user.ID, "data akun diperbarui", middleware.ClientIP(c))
        h.redirect(c, "/admin/customers/"+user.ID+"?success=Data+akun+berhasil+disimpan")
}
func (h *Handler) adminCustomerRole(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        user, err := h.repo.FindUserByID(c.Param("id"))
        if err != nil {
                h.redirect(c, "/admin/customers?error=Pengguna+tidak+ditemukan")
                return
        }
        role := strings.TrimSpace(c.PostForm("role"))
        switch role {
        case domain.RoleAdmin, domain.RoleCustomer, domain.RoleReseller:
        default:
                h.redirect(c, "/admin/customers/"+user.ID+"?error=Peran+tidak+valid")
                return
        }
        if user.ID == admin.ID && role != domain.RoleAdmin {
                h.redirect(c, "/admin/customers/"+user.ID+"?error=Tidak+bisa+menurunkan+peran+akun+sendiri")
                return
        }
        updates := map[string]interface{}{"role": role, "updated_at": time.Now().UTC()}
        if role == domain.RoleReseller && !user.IsReseller() {
                until := time.Now().UTC().AddDate(1, 0, 0)
                updates["reseller_until"] = until
        }
        if err := h.repo.DB.Model(&domain.User{}).Where("id = ?", user.ID).Updates(updates).Error; err != nil {
                h.redirect(c, "/admin/customers/"+user.ID+"?error="+sanitizeURLMessage(err.Error()))
                return
        }
        if role == domain.RoleReseller {
                _ = h.notify.Notify(user.ID, "reseller_active", "Peran reseller aktif", "Akun kamu kini berperan reseller. Nikmati harga khusus reseller di seluruh katalog.")
        }
        h.admin.Audit(admin.ID, "customer.role", "user", user.ID, role, middleware.ClientIP(c))
        h.redirect(c, "/admin/customers/"+user.ID+"?success=Peran+disimpan+menjadi+"+role)
}
func (h *Handler) adminSettings(c *gin.Context) {
        settings, _ := h.settings.All()
        h.render(c, "admin/settings.html", pageData{"Title": "Pengaturan", "PageClass": "admin-page", "AdminSettings": settings, "QuickButtons": h.quickButtonsRows(), "NavbarLinks": h.navbarLinksRows(), "NavbarIcons": navbarIconOptions(), "FaviconURL": h.settings.String("favicon_url", ""), "OGImageURL": h.settings.String("og_image_url", ""), "Success": successMessage(c.Query("success")), "Error": c.Query("error")})
}
func (h *Handler) quickButtonsRows() []map[string]string {
        rows := make([]map[string]string, 5)
        for i := range rows {
                rows[i] = map[string]string{"label": "", "sub": "", "badge": "", "image": "", "link": ""}
        }
        var parsed []map[string]string
        _ = json.Unmarshal([]byte(h.settings.String("home_quick_buttons", "")), &parsed)
        for i := 0; i < len(parsed) && i < 5; i++ {
                for _, key := range []string{"label", "sub", "badge", "image", "link"} {
                        if parsed[i][key] != "" {
                                rows[i][key] = parsed[i][key]
                        }
                }
        }
        return rows
}
func (h *Handler) navbarLinksRows() []map[string]string {
        rows := make([]map[string]string, 6)
        for i := range rows {
                rows[i] = map[string]string{"label": "", "link": "", "icon": ""}
        }
        var parsed []map[string]string
        _ = json.Unmarshal([]byte(h.settings.String("navbar_links", "[]")), &parsed)
        for i := 0; i < len(parsed) && i < 6; i++ {
                for _, key := range []string{"label", "link", "icon"} {
                        if parsed[i][key] != "" {
                                rows[i][key] = parsed[i][key]
                        }
                }
        }
        return rows
}
func (h *Handler) adminNavbarSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        _ = c.Request.ParseForm()
        links := make([]map[string]string, 0, 6)
        for i := 1; i <= 6; i++ {
                label := strings.TrimSpace(c.PostForm(fmt.Sprintf("nav_label%d", i)))
                if label == "" {
                        continue
                }
                link := strings.TrimSpace(c.PostForm(fmt.Sprintf("nav_link%d", i)))
                if link == "" {
                        link = "/products"
                }
                if !validInternalURL(link) {
                        h.redirect(c, "/admin/settings?error=Link+navbar+harus+path+internal+yang+valid")
                        return
                }
                icon := strings.TrimSpace(c.PostForm(fmt.Sprintf("nav_icon%d", i)))
                if !validNavbarIcon(icon) {
                        icon = ""
                }
                links = append(links, map[string]string{"label": label, "link": link, "icon": icon})
        }
        encoded, err := json.Marshal(links)
        if err != nil {
                h.redirect(c, "/admin/settings?error=Konfigurasi+navbar+tidak+valid")
                return
        }
        if err := h.settings.Set("navbar_links", string(encoded)); err != nil {
                h.redirect(c, "/admin/settings?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "settings.navbar", "settings", "navbar_links", "", middleware.ClientIP(c))
        h.redirect(c, "/admin/settings?success=Navbar+berhasil+disimpan")
}
func (h *Handler) navbarLinkViews() []map[string]string {
        var parsed []map[string]string
        _ = json.Unmarshal([]byte(h.settings.String("navbar_links", "[]")), &parsed)
        links := make([]map[string]string, 0, len(parsed))
        for _, entry := range parsed {
                label := strings.TrimSpace(entry["label"])
                link := strings.TrimSpace(entry["link"])
                if label == "" || !validInternalURL(link) {
                        continue
                }
                icon := strings.TrimSpace(entry["icon"])
                if !validNavbarIcon(icon) {
                        icon = ""
                }
                links = append(links, map[string]string{"label": label, "link": link, "icon": icon})
        }
        return links
}
func (h *Handler) adminQuickButtonsSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        _ = c.Request.ParseForm()
        buttons := make([]map[string]string, 0, 5)
        for i := 1; i <= 5; i++ {
                label := strings.TrimSpace(c.PostForm(fmt.Sprintf("label%d", i)))
                if label == "" {
                        continue
                }
                entry := map[string]string{
                        "label": label,
                        "sub":   strings.TrimSpace(c.PostForm(fmt.Sprintf("sub%d", i))),
                        "badge": strings.TrimSpace(c.PostForm(fmt.Sprintf("badge%d", i))),
                        "image": strings.TrimSpace(c.PostForm(fmt.Sprintf("image%d", i))),
                        "link":  strings.TrimSpace(c.PostForm(fmt.Sprintf("link%d", i))),
                }
                if entry["link"] == "" {
                        entry["link"] = "/products"
                }
                buttons = append(buttons, entry)
        }
        encoded, err := json.Marshal(buttons)
        if err != nil {
                h.redirect(c, "/admin/settings?error=Konfigurasi+tombol+tidak+valid")
                return
        }
        if err := h.settings.Set("home_quick_buttons", string(encoded)); err != nil {
                h.redirect(c, "/admin/settings?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "settings.quickbuttons", "settings", "home_quick_buttons", "", middleware.ClientIP(c))
        h.redirect(c, "/admin/settings?success=Tombol+cepat+berhasil+disimpan")
}

var textSettings = map[string]bool{
        "contact_whatsapp": true, "contact_telegram": true, "contact_email": true,
        "social_instagram": true, "social_discord": true, "cs_widget_text": true,
        "store_name": true, "store_description": true, "footer_text": true,
        "hero_title": true, "hero_subtitle": true, "payment_instructions": true,
        "qris_v2_merchant_name": true, "qris_v2_string": true, "qris_v2_amount_mode": true,
        "mascot_expression": true, "mascot_pages": true, "brand_primary": true,
        "timezone": true, "currency": true, "payment_provider": true, "site_logo_url": true,
        "google_client_id": true, "google_client_secret": true, "google_redirect_url": true,
        "turnstile_site_key": true, "turnstile_secret_key": true, "turnstile_expected_host": true,
}

var panelSecretSettingKeys = map[string]bool{
        "google_client_secret": true,
        "turnstile_secret_key": true,
}

func (h *Handler) adminSettingsSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        _ = c.Request.ParseForm()
        for key, values := range c.Request.PostForm {
                lowerKey := strings.ToLower(key)
                panelSecret := panelSecretSettingKeys[key]
                if len(values) == 0 || key == "_csrf" || (!panelSecret && (strings.Contains(lowerKey, "secret") || strings.Contains(lowerKey, "password") || strings.Contains(lowerKey, "api_key"))) {
                        continue
                }
                var value interface{} = values[0]
                if !textSettings[key] {
                        if strings.EqualFold(values[0], "true") || strings.EqualFold(values[0], "false") {
                                value = strings.EqualFold(values[0], "true")
                        } else if number, err := strconv.ParseInt(values[0], 10, 64); err == nil {
                                value = number
                        }
                }
                if err := h.settings.Set(key, value); err != nil {
                        h.redirect(c, "/admin/settings?error="+url.QueryEscape(err.Error()))
                        return
                }
        }
        h.syncSpecialProducts()
        h.admin.Audit(admin.ID, "settings.update", "settings", "", "", middleware.ClientIP(c))
        h.redirect(c, "/admin/settings?success=1")
}
func (h *Handler) syncSpecialProducts() {
        price := int64(h.settings.Int("reseller_plan_price", 0))
        if price < 0 {
                price = 0
                _ = h.settings.Set("reseller_plan_price", price)
        }
        if err := h.repo.DB.Model(&domain.Product{}).Where("id = ?", service.ResellerPlanProductID).Update("selling_price", price).Error; err != nil {
                return
        }
        min := int64(h.settings.Int("wallet_topup_min", 10000))
        if min <= 0 {
                min = 10000
        }
        _ = h.repo.DB.Model(&domain.Product{}).Where("id = ? AND COALESCE(selling_price, 0) <= 0", service.WalletTopupProductID).Update("selling_price", min).Error
}
func (h *Handler) SyncResellerPricing() {
        h.syncSpecialProducts()
}
func (h *Handler) adminMarquees(c *gin.Context) {
        marquees, _ := h.repo.ListMarquees()
        var edit *domain.Marquee
        if id := c.Query("edit"); id != "" {
                if found, err := h.repo.FindMarquee(id); err == nil {
                        edit = found
                }
        }
        h.render(c, "admin/marquees.html", pageData{"Title": "Running Text", "PageClass": "admin-page", "Marquees": marquees, "Edit": edit, "Error": c.Query("error"), "Success": successMessage(c.Query("success"))})
}
func (h *Handler) adminMarqueeSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        link := strings.TrimSpace(c.PostForm("link"))
        if link != "" && !validInternalURL(link) {
                h.redirect(c, "/admin/marquees?error=Link+harus+path+internal+yang+valid")
                return
        }
        marquee, err := h.admin.SaveMarquee(c.Param("id"), service.MarqueeInput{
                Text: c.PostForm("text"), Link: link, Direction: c.PostForm("direction"), Speed: formInt(c, "speed", 28),
                Position: c.PostForm("position"), Active: formBool(c, "active"), SortOrder: formInt(c, "sort_order", 0),
                StartsAt: c.PostForm("starts_at"), EndsAt: c.PostForm("ends_at"),
        })
        if err != nil {
                h.redirect(c, "/admin/marquees?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "marquee.save", "marquee", marquee.ID, "", middleware.ClientIP(c))
        h.redirect(c, "/admin/marquees?success=1")
}
func (h *Handler) adminMarqueeDelete(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if c.PostForm("confirmation") != "HAPUS" {
                h.redirect(c, "/admin/marquees?error=Ketik+HAPUS+untuk+mengonfirmasi+penghapusan")
                return
        }
        if err := h.repo.DeleteMarquee(c.Param("id")); err != nil {
                h.redirect(c, "/admin/marquees?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "marquee.delete", "marquee", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/marquees?success=1")
}
func broadcastInput(c *gin.Context) service.BroadcastInput {
        return service.BroadcastInput{
                ID: c.Param("id"), Title: c.PostForm("title"), Message: c.PostForm("message"), Type: c.PostForm("type"),
                Category: c.PostForm("category"), Audience: c.PostForm("audience"), Role: c.PostForm("role"),
                RegisteredAfter: c.PostForm("registered_after"), RegisteredBefore: c.PostForm("registered_before"),
                UserIDs: c.PostForm("user_ids"), Status: c.PostForm("status"), ScheduledAt: c.PostForm("scheduled_at"),
        }
}
func (h *Handler) adminBroadcasts(c *gin.Context) {
        broadcasts, _ := h.repo.ListBroadcasts(100)
        var edit *domain.Broadcast
        if id := c.Query("edit"); id != "" {
                if found, err := h.repo.FindBroadcast(id); err == nil {
                        edit = found
                }
        }
        h.render(c, "admin/broadcasts.html", pageData{"Title": "Broadcast", "PageClass": "admin-page", "Broadcasts": broadcasts, "Edit": edit, "Error": c.Query("error"), "Success": successMessage(c.Query("success"))})
}
func (h *Handler) adminBroadcastSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        input := broadcastInput(c)
        if c.PostForm("action") == "preview" {
                broadcast, recipients, total, err := h.admin.PreviewBroadcast(admin.ID, input)
                if err != nil {
                        h.redirect(c, "/admin/broadcasts?error="+url.QueryEscape(err.Error()))
                        return
                }
                h.render(c, "admin/broadcast_preview.html", pageData{"Title": "Preview Broadcast", "PageClass": "admin-page", "Broadcast": broadcast, "Recipients": recipients, "Total": total})
                return
        }
        broadcast, err := h.admin.SaveBroadcast(admin.ID, input)
        if err != nil {
                h.redirect(c, "/admin/broadcasts?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "broadcast.save", "broadcast", broadcast.ID, "", middleware.ClientIP(c))
        h.redirect(c, "/admin/broadcasts?success=1")
}
func (h *Handler) adminBroadcastDetail(c *gin.Context) {
        broadcast, err := h.repo.FindBroadcast(c.Param("id"))
        if err != nil {
                h.errorPage(c, http.StatusNotFound, "Broadcast tidak ditemukan.")
                return
        }
        deliveries, _ := h.repo.ListBroadcastDeliveries(broadcast.ID, 200)
        stats, _ := h.repo.BroadcastDeliveryStats(broadcast.ID)
        recipients := make(map[string]*domain.User, len(deliveries))
        for i := range deliveries {
                if user, err := h.repo.FindUserByID(deliveries[i].UserID); err == nil {
                        recipients[user.ID] = user
                }
        }
        h.render(c, "admin/broadcast_detail.html", pageData{"Title": broadcast.Title, "PageClass": "admin-page", "Broadcast": broadcast, "Deliveries": deliveries, "Stats": stats, "Recipients": recipients, "Error": c.Query("error")})
}
func (h *Handler) adminBroadcastCancel(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        cancelled, err := h.admin.CancelBroadcast(c.Param("id"))
        if err != nil || !cancelled {
                message := "broadcast tidak dapat dibatalkan"
                if err != nil {
                        message = err.Error()
                }
                h.redirect(c, "/admin/broadcasts?error="+url.QueryEscape(message))
                return
        }
        h.admin.Audit(admin.ID, "broadcast.cancel", "broadcast", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/broadcasts?success=1")
}
func (h *Handler) adminBroadcastDelete(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if c.PostForm("confirmation") != "HAPUS" {
                h.redirect(c, "/admin/broadcasts/"+c.Param("id")+"?error=Ketik+HAPUS+untuk+mengonfirmasi+penghapusan")
                return
        }
        if err := h.admin.DeleteBroadcast(c.Param("id")); err != nil {
                h.redirect(c, "/admin/broadcasts/"+c.Param("id")+"?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "broadcast.delete", "broadcast", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/broadcasts?success=1")
}
func (h *Handler) adminDatabase(c *gin.Context) {
        backups, _ := h.repo.ListBackups(30)
        size, _ := h.repo.DatabaseSize()
        integrity, integrityErr := h.admin.DatabaseIntegrity(c.Request.Context())
        table := c.Query("table")
        if table == "" {
                table = "products"
        }
        search := strings.TrimSpace(c.Query("q"))
        if runes := []rune(search); len(runes) > 120 {
                search = string(runes[:120])
        }
        page := pageNumber(c.Query("page"), 1)
        explored, err := h.admin.ExplorePage(table, search, 50, (page-1)*50)
        if err != nil {
                h.redirect(c, "/admin/database?error="+url.QueryEscape(err.Error()))
                return
        }
        data := pageData{
                "Title": "Database", "PageClass": "admin-page", "Backups": backups, "DatabaseSize": size,
                "Integrity": integrity, "IntegrityError": integrityErr, "Tables": service.DatabaseExportTables(),
                "Table": table, "Search": search, "Columns": explored.Columns, "Rows": explored.Rows,
                "Total": explored.Total, "Page": page, "Error": c.Query("error"), "Success": successMessage(c.Query("success")),
        }
        h.render(c, "admin/database.html", paginate(c, data, page, explored.Total, 50))
}
func (h *Handler) adminBackup(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if _, err := h.admin.Backup(admin.ID); err != nil {
                h.redirect(c, "/admin/database?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "database.backup", "database", "", "", middleware.ClientIP(c))
        h.redirect(c, "/admin/database?success=1")
}
func (h *Handler) adminRestore(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if c.PostForm("confirmation") != "RESTORE" {
                h.redirect(c, "/admin/database?error=Ketik+RESTORE+untuk+mengonfirmasi+operasi+restore")
                return
        }
        middleware.ReleaseDatabaseGate(c)
        if err := h.admin.Restore(c.PostForm("backup_id"), admin.ID, middleware.ClientIP(c)); err != nil {
                h.redirect(c, "/admin/database?error="+url.QueryEscape(err.Error()))
                return
        }
        h.redirect(c, "/admin/database?success=1")
}
func (h *Handler) adminIntegrity(c *gin.Context) {
        result, err := h.admin.DatabaseIntegrity(c.Request.Context())
        if err != nil || result != "ok" {
                h.redirect(c, "/admin/database?error="+url.QueryEscape(fmt.Sprintf("Integrity check: %s %v", result, err)))
                return
        }
        h.redirect(c, "/admin/database?success=1")
}
func (h *Handler) adminExport(c *gin.Context) {
        table := c.Query("table")
        format := strings.ToLower(c.Query("format"))
        if format == "" {
                format = "json"
        }
        if format != "csv" && format != "json" {
                c.JSON(http.StatusBadRequest, gin.H{"error": "format ekspor harus csv atau json"})
                return
        }
        search := strings.TrimSpace(c.Query("q"))
        if runes := []rune(search); len(runes) > 120 {
                search = string(runes[:120])
        }
        if _, err := h.admin.ExplorePage(table, search, 1, 0); err != nil {
                c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
                return
        }
        filename := "mount-store-" + table + "-" + time.Now().UTC().Format("20060102-150405") + "." + format
        contentType := "application/json; charset=utf-8"
        if format == "csv" {
                contentType = "text/csv; charset=utf-8"
        }
        c.Header("Content-Type", contentType)
        c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
        c.Header("Cache-Control", "no-store")
        if err := h.admin.WriteDatabaseExport(c.Writer, table, format, search); err != nil {
                c.Error(err)
                return
        }
        h.admin.Audit(middleware.CurrentUser(c).ID, "database.export", "database", table, format, middleware.ClientIP(c))
}
func (h *Handler) adminLogs(c *gin.Context) {
        audits, _ := h.repo.ListAuditLogs(100)
        systemLogs, _ := h.repo.ListSystemLogs(100)
        jobs, _ := h.repo.ListJobs(100)
        h.render(c, "admin/logs.html", pageData{"Title": "Log & Audit", "PageClass": "admin-page", "Audits": audits, "SystemLogs": systemLogs, "Jobs": jobs, "Success": successMessage(c.Query("success"))})
}
func (h *Handler) adminJobRetry(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if err := h.repo.RetryJob(c.Param("id")); err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Job tidak dapat diulang.")
                return
        }
        h.admin.Audit(admin.ID, "job.retry", "job", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/logs?success=1")
}
func successMessage(value string) string {
        if value == "1" {
                return "Perubahan berhasil disimpan."
        }
        return value
}
func formBool(c *gin.Context, key string) bool {
        return c.PostForm(key) == "on" || strings.EqualFold(c.PostForm(key), "true") || c.PostForm(key) == "1"
}
func formInt(c *gin.Context, key string, fallback int) int {
        value, err := strconv.Atoi(c.PostForm(key))
        if err != nil {
                return fallback
        }
        return value
}
func formInt64(c *gin.Context, key string, fallback int64) int64 {
        value, err := strconv.ParseInt(c.PostForm(key), 10, 64)
        if err != nil {
                return fallback
        }
        return value
}
func validHTTPURL(value string) bool {
        if value == "" {
                return true
        }
        parsed, err := url.Parse(value)
        return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}
func validInternalURL(value string) bool {
        parsed, err := url.Parse(value)
        return err == nil && parsed.Host == "" && parsed.Scheme == "" && strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//")
}
func (h *Handler) adminBanners(c *gin.Context) {
        banners, _ := h.repo.ListBanners()
        var edit *domain.Banner
        if id := c.Query("edit"); id != "" {
                if found, err := h.repo.FindBanner(id); err == nil {
                        edit = found
                }
        }
        h.render(c, "admin/banners.html", pageData{"Title": "Banner Promo", "PageClass": "admin-page", "Banners": banners, "Edit": edit, "Error": c.Query("error"), "Success": successMessage(c.Query("success"))})
}
func (h *Handler) adminBannerSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        _ = c.Request.ParseMultipartForm(bannerMaxBytes)
        link := strings.TrimSpace(c.PostForm("link"))
        imageURL := strings.TrimSpace(c.PostForm("image_url"))
        if uploaded, err := bannerImageDataURL(c, "image_upload"); err != nil {
                h.redirect(c, "/admin/banners?error="+sanitizeURLMessage(err.Error()))
                return
        } else if uploaded != "" {
                imageURL = uploaded
        }
        if link != "" && !validHTTPSURL(link) && !strings.HasPrefix(link, "/") {
                h.redirect(c, "/admin/banners?error=Link+harus+http(s)+atau+path+internal")
                return
        }
        if imageURL == "" {
                h.redirect(c, "/admin/banners?error=Gambar+wajib+diisi+atau+diunggah")
                return
        }
        banner, err := h.admin.SaveBanner(c.Param("id"), service.BannerInput{
                Title: c.PostForm("title"), ImageURL: imageURL, Link: link, ProductSlug: c.PostForm("product_slug"),
                Position: c.PostForm("position"), Placement: formInt(c, "placement", 0), Active: formBool(c, "active"),
                StartsAt: c.PostForm("starts_at"), EndsAt: c.PostForm("ends_at"),
        })
        if err != nil {
                h.redirect(c, "/admin/banners?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "banner.save", "banner", banner.ID, "", middleware.ClientIP(c))
        h.redirect(c, "/admin/banners?success=1")
}

// bannerMaxBytes batas unggahan banner: 8MB supaya banner canvas studio
// (PNG 1600x600 / 1080x1080) lolos tanpa ditolak.
const bannerMaxBytes = 8 << 20

// bannerImageStore menyimpan file banner ke storage/uploads/banners dan
// mengembalikan URL /media/banners/<nama>. Alternatif yang lebih andal
// dibanding data URL raksasa di database.
func bannerImageStore(c *gin.Context, field string) (string, error) {
        file, header, err := c.Request.FormFile(field)
        if err == http.ErrMissingFile {
                return "", nil
        }
        if err != nil {
                return "", err
        }
        defer file.Close()
        if header.Size <= 0 || header.Size > bannerMaxBytes {
                return "", fmt.Errorf("ukuran gambar banner maksimal 8MB")
        }
        raw, err := io.ReadAll(io.LimitReader(file, bannerMaxBytes+1))
        if err != nil {
                return "", err
        }
        if len(raw) == 0 || len(raw) > bannerMaxBytes {
                return "", fmt.Errorf("ukuran gambar banner maksimal 8MB")
        }
        contentType := http.DetectContentType(raw)
        ext := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}[contentType]
        if ext == "" {
                return "", fmt.Errorf("format gambar harus PNG, JPG, GIF, atau WebP")
        }
        dir := filepath.Join(uploadsRoot(), "banners")
        if err := os.MkdirAll(dir, 0o755); err != nil {
                return "", err
        }
        name := uuid.NewString() + ext
        if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
                return "", err
        }
        return "/media/banners/" + name, nil
}

// bannerImageDataURL kompatibilitas: bila file terlalu besar untuk data URL,
// fallback menyimpan sebagai file. Data URL tetap didukung untuk payload kecil.
func bannerImageDataURL(c *gin.Context, field string) (string, error) {
        if url, err := bannerImageStore(c, field); err != nil {
                return "", err
        } else if url != "" {
                return url, nil
        }
        return "", nil
}
func (h *Handler) adminBannerDelete(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        if c.PostForm("confirmation") != "HAPUS" {
                h.redirect(c, "/admin/banners?error=Ketik+HAPUS+untuk+mengonfirmasi+penghapusan")
                return
        }
        if err := h.repo.DeleteBanner(c.Param("id")); err != nil {
                h.redirect(c, "/admin/banners?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "banner.delete", "banner", c.Param("id"), "", middleware.ClientIP(c))
        h.redirect(c, "/admin/banners?success=1")
}
func validHTTPSURL(value string) bool {
        parsed, err := url.Parse(value)
        if err != nil {
                return false
        }
        return parsed.Scheme == "http" || parsed.Scheme == "https"
}
func (h *Handler) adminProductQuick(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        id := c.Param("id")
        product, err := h.repo.FindProduct(id)
        if err != nil {
                h.redirect(c, "/admin/products?error=Produk+tidak+ditemukan")
                return
        }
        switch c.PostForm("action") {
        case "price":
                newPrice := formInt64(c, "selling_price", product.SellingPrice)
                if newPrice < 0 {
                        newPrice = 0
                }
                product.SellingPrice = newPrice
        case "featured":
                product.Featured = !product.Featured
        case "popular":
                product.Popular = !product.Popular
        case "visible":
                product.Visible = !product.Visible
        case "stock":
                product.UnlimitedStock = formBool(c, "unlimited_stock")
                product.Stock = formInt(c, "stock", product.Stock)
        default:
                h.redirect(c, "/admin/products?error=Aksi+tidak+dikenal")
                return
        }
        product.UpdatedAt = time.Now().UTC()
        if err := h.repo.DB.Save(product).Error; err != nil {
                h.redirect(c, "/admin/products?error="+url.QueryEscape(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "product.quick."+c.PostForm("action"), "product", product.ID, "", middleware.ClientIP(c))
        h.redirect(c, "/admin/products?success=1")
}
