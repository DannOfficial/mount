package handler

import (
        "encoding/json"
        "html/template"
        "net/http"
        "strconv"
        "strings"
        "time"
        "unicode"

        "github.com/gin-gonic/gin"

        "github.com/google/uuid"
        "mountstore/internal/domain"
        "mountstore/internal/middleware"
        "mountstore/internal/repository"
)

type publicProduct struct {
        ID             string    `json:"id"`
        Code           string    `json:"-"` // kode supplier disembunyikan dari response publik (privacy)
        Name           string    `json:"name"`
        Slug           string    `json:"slug"`
        CategoryID     string    `json:"category_id"`
        CategoryName   string    `json:"category_name"`
        Description    string    `json:"description"`
        ImageURL       string    `json:"image_url"`
        BrandImage     string    `json:"brand_image"`
        Brand          string    `json:"brand"`
        SupplierType   string    `json:"-"` // identitas supplier disembunyikan dari response publik (privacy)
        ArtworkIcon    string    `json:"artwork_icon"`
        ArtworkKind    string    `json:"artwork_kind"`
        ArtworkLabel   string    `json:"artwork_label"`
        CheckerType    string    `json:"checker_type"`
        ProductType    string    `json:"product_type"`
        SellingPrice   int64     `json:"selling_price"`
        Stock          int       `json:"stock"`
        UnlimitedStock bool      `json:"unlimited_stock"`
        Sold           int64     `json:"sold"`
        Status         string    `json:"status"`
        Visible        bool      `json:"visible"`
        Featured       bool      `json:"featured"`
        Popular        bool      `json:"popular"`
        RequiredFields string    `json:"required_fields"`
        CreatedAt      time.Time `json:"created_at"`
        UpdatedAt      time.Time `json:"updated_at"`
}

func toPublicProduct(product repository.ProductView) publicProduct {
        artworkIcon, artworkKind, artworkLabel := productArtworkMetadata(product)
        return publicProduct{
                ID: product.ID, Code: product.Code, Name: product.Name, Slug: product.Slug,
                CategoryID: product.CategoryID, CategoryName: product.CategoryName,
                Description: product.Description, ImageURL: product.ImageURL, BrandImage: brandImageURL(product), Brand: product.Brand, SupplierType: product.SupplierType,
                ArtworkIcon: artworkIcon, ArtworkKind: artworkKind, ArtworkLabel: artworkLabel, CheckerType: productCheckerType(product),
                ProductType:  product.ProductType,
                SellingPrice: product.SellingPrice, Stock: product.Stock, UnlimitedStock: product.UnlimitedStock, Sold: product.Sold,
                Status: product.Status, Visible: product.Visible, Featured: product.Featured, Popular: product.Popular,
                RequiredFields: product.RequiredFields, CreatedAt: product.CreatedAt, UpdatedAt: product.UpdatedAt,
        }
}

var brandImageFiles = map[string]string{
        "mobile legends": "/static/images/games/mobile-legends.jpg",
        "mlbb":           "/static/images/games/mobile-legends.jpg",
        "free fire":      "/static/images/games/free-fire.png",
        "honor of kings": "/static/images/games/honor-of-kings.jpg",
        "pubg":           "/static/images/games/pubg-mobile.jpg",
        "roblox":         "/static/images/games/roblox.jpg",
        "valorant":       "/static/images/games/valorant.jpg",
        "genshin":        "/static/images/games/genshin-impact.png",
        "dana":           "/static/images/payments/dana.svg",
        "ovo":            "/static/images/payments/ovo.svg",
        "gopay":          "/static/images/payments/gopay.svg",
        "shopeepay":      "/static/images/payments/shopeepay.svg",
        "by.u":           "/static/images/payments/byu.jpg",
        "byu":            "/static/images/payments/byu.jpg",
        "telkomsel":      "/static/images/payments/telkomsel.png",
        "tri":            "/static/images/payments/tri.png",
        "axis":           "/static/images/payments/axis.png",
        "indosat":        "/static/images/payments/indosat.png",
        "smartfren":      "/static/images/payments/smartfren.png",
        "pln":            "/static/images/payments/pln.png",
        "bca":            "/static/images/payments/bca.svg",
        "go pay":         "/static/images/payments/gopay.svg",
        "shopee pay":     "/static/images/payments/shopeepay.svg",
        "pulsa":          "/static/images/payments/telkomsel.png",
        "xl":             "/static/images/payments/xl.png",
        "mandiri":        "/static/images/payments/mandiri.svg",
        "bni":            "/static/images/payments/bni.svg",
        "bri":            "/static/images/payments/bri.svg",
        "qris":           "/static/images/payments/qris.svg",
        "linkaja":        "/static/images/payments/linkaja.svg",
        "alfamart":       "/static/images/payments/alfamart.svg",
}

