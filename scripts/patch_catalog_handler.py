#!/usr/bin/env python3
"""Patch handler/catalog.go: home pagination + brand region flag."""
path = '/home/z/my-project/mount-store/internal/handler/catalog.go'
src = open(path).read()

old_home = '''func (h *Handler) home(c *gin.Context) {
        categories, _ := h.repo.ListCategories(true)
        categoryIDs := make(map[string]string, len(categories))
        for _, category := range categories {
                categoryIDs[category.Slug] = category.ID
        }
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

        type categoryTile struct {
                Name string
                Slug string
                Icon string
                Link string
        }
        tiles := make([]categoryTile, 0, len(categories))
        for _, category := range categories {
                if category.Slug == "wallet" || category.Slug == "reseller" {
                        continue
                }
                link := "/products?category=" + category.ID
                if category.Slug != "" {
                        link = "/products?category=" + category.ID
                }
                tiles = append(tiles, categoryTile{Name: category.Name, Slug: category.Slug, Icon: category.Icon, Link: link})
        }
        h.render(c, "home.html", pageData{
                "Title":         h.settings.String("store_name", "MOUNT STORE") + " — Top Up Game Termurah",
                "Featured":      featured,
                "Popular":       popular,
                "Banners":       banners,
                "CategoryTiles": tiles,
                "Stats":         stats,
        })
}'''

new_home = '''func (h *Handler) home(c *gin.Context) {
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
}'''
assert old_home in src, "home func not found"
src = src.replace(old_home, new_home)

old_data = '''        data := pageData{
                "Title":              first.Brand + " — Top Up Murah & Cepat",
                "Product":            view,
                "Groups":             groups,
                "Fields":             fields,
                "IdempotencyKey":     uuid.NewString(),
                "PaymentConfigured":  h.settings.MapValue("payment_configured"),
                "WalletTopupEnabled": h.settings.Bool("wallet_topup_enabled", true),
        }'''
new_data = '''        data := pageData{
                "Title":              first.Brand + " — Top Up Murah & Cepat",
                "Product":            view,
                "Groups":             groups,
                "Fields":             fields,
                "IdempotencyKey":     uuid.NewString(),
                "PaymentConfigured":  h.settings.MapValue("payment_configured"),
                "WalletTopupEnabled": h.settings.Bool("wallet_topup_enabled", true),
                "Region":             repository.RegionOfSlug(first.BrandSlug),
        }'''
assert old_data in src, "brand data not found"
src = src.replace(old_data, new_data)

open(path, 'w').write(src)
print("patched catalog.go handler")
