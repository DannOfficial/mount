package handler

import (
        "context"
        "fmt"
        "net/http"
        "regexp"
        "strings"
        "time"

        "github.com/gin-gonic/gin"

        "mountstore/internal/middleware"
        "mountstore/internal/stalker"
        "mountstore/internal/supplier/digiflazz"
)

type checkerGameChoice struct {
        Type    string
        Label   string
        Hint    string
        Icon    string
        Fields  []checkerField
}

type checkerField struct {
        Name        string
        Label       string
        Placeholder string
        Pattern     string
        InputMode   string
}

var checkerGames = []checkerGameChoice{
        {
                Type: "ml", Label: "Mobile Legends", Hint: "Masukkan User ID dan Zone ID. Contoh: 12345678 (1234).",
                Icon: "/static/images/games/mobile-legends.jpg",
                Fields: []checkerField{
                        {Name: "user_id", Label: "User ID", Placeholder: "12345678", Pattern: "[0-9]{3,20}", InputMode: "numeric"},
                        {Name: "zone_id", Label: "Zone ID", Placeholder: "1234", Pattern: "[0-9]{1,6}", InputMode: "numeric"},
                },
        },
        {
                Type: "ff", Label: "Free Fire", Hint: "Masukkan User ID. Contoh: 123456789.",
                Icon: "/static/images/games/free-fire.png",
                Fields: []checkerField{
                        {Name: "user_id", Label: "User ID", Placeholder: "123456789", Pattern: "[0-9]{3,20}", InputMode: "numeric"},
                },
        },
        {
                Type: "roblox", Label: "Roblox", Hint: "Masukkan username Roblox kamu.",
                Icon: "/static/images/games/roblox.jpg",
                Fields: []checkerField{
                        {Name: "username", Label: "Username", Placeholder: "username kamu", Pattern: "[A-Za-z0-9_]{3,20}", InputMode: "text"},
                },
        },
        {
                Type: "genshin", Label: "Genshin Impact", Hint: "Masukkan UID server Asia/amerika (9 digit).",
                Icon: "/static/images/games/genshin-impact.png",
                Fields: []checkerField{
                        {Name: "user_id", Label: "UID", Placeholder: "812345678", Pattern: "[0-9]{9}", InputMode: "numeric"},
                },
        },
        {
                Type: "hok", Label: "Honor of Kings", Hint: "Masukkan User ID Honor of Kings.",
                Icon: "/static/images/games/honor-of-kings.jpg",
                Fields: []checkerField{
                        {Name: "user_id", Label: "User ID", Placeholder: "1234567890", Pattern: "[0-9]{4,20}", InputMode: "numeric"},
                },
        },
        {
                Type: "valorant", Label: "Valorant", Hint: "Masukkan Riot ID (nama#tag).",
                Icon: "/static/images/games/valorant.jpg",
                Fields: []checkerField{
                        {Name: "username", Label: "Riot ID", Placeholder: "player#1234", Pattern: "[A-Za-z0-9#_]{3,40}", InputMode: "text"},
                },
        },
}

var checkerPPOB = []checkerGameChoice{
        {
                Type: "pln", Label: "Token / Tagihan PLN", Hint: "Nomor pelanggan atau ID meter 10-13 digit.",
                Icon: "/static/images/payments/pln.png",
                Fields: []checkerField{
                        {Name: "customer_no", Label: "Nomor Pelanggan / ID Meter", Placeholder: "12345678901", Pattern: "[0-9]{10,13}", InputMode: "numeric"},
                },
        },
        {
                Type: "ewallet", Label: "E-Wallet (DANA/GoPay/OVO/ShopeePay)", Hint: "Masukkan nomor HP terdaftar e-wallet untuk validasi operator.",
                Icon: "/static/images/payments/dana.svg",
                Fields: []checkerField{
                        {Name: "phone", Label: "Nomor HP", Placeholder: "08123456789", Pattern: "[0-9+]{9,15}", InputMode: "numeric"},
                },
        },
}

func findCheckerGame(kind string) *checkerGameChoice {
        for i := range checkerGames {
                if checkerGames[i].Type == kind {
                        return &checkerGames[i]
                }
        }
        for i := range checkerPPOB {
                if checkerPPOB[i].Type == kind {
                        return &checkerPPOB[i]
                }
        }
        return &checkerGames[0]
}

