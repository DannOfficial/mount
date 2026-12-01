package handler

import (
        "encoding/base64"
        "github.com/gin-gonic/gin"
        "github.com/google/uuid"
        "mountstore/internal/middleware"
        "mountstore/internal/service"
        "os"
        "path/filepath"
        "strings"
)

func (h *Handler) adminBannerStudio(c *gin.Context) {
        h.render(c, "admin/banner_studio.html", pageData{
                "Title":     "Banner Studio",
                "PageClass": "admin-page",
                "Success":   successMessage(c.Query("success")),
                "Error":     c.Query("error"),
        })
}
func (h *Handler) adminBannerStudioSave(c *gin.Context) {
        admin := middleware.CurrentUser(c)
        _ = c.Request.ParseForm()
        dataURL := strings.TrimSpace(c.PostForm("image_data"))
        if !strings.HasPrefix(dataURL, "data:image/png;base64,") {
                h.redirect(c, "/admin/banner-studio?error=Gambar+banner+tidak+valid")
                return
        }
        raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, "data:image/png;base64,"))
        if err != nil {
                h.redirect(c, "/admin/banner-studio?error=Gambar+banner+tidak+dapat+dibaca")
                return
        }
        if len(raw) < 8 || string(raw[:8]) != "\x89PNG\r\n\x1a\n" {
                h.redirect(c, "/admin/banner-studio?error=Format+gambar+harus+PNG+dari+canvas")
                return
        }
        // Batas 8MB supaya banner 1080x1080 / 1600x600 hasil canvas tidak ditolak.
        if len(raw) > bannerMaxBytes {
                h.redirect(c, "/admin/banner-studio?error=Ukuran+banner+maksimal+8MB")
                return
        }
        link := strings.TrimSpace(c.PostForm("link"))
        if link != "" && !validHTTPSURL(link) && !strings.HasPrefix(link, "/") {
                h.redirect(c, "/admin/banner-studio?error=Link+harus+http(s)+atau+path+internal")
                return
        }
        // Simpan sebagai file /media/banners (bukan data URL di database) agar
        // beranda tetap ringan dan banner pasti tampil.
        dir := filepath.Join(uploadsRoot(), "banners")
        if err := os.MkdirAll(dir, 0o755); err != nil {
                h.redirect(c, "/admin/banner-studio?error="+sanitizeURLMessage(err.Error()))
                return
        }
        imageURL := "/media/banners/" + uuid.NewString() + ".png"
        if err := os.WriteFile(filepath.Join(uploadsRoot(), "banners", filepath.Base(imageURL)), raw, 0o644); err != nil {
                h.redirect(c, "/admin/banner-studio?error="+sanitizeURLMessage(err.Error()))
                return
        }
        position := strings.TrimSpace(c.PostForm("position"))
        if position != "home" && position != "all" {
                position = "home"
        }
        _, err = h.admin.SaveBanner("", service.BannerInput{
                Title:       strings.TrimSpace(c.PostForm("title")),
                ImageURL:    imageURL,
                Link:        link,
                ProductSlug: strings.TrimSpace(c.PostForm("product_slug")),
                Position:    position,
                Placement:   formInt(c, "placement", 0),
                Active:      true,
        })
        if err != nil {
                h.redirect(c, "/admin/banner-studio?error="+sanitizeURLMessage(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "banner.studio", "banner", "", "banner PNG disimpan sebagai file media", middleware.ClientIP(c))
        h.redirect(c, "/admin/banner-studio?success=Banner+berhasil+dibuat+dan+langsung+aktif+di+beranda")
}