func brandImageURL(product repository.ProductView) string {
        if product.ImageURL != "" {
                return product.ImageURL
        }
        haystack := normalizeBrandText(product.Brand + " " + product.Name + " " + product.SupplierType)
        for term, file := range brandImageFiles {
                normalized := normalizeBrandText(term)
                if strings.Contains(haystack, normalized) {
                        return file
                }
        }
        return ""
}

func normalizeBrandText(value string) string {
        var builder strings.Builder
        for _, character := range strings.ToLower(value) {
                if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' {
                        builder.WriteRune(character)
                }
        }
        return builder.String()
}

func productCheckerType(product repository.ProductView) string {
        haystack := strings.ToLower(product.Brand + " " + product.Name + " " + product.CategoryName)
        productText := strings.ToLower(product.Brand + " " + product.Name)
        if strings.Contains(haystack, "mobile legends") || strings.Contains(haystack, "mlbb") {
                return "ml"
        }
        if strings.Contains(haystack, "free fire") {
                return "ff"
        }
        if strings.Contains(haystack, "roblox") {
                return "roblox"
        }
        if strings.Contains(haystack, "genshin") {
                return "genshin"
        }
        if strings.Contains(haystack, "honor of kings") {
                return "hok"
        }
        if strings.Contains(haystack, "valorant") {
                return "valorant"
        }
        if strings.Contains(haystack, "wild rift") || strings.Contains(haystack, "league of legends") {
                return "valorant"
        }
        if strings.Contains(productText, "pln") || strings.Contains(productText, "listrik") {
                return "pln"
        }
        if phoneDestinationProduct(productText, strings.ToLower(product.CategoryID)) {
                return "ewallet"
        }
        return ""
}

// phoneDestinationProduct reports whether the product destination is an
// Indonesian phone number (pulsa, paket data, e-wallet top-up) so the
// phone/carrier validator can run before checkout.
func phoneDestinationProduct(haystack, categoryID string) bool {
        if categoryID != "pulsa-pln" && !strings.Contains(haystack, "pulsa") {
                return false
        }
        operators := []string{
                "telkomsel", "indosat", "im3", "xl", "axiata", "axis", "tri", "smartfren",
                "by.u", "byu", "dana", "gopay", "go pay", "ovo", "shopee pay", "shopeepay",
                "linkaja", "link aja", "isaku", "gopayz", "pulsa", "data", "wifi", "orbit",
        }
        for _, operator := range operators {
                if strings.Contains(haystack, operator) {
                        return true
                }
        }
        return false
}