func (h *Handler) checkUsernamePage(c *gin.Context) {
        selected := findCheckerGame(c.DefaultQuery("type", "ml"))
        _ = middleware.CurrentUser(c)
        h.render(c, "check_username.html", pageData{
                "Title": "Cek Username Game & PPOB", "CheckerGames": checkerGames, "CheckerPPOB": checkerPPOB, "Selected": selected,
        })
}

func (h *Handler) apiCheckUsername(c *gin.Context) {
        var input struct {
                Type     string `json:"type" form:"type"`
                UserID   string `json:"user_id" form:"user_id"`
                ZoneID   string `json:"zone_id" form:"zone_id"`
                Username string `json:"username" form:"username"`
                Phone    string `json:"phone" form:"phone"`
                Customer string `json:"customer_no" form:"customer_no"`
                Region   string `json:"region" form:"region"`
        }
        if err := c.ShouldBindJSON(&input); err != nil {
                if err := c.ShouldBind(&input); err != nil {
                        c.JSON(http.StatusBadRequest, gin.H{"error": "data permintaan tidak valid"})
                        return
                }
        }
        input.UserID = strings.TrimSpace(input.UserID)
        input.ZoneID = strings.TrimSpace(input.ZoneID)
        input.Username = strings.TrimSpace(input.Username)
        input.Phone = strings.TrimSpace(input.Phone)
        input.Customer = strings.TrimSpace(input.Customer)
        input.Region = strings.TrimSpace(strings.ToLower(input.Region))
        ctx, cancel := context.WithTimeout(c.Request.Context(), 40*time.Second)
        defer cancel()
        switch input.Type {
        case "ml":
                if input.UserID == "" || input.ZoneID == "" {
                        c.JSON(http.StatusBadRequest, gin.H{"error": "User ID dan Zone ID wajib diisi."})
                        return
                }
                result := stalker.ScrapeStalkML(ctx, input.UserID, input.ZoneID)
                if result.Account != nil && result.Status != "failed" {
                        rule := regionRuleFor(input.Region)
                        if warning, err := accountCountryCheck(rule, result.Account.Country, result.Account.CountryCode); err != nil {
                                c.JSON(http.StatusUnprocessableEntity, gin.H{
                                        "status": "region_mismatch", "error": err.Error(),
                                        "data": gin.H{
                                                "country": result.Account.Country, "country_code": result.Account.CountryCode,
                                                "nickname": result.Account.Nickname,
                                        },
                                })
                                return
                        } else if warning != "" {
                                result.Errors = append(result.Errors, warning)
                        }
                        c.JSON(http.StatusOK, gin.H{
                                "status": result.Status, "game": result.Game,
                                "data": gin.H{
                                        "id": result.Account.ID, "zone": result.Account.Zone,
                                        "nickname": result.Account.Nickname, "country": result.Account.Country,
                                        "country_code": result.Account.CountryCode, "verified": result.Account.Verified,
                                        "region": rule.label,
                                },
                                "warnings": result.Errors,
                        })
                        return
                }
                messages := result.Errors
                if len(messages) == 0 {
                        messages = []string{"akun tidak ditemukan"}
                }
                c.JSON(http.StatusNotFound, gin.H{"status": "failed", "error": strings.Join(messages, " | ")})
        case "ff":
                target := input.UserID
                if target == "" {
                        target = input.Username
                }
                if target == "" {
                        c.JSON(http.StatusBadRequest, gin.H{"error": "User ID wajib diisi."})
                        return
                }
                result := stalker.ScrapeFFStalk(ctx, target)
                if result.Status == "success" || result.Status == "partial" {
                        basic := result.Data.AccountInfo
                        if warning, err := ffAccountRegionCheck(input.Region, basic.Region); err != nil {
                                c.JSON(http.StatusUnprocessableEntity, gin.H{
                                        "status": "region_mismatch", "error": err.Error(),
                                        "data": gin.H{"region": basic.Region, "nickname": basic.Nickname},
                                })
                                return
                        } else if warning != "" {
                                result.Meta.Warnings = append(result.Meta.Warnings, warning)
                        }
                        c.JSON(http.StatusOK, gin.H{
                                "status": result.Status,
                                "data": gin.H{
                                        "id":        basic.AccountID,
                                        "nickname":  basic.Nickname,
                                        "region":    basic.Region,
                                        "level":     basic.Level,
                                        "rank":      stalker.FFRankName(basic.Rank),
                                        "source":    basic.Source,
                                        "verified":  true,
                                },
                                "warnings": result.Meta.Warnings,
                        })
                        return
                }
                c.JSON(http.StatusNotFound, gin.H{"status": "failed", "error": result.Message})
        case "roblox":
                if input.Username == "" {
                        c.JSON(http.StatusBadRequest, gin.H{"error": "Username wajib diisi."})
                        return
                }
                profile, err := stalker.RobloxCheckUsername(ctx, input.Username)
                if err != nil {
                        c.JSON(http.StatusNotFound, gin.H{"status": "failed", "error": err.Error()})
                        return
                }
                c.JSON(http.StatusOK, gin.H{
                        "status": "success",
                        "data": gin.H{
                                "id":       profile.UserID,
                                "nickname": profile.Username,
                                "verified": true,
                                "source":   "roblox.com/users",
                        },
                })
        case "genshin", "hok":
                if input.UserID == "" {
                        c.JSON(http.StatusBadRequest, gin.H{"error": "User ID / UID wajib diisi."})
                        return
                }
                gamePath := "genshin-impact"
                if input.Type == "hok" {
                        gamePath = "honor-of-kings"
                }
                if input.Type == "genshin" && len(input.UserID) > 0 {
                        if prefix := genshinRegionUIDPrefix(input.Region); prefix != "" && !strings.HasPrefix(input.UserID, prefix) {
                                c.JSON(http.StatusUnprocessableEntity, gin.H{
                                        "status": "region_mismatch",
                                        "error": fmt.Sprintf("UID diawali %s adalah server %s, tidak cocok untuk produk region ini. Pilih produk region yang sesuai.",
                                                input.UserID[:1], genshinUIDServerName(input.UserID[:1])),
                                })
                                return
                        }
                }
                adapter, ok := h.digiflazzAdapter()
                if !ok {
                        c.JSON(http.StatusServiceUnavailable, gin.H{"status": "failed", "error": "supplier checker belum terpasang"})
                        return
                }
                nickname, err := adapter.GameFeatureNickname(ctx, gamePath, input.UserID)
                if err != nil {
                        c.JSON(http.StatusNotFound, gin.H{"status": "failed", "error": sanitizeURLMessage(fmt.Sprintf("%v", err))})
                        return
                }
                c.JSON(http.StatusOK, gin.H{
                        "status": "success",
                        "data": gin.H{
                                "id":       input.UserID,
                                "nickname": nickname,
                                "game":     input.Type,
                                "verified": true,
                                "source":   "api.digiflazz.com/v1/game-features",
                        },
                })
        case "valorant":
                if !riotIDPattern.MatchString(input.Username) {
                        c.JSON(http.StatusBadRequest, gin.H{"status": "failed", "error": "Format Riot ID: nama#tag. Contoh: player#1234"})
                        return
                }
                c.JSON(http.StatusOK, gin.H{
                        "status": "success",
                        "data": gin.H{
                                "riot_id":  input.Username,
                                "nickname": strings.SplitN(input.Username, "#", 2)[0],
                                "region":   "ap",
                                "verified": false,
                                "source":   "format-valid",
                        },
                })
        case "pln":
                if input.Customer == "" {
                        c.JSON(http.StatusBadRequest, gin.H{"status": "failed", "error": "Nomor pelanggan wajib diisi."})
                        return
                }
                adapter, ok := h.digiflazzAdapter()
                if !ok {
                        c.JSON(http.StatusServiceUnavailable, gin.H{"status": "failed", "error": "supplier PPOB belum terpasang"})
                        return
                }
                inquiry, err := adapter.PPOBInquiry(ctx, "pln", input.Customer)
                if err != nil {
                        c.JSON(http.StatusNotFound, gin.H{"status": "failed", "error": sanitizeURLMessage(fmt.Sprintf("%v", err))})
                        return
                }
                c.JSON(http.StatusOK, gin.H{
                        "status": "success",
                        "data": gin.H{
                                "customer_no":   input.Customer,
                                "customer_name": inquiry.Data.CustomerName,
                                "denom":         inquiry.Data.Denom,
                                "segment":       "PLN pascabayar",
                                "verified":      true,
                                "source":        "api.digiflazz.com/v1/inqury-pasca",
                        },
                })
        case "ewallet":
                if input.Phone == "" {
                        c.JSON(http.StatusBadRequest, gin.H{"status": "failed", "error": "Nomor HP wajib diisi."})
                        return
                }
                if !phonePattern.MatchString(input.Phone) {
                        c.JSON(http.StatusBadRequest, gin.H{"status": "failed", "error": "Format nomor HP Indonesia tidak valid (contoh: 08123456789)."})
                        return
                }
                carrier := carrierFor(input.Phone)
                if carrier == "" {
                        c.JSON(http.StatusNotFound, gin.H{"status": "failed", "error": "Prefix nomor tidak dikenali sebagai operator Indonesia."})
                        return
                }
                c.JSON(http.StatusOK, gin.H{
                        "status": "success",
                        "data": gin.H{
                                "phone":    input.Phone,
                                "carrier":  carrier,
                                "verified": false,
                                "source":   "validasi operator",
                        },
                })
        default:
                c.JSON(http.StatusBadRequest, gin.H{"error": "tipe checker tidak dikenal"})
        }
}

