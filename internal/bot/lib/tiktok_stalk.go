package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// TikTokProfileResult holds public profile information scraped from a TikTok
// @username profile page. Counts are pointers so "0" can be distinguished
// from "unknown". Only public pages are read; the bot never logs in.
type TikTokProfileResult struct {
	Username     string   `json:"username"`
	Nickname     string   `json:"nickname,omitempty"`
	Signature    string   `json:"signature,omitempty"`
	AvatarURL    string   `json:"avatar_url,omitempty"`
	ProfileURL   string   `json:"profile_url,omitempty"`
	Verified     bool     `json:"verified,omitempty"`
	Private      bool     `json:"private,omitempty"`
	Followers    *int64   `json:"followers,omitempty"`
	Following    *int64   `json:"following,omitempty"`
	Likes        *int64   `json:"likes,omitempty"`
	Videos       *int64   `json:"videos,omitempty"`
	LatestVideos []string `json:"latest_videos,omitempty"`
	Source       string   `json:"source,omitempty"`
}

var tiktokUsernameRE = regexp.MustCompile(`(?i)(?:@|tiktok\.com/@)([A-Za-z0-9._]{1,24})`)

// TikTokStalkAccount fetches public profile information for the given TikTok
// username or profile URL. It scrapes the public profile page and the
// __FRONTITY_CONNECT_STATE__ JSON embedded in it.
func TikTokStalkAccount(ctx context.Context, input string) (*TikTokProfileResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	username := normalizeTikTokUsername(input)
	if username == "" {
		return nil, errors.New("username TikTok tidak valid")
	}
	target := "https://www.tiktok.com/@" + username
	body, _, err := tiktokGet(ctx, target, "https://www.tiktok.com/", maxTikTokResponse)
	if err != nil {
		return nil, err
	}
	page := string(body)
	res := &TikTokProfileResult{
		Username:   username,
		ProfileURL: target,
		Source:     "tiktok_profile_html",
	}
	res.Nickname = tiktokMetaContent(page, "og:title")
	res.Signature = tiktokMetaContent(page, "og:description")
	res.AvatarURL = tiktokMetaContent(page, "og:image")

	// Try the embedded JSON state for richer data.
	if state := tiktokStatePattern.FindSubmatch(body); len(state) >= 2 {
		var root any
		if err := json.Unmarshal(state[1], &root); err == nil {
			tiktokFillProfileFromState(res, root)
		}
	}
	// Title often looks like "@username (Nickname) | TikTok" — strip the prefix.
	if res.Nickname != "" {
		res.Nickname = strings.TrimSpace(strings.TrimPrefix(res.Nickname, "@"+username))
		res.Nickname = strings.Trim(res.Nickname, " ()|")
	}
	if res.Username == "" && res.Nickname == "" && res.AvatarURL == "" {
		return nil, fmt.Errorf("profil TikTok @%s tidak dapat diakses (privat / diblokkir / tidak ada)", username)
	}
	return res, nil
}

func normalizeTikTokUsername(input string) string {
	s := strings.TrimSpace(input)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		u, err := url.Parse(s)
		if err != nil {
			return ""
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		for _, p := range parts {
			if strings.HasPrefix(p, "@") {
				s = strings.TrimPrefix(p, "@")
				break
			}
		}
	}
	s = strings.TrimPrefix(s, "@")
	if len(s) < 1 || len(s) > 24 {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_') {
			return ""
		}
	}
	return s
}

// tiktokFillProfileFromState walks the embedded JSON state object looking for
// the user-info map. The exact path varies by page variant, so we recurse.
func tiktokFillProfileFromState(res *TikTokProfileResult, root any) {
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, c := range x {
				walk(c)
				if res.Followers != nil && res.Videos != nil {
					return
				}
			}
		case map[string]any:
			if u := objMap(x["userInfo"]); u != nil {
				tiktokFillUser(res, u)
				return
			}
			if u := objMap(x["user"]); u != nil {
				if _, ok := u["uniqueId"]; ok {
					tiktokFillUser(res, u)
					return
				}
			}
			for _, c := range x {
				walk(c)
				if res.Followers != nil && res.Videos != nil {
					return
				}
			}
		}
	}
	walk(root)
}

func tiktokFillUser(res *TikTokProfileResult, u map[string]any) {
	if v := str(u["uniqueId"]); v != "" {
		res.Username = v
	}
	if v := str(u["nickname"]); v != "" {
		res.Nickname = v
	}
	if v := str(u["signature"]); v != "" {
		res.Signature = v
	}
	if v := firstString(anySlice(u["avatarLarger"])); v == "" {
		if v2 := str(u["avatarLarger"]); v2 != "" {
			res.AvatarURL = v2
		}
	} else {
		res.AvatarURL = v
	}
	if v := str(u["avatarThumb"]); v != "" && res.AvatarURL == "" {
		res.AvatarURL = v
	}
	if v := u["verified"]; v != nil {
		if b, ok := v.(bool); ok {
			res.Verified = b
		}
	}
	if v := u["privateAccount"]; v != nil {
		if b, ok := v.(bool); ok {
			res.Private = b
		}
	}
	res.Followers = optionalInt(u["followerCount"])
	res.Following = optionalInt(u["followingCount"])
	res.Likes = optionalInt(u["heartCount"])
	if res.Likes == nil {
		res.Likes = optionalInt(u["heart"])
	}
	res.Videos = optionalInt(u["videoCount"])
}

func tiktokMetaContent(page, key string) string {
	re := regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["']` + regexp.QuoteMeta(key) + `["'][^>]+content=["']([^"']+)["']`)
	m := re.FindStringSubmatch(page)
	if len(m) > 1 {
		return m[1]
	}
	return ""
}

// TikTokFormatStalk renders a TikTok stalk result as WhatsApp-friendly text.
func TikTokFormatStalk(r *TikTokProfileResult) string {
	if r == nil {
		return "Profil TikTok tidak tersedia."
	}
	var b strings.Builder
	b.WriteString("*TIKTOK STALK*\n")
	if r.Nickname != "" {
		fmt.Fprintf(&b, "Nama: %s\n", r.Nickname)
	}
	fmt.Fprintf(&b, "Username: @%s\n", r.Username)
	if r.Verified {
		b.WriteString("Terverifikasi: ya\n")
	}
	if r.Private {
		b.WriteString("Status: privat\n")
	}
	if r.Signature != "" {
		fmt.Fprintf(&b, "Bio: %s\n", strings.ReplaceAll(r.Signature, "\n", " · "))
	}
	if r.Followers != nil {
		fmt.Fprintf(&b, "Followers: %s\n", formatInstagramCount(*r.Followers))
	}
	if r.Following != nil {
		fmt.Fprintf(&b, "Following: %s\n", formatInstagramCount(*r.Following))
	}
	if r.Likes != nil {
		fmt.Fprintf(&b, "Likes: %s\n", formatInstagramCount(*r.Likes))
	}
	if r.Videos != nil {
		fmt.Fprintf(&b, "Videos: %s\n", formatInstagramCount(*r.Videos))
	}
	if r.AvatarURL != "" {
		fmt.Fprintf(&b, "Avatar: %s\n", r.AvatarURL)
	}
	fmt.Fprintf(&b, "Profil: %s\n", r.ProfileURL)
	fmt.Fprintf(&b, "Sumber: %s", r.Source)
	return b.String()
}