func productArtworkMetadata(product repository.ProductView) (icon, kind, label string) {
        brand := strings.ToLower(product.Brand)
        search := strings.ToLower(product.Brand + " " + product.Name)
        category := strings.ToLower(product.CategoryID + " " + product.CategoryName)
        type artwork struct {
                icon  string
                terms []string
                label string
        }
        mobile := []artwork{
                {icon: "brand-telkomsel", terms: []string{"telkomsel"}, label: "Telkomsel"},
                {icon: "brand-axis", terms: []string{"axis"}, label: "AXIS"},
                {icon: "brand-indosat", terms: []string{"indosat", "im3"}, label: "Indosat"},
                {icon: "brand-smartfren", terms: []string{"smartfren"}, label: "Smartfren"},
                {icon: "brand-three", terms: []string{"three", "tri"}, label: "Tri"},
                {icon: "brand-xl", terms: []string{"xl", "axiata"}, label: "XL"},
                {icon: "brand-byu", terms: []string{"byu", "by.u"}, label: "by.U"},
        }
        games := []artwork{
                {icon: "brand-mobile-legends", terms: []string{"mobile legends", "mobile legend", "mlbb", "ml"}, label: "Mobile Legends"},
                {icon: "brand-free-fire", terms: []string{"free fire", "ff"}, label: "Free Fire"},
                {icon: "brand-pubg", terms: []string{"pubg"}, label: "PUBG"},
                {icon: "brand-genshin", terms: []string{"genshin"}, label: "Genshin Impact"},
                {icon: "brand-valorant", terms: []string{"valorant"}, label: "VALORANT"},
        }
        wallets := []artwork{
                {icon: "brand-dana", terms: []string{"dana"}, label: "DANA"},
                {icon: "brand-ovo", terms: []string{"ovo"}, label: "OVO"},
                {icon: "brand-gopay", terms: []string{"gopay", "go pay", "go-pay", "go-pay"}, label: "GoPay"},
                {icon: "brand-shopeepay", terms: []string{"shopee pay", "shopeepay", "shopee"}, label: "ShopeePay"},
        }
        utilities := []artwork{
                {icon: "brand-pln", terms: []string{"pln", "listrik"}, label: "PLN"},
        }
        matches := func(items []artwork, value string) (string, string, bool) {
                for _, item := range items {
                        for _, term := range item.terms {
                                if term == "tri" || term == "xl" || term == "ff" || term == "ml" || term == "ovo" || term == "pln" || term == "dana" {
                                        if hasArtworkToken(value, term) {
                                                return item.icon, item.label, true
                                        }
                                } else if strings.Contains(value, term) {
                                        return item.icon, item.label, true
                                }
                        }
                }
                return "", "", false
        }
        if icon, label, ok := matches(games, brand); ok {
                return icon, "game", label
        }
        if icon, label, ok := matches(wallets, brand); ok {
                return icon, "ewallet", label
        }
        if icon, label, ok := matches(utilities, brand); ok {
                return icon, "utility", label
        }
        if icon, label, ok := matches(mobile, brand); ok {
                return icon, "pulsa", label
        }
        if icon, label, ok := matches(games, search); ok {
                return icon, "game", label
        }
        if icon, label, ok := matches(wallets, search); ok {
                return icon, "ewallet", label
        }
        if icon, label, ok := matches(utilities, search); ok {
                return icon, "utility", label
        }
        if icon, label, ok := matches(mobile, search); ok {
                return icon, "pulsa", label
        }
        if strings.Contains(category, "game") || strings.Contains(category, "topup") || strings.Contains(category, "top-up") {
                return "icon-game", "game", "Game Top-Up"
        }
        for _, term := range []string{"wallet", "saldo", "dana", "ovo", "gopay", "shopee", "e-money", "emoney"} {
                if strings.Contains(category, term) {
                        return "brand-dana", "ewallet", "E-Wallet"
                }
        }
        for _, term := range []string{"pln", "listrik", "token"} {
                if strings.Contains(category, term) {
                        return "brand-pln", "utility", "Token & Tagihan"
                }
        }
        for _, term := range []string{"pulsa", "data", "paket", "sms", "telpon", "internet", "kuota"} {
                if strings.Contains(category, term) {
                        return "icon-pulsa", "pulsa", "Pulsa & Data"
                }
        }
        return "", "", ""
}

func hasArtworkToken(value, token string) bool {
        for _, word := range strings.FieldsFunc(value, func(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) }) {
                if word == token {
                        return true
                }
        }
        return false
}