func (h *Handler) digiflazzAdapter() (*digiflazz.Digiflazz, bool) {
        adapter, ok := h.suppliers["digiflazz"]
        if !ok {
                return nil, false
        }
        concrete, ok := adapter.(*digiflazz.Digiflazz)
        return concrete, ok
}

var phoneCarrierPrefixes = []struct {
        rangeStart string
        carrier    string
}{
        {"0811", "Telkomsel"}, {"0812", "Telkomsel"}, {"0813", "Telkomsel"}, {"0821", "Telkomsel"}, {"0822", "Telkomsel"}, {"0852", "Telkomsel"}, {"0853", "Telkomsel"},
        {"0814", "Indosat"}, {"0815", "Indosat"}, {"0816", "Indosat"}, {"0855", "Indosat"}, {"0856", "Indosat"}, {"0857", "Indosat"}, {"0858", "Indosat"},
        {"0817", "XL"}, {"0818", "XL"}, {"0819", "XL"}, {"0859", "XL"}, {"0877", "XL"}, {"0878", "XL"},
        {"0895", "Tri"}, {"0896", "Tri"}, {"0897", "Tri"}, {"0898", "Tri"}, {"0899", "Tri"},
        {"0838", "Axis"}, {"0831", "Axis"}, {"0832", "Axis"}, {"0833", "Axis"},
        {"0881", "Smartfren"}, {"0882", "Smartfren"}, {"0884", "Smartfren"}, {"0885", "Smartfren"}, {"0886", "Smartfren"}, {"0887", "Smartfren"}, {"0888", "Smartfren"}, {"0889", "Smartfren"},
}