func toPublicDomainProduct(product domain.Product) publicProduct {
        return toPublicProduct(repository.ProductView{Product: product})
}

func toPublicProducts(products []repository.ProductView) []publicProduct {
        result := make([]publicProduct, 0, len(products))
        for _, product := range products {
                result = append(result, toPublicProduct(product))
        }
        return result
}

func (h *Handler) home(c *gin.Context) {
        categories, _ := h.repo.ListCategories(true)
        featured, _, _ := h.repo.ListBrandCards("", "", true, false, 12, 0)
        popular, _, _ := h.repo.ListBrandCards("", "", false, true, 12, 0)
        if len(featured) == 0 {
                featured, _, _ = h.repo.ListBrandCards("", "", false, false, 12, 0)
        }
        banners, _ := h.repo.ActiveBanners("home")
        stats := struct {
                Products int64
                Orders   int64
        }{}
        _ = h.repo.DB.Model(&domain.Product{}).Where("visible = ? AND status = ?", true, "active").Count(&stats.Products).Error
        _ = h.repo.DB.Model(&domain.Order{}).Where("payment_status = ?", domain.PaymentPaid).Count(&stats.Orders).Error

        // All products, paginated server-side (?page=N) so every brand from
        // every supplier is reachable from the landing page.
        page := pageNumber(c.Query("page"), 1)
        perPage := 30
        allBrands, totalBrands, err := h.repo.ListBrandCards(c.Query("q"), c.Query("category"), false, false, perPage, (page-1)*perPage)
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Katalog belum dapat dimuat.")
                return
        }
        pages := int((totalBrands + int64(perPage) - 1) / int64(perPage))
        if pages < 1 {
                pages = 1
        }

        type categoryTile struct {
                Name string
                Slug string
                Icon string
                Link string
        }
        tiles := make([]categoryTile, 0, len(categories))
        for _, category := range categories {
                if category.Slug == "wallet" || category.Slug == "reseller" || !category.Active {
                        continue
                }
                tiles = append(tiles, categoryTile{Name: category.Name, Slug: category.Slug, Icon: category.Icon, Link: "/products?category=" + category.ID})
        }
        h.render(c, "home.html", pageData{
                "Title":         h.settings.String("store_name", "MOUNT STORE") + " — Top Up Game Termurah",
                "Featured":      featured,
                "Popular":       popular,
                "Banners":       banners,
                "CategoryTiles": tiles,
                "Stats":         stats,
                "AllBrands":     allBrands,
                "Total":         totalBrands,
                "Page":          page,
                "Pages":         pages,
                "PageList":      buildPageList(page, pages),
                "Search":        c.Query("q"),
        })
}

func (h *Handler) categoryIDBySlug(categories []domain.Category, slug string) string {
        for _, category := range categories {
                if category.Slug == slug {
                        return category.ID
                }
        }
        return ""
}

func (h *Handler) catalog(c *gin.Context) {
        page := pageNumber(c.Query("page"), 1)
        perPage := 24
        categories, _ := h.repo.ListCategories(true)
        categoryID := c.Query("category")
        if categoryID == "" {
                for _, category := range categories {
                        if category.Slug == c.Query("category_slug") {
                                categoryID = category.ID
                        }
                }
        }
        brands, total, err := h.repo.ListBrandCards(c.Query("q"), categoryID, false, false, perPage, (page-1)*perPage)
        if err != nil {
                h.errorPage(c, http.StatusInternalServerError, "Katalog belum dapat dimuat.")
                return
        }
        pages := int((total + int64(perPage) - 1) / int64(perPage))
        if pages < 1 {
                pages = 1
        }
        activeCategory := domain.Category{}
        for _, category := range categories {
                if category.ID == categoryID {
                        activeCategory = category
                }
        }
        h.render(c, "catalog.html", pageData{
                "Title": "Semua Produk", "Brands": brands, "Total": total, "Page": page, "Pages": pages, "PageList": buildPageList(page, pages),
                "Search": c.Query("q"), "Category": categoryID, "ActiveCategory": activeCategory,
                "Categories": categories,
        })
}

func (h *Handler) category(c *gin.Context) {
        categories, _ := h.repo.ListCategories(true)
        for _, category := range categories {
                if category.Slug == c.Param("slug") {
                        c.Redirect(http.StatusSeeOther, "/products?category="+category.ID)
                        return
                }
        }
        h.errorPage(c, http.StatusNotFound, "Kategori tidak ditemukan.")
}

// productDetail renders the webtopup-style brand page: brand banner + numbered
// checkout steps (data akun, pilih nominal, data kontak, metode pembayaran, ringkasan).
func (h *Handler) productDetail(c *gin.Context) {
        slug := c.Param("slug")
        brand := h.loadBrandDetail(c, slug)
        if brand == nil {
                h.errorPage(c, http.StatusNotFound, "Produk tidak ditemukan.")
                return
        }
        if len(brand.data) == 0 {
                return // already redirected to the brand page
        }
        h.render(c, "product.html", brand.data)
}

type brandDetailData struct {
        data pageData
}

// checkoutMethod is one per-method payment row on the checkout form, with
// the fee-inclusive price ("QRIS — Rp xx.xxx", "DANA — Rp xx.xxx", ...).
type checkoutMethod struct {
        domain.PaymentMethod
        Fee   int64
        Total int64
}

func (h *Handler) checkoutMethodViews(basePrice int64) []checkoutMethod {
        methods, _ := h.repo.ListPaymentMethods(true)
        views := make([]checkoutMethod, 0, len(methods))
        for _, method := range methods {
                fee := method.FeeFor(basePrice)
                views = append(views, checkoutMethod{PaymentMethod: method, Fee: fee, Total: basePrice + fee})
        }
        return views
}

func (h *Handler) loadBrandDetail(c *gin.Context, slug string) *brandDetailData {
        // Resolve brand by brand_slug; fall back to a single product slug.
        items, err := h.repo.FindProductsByBrandSlug(slug)
        if err != nil || len(items) == 0 {
                product, productErr := h.repo.FindProductBySlug(slug)
                if productErr != nil || !product.Visible || product.Status != "active" {
                        if productErr != nil && product.Slug != "" {
                                // a denomination slug: redirect to its brand page
                                if product.BrandSlug != "" {
                                        h.redirect(c, "/products/"+product.BrandSlug)
                                        return &brandDetailData{}
                                }
                        }
                        return nil
                }
                if product.BrandSlug != "" && product.BrandSlug != slug {
                        h.redirect(c, "/products/"+product.BrandSlug)
                        return &brandDetailData{}
                }
                items = []repository.ProductView{*product}
        }
        first := items[0]
        view := toPublicProduct(first)
        fields := parseProductFields(first.RequiredFields)

        // Group denominations by group_name (webtopup-style "Pilih Nominal").
        type groupEntry struct {
                Name     string
                Products []publicProduct
        }
        groups := make([]*groupEntry, 0, 4)
        index := make(map[string]int)
        for _, product := range items {
                name := product.GroupName
                if name == "" {
                        name = "Top Up"
                }
                if position, ok := index[name]; ok {
                        groups[position].Products = append(groups[position].Products, toPublicProduct(product))
                        continue
                }
                index[name] = len(groups)
                groups = append(groups, &groupEntry{Name: name, Products: []publicProduct{toPublicProduct(product)}})
        }

        user := middleware.CurrentUser(c)
        data := pageData{
                "Title":              first.Brand + " — Top Up Murah & Cepat",
                "Product":            view,
                "Groups":             groups,
                "Fields":             fields,
                "IdempotencyKey":     uuid.NewString(),
                "PaymentConfigured":  h.settings.MapValue("payment_configured"),
                "WalletTopupEnabled": h.settings.Bool("wallet_topup_enabled", true),
                "Region":             repository.RegionOfSlug(first.BrandSlug),
                "PayMethods":         h.checkoutMethodViews(first.SellingPrice),
                "ShowWallet":         user != nil && user.Role == domain.RoleAdmin,
        }
        if view.CheckerType != "" {
                data["RegionLabel"] = regionCheckLabel(repository.RegionOfSlug(first.BrandSlug))
        }
        if user != nil && user.IsReseller() && h.settings.Bool("reseller_enabled", true) {
                cut := h.commerce.ResellerDiscount(first.SellingPrice)
                data["ResellerPrice"] = first.SellingPrice - cut
                data["ResellerSavings"] = cut
        }
        if user == nil {
                data["IsGuest"] = true
        } else {
                data["UserEmail"] = user.Email
                data["UserPhone"] = user.Phone
                data["UserName"] = user.Name
                data["UserBalance"], _ = h.repo.WalletBalance(user.ID)
                data["HasPIN"] = user.PINHash != ""
        }
        return &brandDetailData{data: data}
}