// regionRule describes which countries a product region accepts when
// verifying a game account. codes==nil means every country (global).
type regionRule struct {
        label string
        codes []string
}

var regionCountryRules = map[string]regionRule{
        "id":    {label: "Indonesia", codes: []string{"ID"}},
        "ph":    {label: "Filipina", codes: []string{"PH"}},
        "my":    {label: "Malaysia", codes: []string{"MY"}},
        "sg":    {label: "Singapura", codes: []string{"SG"}},
        "th":    {label: "Thailand", codes: []string{"TH"}},
        "vn":    {label: "Vietnam", codes: []string{"VN"}},
        "mm":    {label: "Myanmar", codes: []string{"MM"}},
        "kh":    {label: "Kamboja", codes: []string{"KH"}},
        "br":    {label: "Brazil", codes: []string{"BR"}},
        "ru":    {label: "Rusia", codes: []string{"RU"}},
        "tr":    {label: "Turki", codes: []string{"TR"}},
        "kr":    {label: "Korea", codes: []string{"KR"}},
        "tw":    {label: "Taiwan", codes: []string{"TW"}},
        "us":    {label: "Amerika Serikat", codes: []string{"US"}},
        "bd":    {label: "Bangladesh", codes: []string{"BD"}},
        "sea":   {label: "Asia Tenggara", codes: []string{"ID", "PH", "MY", "SG", "TH", "VN", "KH", "MM", "BN", "TL", "LA"}},
        "eu":    {label: "Eropa", codes: []string{"GB", "DE", "FR", "ES", "IT", "NL", "PL", "PT", "SE", "DK", "NO", "FI", "IE", "AT", "BE", "CH", "CZ", "GR", "HU", "RO"}},
        "latam": {label: "Amerika Latin", codes: []string{"BR", "AR", "MX", "CL", "CO", "PE", "UY", "PY", "BO", "EC"}},
        "me":    {label: "Timur Tengah", codes: []string{"AE", "SA", "QA", "KW", "OM", "BH", "JO", "LB", "IQ", "EG"}},
}