// regionCheckLabel humanizes a product region for the account-check button:
// MLBB Filipina only accepts PH accounts, global products accept every
// country, and local products are Indonesian by default.
func regionCheckLabel(region string) string {
        switch strings.ToLower(strings.TrimSpace(region)) {
        case "id":
                return "Indonesia"
        case "ph":
                return "Filipina"
        case "my":
                return "Malaysia"
        case "sg":
                return "Singapura"
        case "th":
                return "Thailand"
        case "vn":
                return "Vietnam"
        case "mm":
                return "Myanmar"
        case "kh":
                return "Kamboja"
        case "br":
                return "Brazil"
        case "ru":
                return "Rusia"
        case "tr":
                return "Turki"
        case "kr":
                return "Korea"
        case "tw":
                return "Taiwan"
        case "us":
                return "Amerika Serikat"
        case "bd":
                return "Bangladesh"
        case "sea":
                return "Asia Tenggara"
        case "eu":
                return "Eropa"
        case "latam":
                return "Amerika Latin"
        case "me":
                return "Timur Tengah"
        case "global":
                return "Semua Negara"
        }
        return "Indonesia"
}

func (h *Handler) apiProducts(c *gin.Context) {
        page := pageNumber(c.Query("page"), 1)
        products, total, err := h.repo.ListProducts(c.Query("q"), c.Query("category"), c.Query("sort"), false, 24, (page-1)*24)
        if err != nil {
                c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal memuat produk"})
                return
        }
        c.JSON(http.StatusOK, gin.H{"data": toPublicProducts(products), "total": total, "page": page})
}

func (h *Handler) apiProduct(c *gin.Context) {
        product, err := h.repo.FindProductBySlug(c.Param("slug"))
        if err != nil || !product.Visible || product.Status != "active" || (!product.UnlimitedStock && product.Stock < 1) {
                c.JSON(http.StatusNotFound, gin.H{"error": "produk tidak ditemukan"})
                return
        }
        c.JSON(http.StatusOK, gin.H{"data": toPublicProduct(*product)})
}

func (h *Handler) apiCategories(c *gin.Context) {
        categories, err := h.repo.ListCategories(true)
        if err != nil {
                c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal memuat kategori"})
                return
        }
        c.JSON(http.StatusOK, gin.H{"data": categories})
}

func (h *Handler) bootstrap(c *gin.Context) {
        settings, err := h.settings.Map()
        if err != nil {
                c.JSON(http.StatusInternalServerError, gin.H{"error": "pengaturan belum dapat dimuat"})
                return
        }
        featured, err := h.repo.FeaturedProducts(8)
        if err != nil {
                c.JSON(http.StatusInternalServerError, gin.H{"error": "produk unggulan belum dapat dimuat"})
                return
        }
        categories, err := h.repo.ListCategories(true)
        if err != nil {
                c.JSON(http.StatusInternalServerError, gin.H{"error": "kategori belum dapat dimuat"})
                return
        }
        c.JSON(http.StatusOK, gin.H{"settings": publicSettings(settings), "featured": toPublicProducts(featured), "categories": categories, "server_time": nowUTC()})
}

func (h *Handler) contact(c *gin.Context) {
        if c.Request.Method == http.MethodPost {
                var input struct {
                        Name      string `form:"name"`
                        Email     string `form:"email"`
                        Message   string `form:"message"`
                        Turnstile string `form:"cf-turnstile-response"`
                }
                _ = c.ShouldBind(&input)
                if strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.Email) == "" || len(strings.TrimSpace(input.Message)) < 10 {
                        h.render(c, "contact.html", pageData{"Title": "Kontak", "Error": "Lengkapi nama, email, dan pesan minimal 10 karakter."})
                        return
                }
                if err := h.verifyTurnstile(c, input.Turnstile, "contact"); err != nil {
                        h.render(c, "contact.html", pageData{"Title": "Kontak", "Error": err.Error()})
                        return
                }
                h.admin.Audit("", "contact.message", "contact", "", "Pesan dari "+input.Name+" <"+input.Email+">", "")
                h.render(c, "contact.html", pageData{"Title": "Kontak", "Success": "Pesan Anda sudah diterima dan tercatat di sistem."})
                return
        }
        h.render(c, "contact.html", pageData{"Title": "Kontak"})
}

func (h *Handler) faq(c *gin.Context) {
        h.render(c, "faq.html", pageData{"Title": "FAQ"})
}

func (h *Handler) legal(c *gin.Context, kind string) {
        title := "Syarat & Ketentuan"
        if kind == "privacy" {
                title = "Kebijakan Privasi"
        }
        h.render(c, "legal.html", pageData{"Title": title, "Kind": kind})
}

func (h *Handler) maintenancePage(c *gin.Context) {
        h.render(c, "maintenance.html", pageData{"Title": "Maintenance", "PageClass": "maintenance-page"})
}

func nowUTC() time.Time {
        return time.Now().UTC()
}

func intQuery(c *gin.Context, key string, fallback int) int {
        value, err := strconv.Atoi(c.Query(key))
        if err != nil {
                return fallback
        }
        return value
}

func parseProductFields(raw string) []map[string]interface{} {
        var fields []map[string]interface{}
        if raw == "" {
                return fields
        }
        _ = json.Unmarshal([]byte(raw), &fields)
        return fields
}

func publicSettings(settings map[string]interface{}) map[string]interface{} {
        keys := []string{
                "store_name", "store_description", "hero_title", "hero_subtitle", "currency", "timezone",
                "contact_email", "contact_whatsapp", "contact_telegram", "social_instagram", "social_discord", "cs_widget_text", "maintenance_mode",
                "registration_enabled", "email_login_enabled", "google_login_enabled", "payment_instructions",
                "brand_primary", "mascot_expression", "mascot_pages", "turnstile_site_key", "google_login_available",
                "payment_configured",
        }
        result := make(map[string]interface{}, len(keys))
        for _, key := range keys {
                if value, ok := settings[key]; ok {
                        result[key] = value
                }
        }
        return result
}


func buildPageList(current, total int) []int {
        if total <= 7 {
                list := make([]int, total)
                for i := range list {
                        list[i] = i + 1
                }
                return list
        }
        list := []int{1}
        from := current - 2
        if from < 2 {
                from = 2
        }
        to := current + 2
        if to > total-1 {
                to = total - 1
        }
        if from > 2 {
                list = append(list, -1)
        }
        for i := from; i <= to; i++ {
                list = append(list, i)
        }
        if to < total-1 {
                list = append(list, -1)
        }
        list = append(list, total)
        return list
}