// regionRuleFor maps a product region flag (from RegionOfSlug: "id", "ph",
// "global", ...) to its country rule. Unknown and global regions accept all
// countries; the Indonesian default (empty region) checks Indonesian accounts.
func regionRuleFor(region string) regionRule {
        key := strings.ToLower(strings.TrimSpace(region))
        if key == "" {
                return regionCountryRules["id"]
        }
        if rule, ok := regionCountryRules[key]; ok {
                return rule
        }
        return regionRule{label: "Semua Negara"}
}

// accountCountryCheck validates the looked-up account country against the
// product region rule. It returns an error when the account clearly belongs
// to another country, and a warning when the country could not be detected.
func accountCountryCheck(rule regionRule, countryName, countryCode string) (warning string, err error) {
        if rule.codes == nil {
                return "", nil // global product: semua negara diterima
        }
        code := strings.ToUpper(strings.TrimSpace(countryCode))
        if code == "" {
                return "Negara akun tidak dapat diverifikasi — pastikan ID sesuai region produk.", nil
        }
        for _, allowed := range rule.codes {
                if code == allowed {
                        return "", nil
                }
        }
        name := strings.TrimSpace(countryName)
        if name == "" {
                name = code
        }
        return "", fmt.Errorf("akun terdeteksi dari negara %s — produk ini hanya untuk akun %s. Pilih produk region yang sesuai.", name, rule.label)
}

// ffRegionCodes maps the product region flag to Free Fire server region codes
// returned by the FF stalker (Garena region strings like "ID", "SG", "EU").
var ffRegionCodes = map[string][]string{
        "id": {"ID"}, "bd": {"BD"}, "tw": {"TW"}, "br": {"BR"}, "eu": {"EU", "CIS"},
        "sg": {"SG"}, "my": {"MY", "SG"}, "ph": {"PH", "SG"}, "th": {"TH"}, "vn": {"VN"},
        "me": {"ME", "MENA"}, "latam": {"SAC", "LATAM", "NA"}, "ru": {"RU", "CIS"},
}

// ffAccountRegionCheck validates the FF account server region against the
// product region. Only regions with a confident Free Fire code mapping are
// enforced; the rest fall back to a warning so legitimate buyers are never
// blocked.
func ffAccountRegionCheck(region, accountRegion string) (warning string, err error) {
        key := strings.ToLower(strings.TrimSpace(region))
        if key == "" {
                key = "id"
        }
        allowed, ok := ffRegionCodes[key]
        if !ok {
                return "", nil // global / unknown region: semua server diterima
        }
        code := strings.ToUpper(strings.TrimSpace(accountRegion))
        if code == "" {
                return "Region akun tidak dapat diverifikasi — pastikan ID sesuai region produk.", nil
        }
        for _, item := range allowed {
                if code == item {
                        return "", nil
                }
        }
        return "", fmt.Errorf("akun terdeteksi region %s — produk ini hanya untuk akun region %s. Pilih produk region yang sesuai.", code, strings.ToUpper(key))
}

// genshinRegionUIDPrefix maps a product region to the required first digit
// of a Genshin Impact UID (server identifier): 6=America, 7=Europe, 8=Asia,
// 9=TW/HK/MO.
func genshinRegionUIDPrefix(region string) string {
        switch strings.ToLower(strings.TrimSpace(region)) {
        case "", "id", "ph", "my", "sg", "th", "vn", "kh", "mm", "sea":
                return "8"
        case "eu":
                return "7"
        case "us":
                return "6"
        case "tw":
                return "9"
        }
        return ""
}

// genshinUIDServerName names the Genshin server behind a UID first digit.
func genshinUIDServerName(firstDigit string) string {
        switch firstDigit {
        case "6":
                return "America"
        case "7":
                return "Europe"
        case "8":
                return "Asia"
        case "9":
                return "TW/HK/MO"
        }
        return "tidak dikenal"
}

func carrierFor(phone string) string {
        if len(phone) < 4 {
                return ""
        }
        for _, entry := range phoneCarrierPrefixes {
                if strings.HasPrefix(phone, entry.rangeStart) {
                        return entry.carrier
                }
        }
        return ""
}

var riotIDPattern = regexp.MustCompile(`^[A-Za-z0-9_]{2,24}#[A-Za-z0-9_]{1,10}$`)
var phonePattern = regexp.MustCompile(`^(\+62|62|0)8[0-9]{7,13}$`)