// categoryIcon renders a clean inline SVG icon (Font-Awesome-style) for a
// category icon key. Categories no longer use emoji — every key maps to a
// hand-drawn SVG so the icons stay crisp on every device.
func categoryIcon(key string) template.HTML {
        var path string
        switch strings.ToLower(strings.TrimSpace(key)) {
        case "game", "games", "topup":
                path = `<path d="M7 6h10a5 5 0 0 1 5 5c0 1.7-1 2.4-2 2.4-1.1 0-1.7-.7-2.1-1.5l-.4-.9h-13l-.4.9C3.7 12.7 3.1 13.4 2 13.4 1 13.4 0 12.7 0 11a5 5 0 0 1 5-5Zm-.5 2.4v1.2H5v1.2h1.5V12h1.2v-1.2H9V9.6H7.7V8.4H6.5Zm10.4.6a.9.9 0 1 0 0 1.8.9.9 0 0 0 0-1.8Zm-2.4 2.4a.9.9 0 1 0 0 1.8.9.9 0 0 0 0-1.8Zm2.4 0a.9.9 0 1 0 0 1.8.9.9 0 0 0 0-1.8Zm4.7-2.4a.9.9 0 1 0 0 1.8.9.9 0 0 0 0-1.8Z" transform="translate(1 5) scale(.92)"/>`
        case "wallet", "e-wallet", "ewallet", "saldo":
                path = `<path d="M20 7H5a2 2 0 0 1 0-4h13v2H5.5a.5.5 0 0 0 0 1H20a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8.2c.6.4 1.3.6 2 .6V9h15v7H5v1h15V9Zm-9 4.5a1.5 1.5 0 1 0 3 0 1.5 1.5 0 0 0-3 0Z"/>`
        case "bolt", "pulsa", "pulsa-pln", "pln", "listrik", "token":
                path = `<path d="M13.5 2 5 13.2h5.2L9.4 22l8.6-11.4h-5.3L13.5 2Z"/>`
        case "ticket", "voucher":
                path = `<path d="M3 8a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2 2 2 0 0 0 0 4 2 2 0 0 0 0 4 2 2 0 0 1-2 2H5a2 2 0 0 1-2-2 2 2 0 0 0 0-4 2 2 0 0 0 0-4Zm10 0h1.5v8H13V8Z"/>`
        case "play", "entertainment", "film", "movie":
                path = `<path d="M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2Zm4.6 4.2v7.6L16 12 9.6 8.2Z"/>`
        case "fire", "popular":
                path = `<path d="M12 2c1 3.4-1.2 4.6-2.5 6C8 9.6 7 11 7 13a5 5 0 0 0 10 0c0-1.2-.4-2.2-1-3-.2 1-.8 1.7-1.5 1.9.6-2.6-.5-6.4-2.5-9.9Zm0 20C7 22 3 18 3 13c0-2.4 1-4.5 2.6-6.1C6.2 5.2 6.6 3 6 1c3 1.2 5 3.6 5.8 6.4.6-.4 1-1 1.2-1.8C14.7 7.8 16 10.2 16 13a5 5 0 0 0 5 5c-1.4 2.4-4.6 4-9 4Z"/>`
        case "reseller":
                path = `<path d="M19.5 4.5 12 12l-1-1 7.5-7.5a3.5 3.5 0 0 0-5 0L6 7l-1.5-1.5L11 4l7.5-1.5L17 10l-1.5-1.5 3.5-3.5a3.54 3.54 0 0 0 .5-.5ZM4.7 14.3a2.5 2.5 0 0 1 3.5 3.5L5 21H2v-3l2.7-3.7Z"/>`
        case "phone", "sms":
                path = `<path d="M7 2h10a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2Zm5 17.5a1 1 0 1 0 0 2 1 1 0 0 0 0-2Z"/>`
        default:
                path = `<path d="M4 5h16l1.5 4H2.5L4 5Zm0 6h16v11H4V11Zm5.5 2v5l5-2.5-5-2.5Z"/>`
        }
        return template.HTML(`<svg class="cat-icon" viewBox="0 0 24 24" aria-hidden="true" fill="currentColor">` + path + `</svg>`)
}
