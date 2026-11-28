package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// InstagramProfileResult holds public profile information for an Instagram
// account, scraped from the public profile page + the web_profile_info JSON
// endpoint. Counts are pointers so a "0" can be distinguished from "unknown".
type InstagramProfileResult struct {
	Username      string   `json:"username"`
	FullName      string   `json:"full_name,omitempty"`
	Biography     string   `json:"biography,omitempty"`
	ExternalURL   string   `json:"external_url,omitempty"`
	ProfilePicURL string   `json:"profile_pic_url,omitempty"`
	IsPrivate     bool     `json:"is_private,omitempty"`
	IsVerified    bool     `json:"is_verified,omitempty"`
	Followers     *int64   `json:"followers,omitempty"`
	Following     *int64   `json:"following,omitempty"`
	Posts         *int64   `json:"posts,omitempty"`
	LatestPosts   []string `json:"latest_posts,omitempty"`
	Source        string   `json:"source,omitempty"`
}

// instagramStalkUsernameRE accepts a username, "@username" or full URL.
var instagramStalkUsernameRE = regexp.MustCompile(`(?i)(?:@|instagram\.com/)([A-Za-z0-9._]{1,30})`)

// InstagramStalkAccount fetches public profile information for the given
// Instagram username or profile URL. It never logs in and only reads public
// pages. The web_profile_info JSON endpoint is attempted first (richer data);
// the HTML profile page is the fallback.
func InstagramStalkAccount(ctx context.Context, input string) (*InstagramProfileResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	username := normalizeInstagramUsername(input)
	if username == "" {
		return nil, errors.New("username Instagram tidak valid")
	}

	if r, err := instagramStalkWebProfileInfo(ctx, username); err == nil && r != nil && r.Username != "" {
		return r, nil
	}

	if r, err := instagramStalkHTML(ctx, username); err == nil && r != nil && r.Username != "" {
		r.Source = "instagram_public_html"
		return r, nil
	}
	return nil, fmt.Errorf("profil Instagram @%s tidak dapat diakses (privat / dibatasi / tidak ada)", username)
}

func normalizeInstagramUsername(input string) string {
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
		if len(parts) > 0 {
			s = parts[0]
		}
	}
	s = strings.TrimPrefix(s, "@")
	if len(s) < 1 || len(s) > 30 {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_') {
			return ""
		}
	}
	return s
}

func instagramStalkWebProfileInfo(ctx context.Context, username string) (*InstagramProfileResult, error) {
	target := "https://www.instagram.com/api/v1/users/web_profile_info/?username=" + url.QueryEscape(username)
	resp, err := instagramFetch(ctx, target, "instagram_web_profile_info", instagramJSONLimit)
	if err != nil || resp == nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(resp.body, &root); err != nil {
		return nil, err
	}
	data, _ := root["data"].(map[string]any)
	user, _ := data["user"].(map[string]any)
	if user == nil {
		user = root
	}
	res := &InstagramProfileResult{Source: "instagram_web_profile_info"}
	res.Username = instagramJSONText(user["username"])
	if res.Username == "" {
		res.Username = username
	}
	res.FullName = instagramJSONText(user["full_name"])
	res.Biography = instagramJSONText(user["biography"])
	res.ExternalURL = instagramJSONText(user["external_url"])
	res.ProfilePicURL = firstNonEmpty(
		instagramJSONText(user["profile_pic_url_hd"]),
		instagramJSONText(user["profile_pic_url"]),
	)
	res.IsPrivate = instagramBool(user["is_private"])
	res.IsVerified = instagramBool(user["is_verified"])
	res.Followers = firstInstagramInt(user, "edge_followed_by", "edge_followed_by_count", "follower_count")
	res.Following = firstInstagramInt(user, "edge_follow", "edge_follow_count", "following_count")
	res.Posts = firstInstagramInt(user, "edge_owner_to_timeline_media", "edge_owner_to_timeline_media_count", "media_count")
	res.LatestPosts = instagramLatestPosts(user, 12)
	return res, nil
}

func instagramStalkHTML(ctx context.Context, username string) (*InstagramProfileResult, error) {
	target := "https://www.instagram.com/" + username + "/"
	resp, err := instagramFetch(ctx, target, "instagram_profile_html", instagramPageLimit)
	if err != nil || resp == nil {
		return nil, err
	}
	page := string(resp.body)
	res := &InstagramProfileResult{Username: username}
	res.FullName = instagramStalkMetaContent(page, "og:title")
	res.Biography = instagramStalkMetaContent(page, "og:description")
	res.ProfilePicURL = instagramStalkMetaContent(page, "og:image")
	if obj := instagramStalkExtractJSONObject(page); obj != "" {
		var raw map[string]any
		if err := json.Unmarshal([]byte(obj), &raw); err == nil {
			if entry, ok := raw["entry_data"].(map[string]any); ok {
				if arr, ok := entry["ProfilePage"].([]any); ok && len(arr) > 0 {
					if pm, ok := arr[0].(map[string]any); ok {
						if g, ok := pm["graphql"].(map[string]any); ok {
							if u, ok := g["user"].(map[string]any); ok {
								if res.Username == "" {
									res.Username = instagramJSONText(u["username"])
								}
								if res.FullName == "" {
									res.FullName = instagramJSONText(u["full_name"])
								}
								if res.Biography == "" {
									res.Biography = instagramJSONText(u["biography"])
								}
								if res.ProfilePicURL == "" {
									res.ProfilePicURL = firstNonEmpty(instagramJSONText(u["profile_pic_url_hd"]), instagramJSONText(u["profile_pic_url"]))
								}
								res.IsPrivate = instagramBool(u["is_private"])
								res.IsVerified = instagramBool(u["is_verified"])
								res.Followers = firstInstagramInt(u, "edge_followed_by")
								res.Following = firstInstagramInt(u, "edge_follow")
								res.Posts = firstInstagramInt(u, "edge_owner_to_timeline_media")
								res.ExternalURL = instagramJSONText(u["external_url"])
								res.LatestPosts = instagramLatestPosts(u, 12)
							}
						}
					}
				}
			}
		}
	}
	return res, nil
}

func instagramBool(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	if s, ok := v.(string); ok {
		return strings.EqualFold(s, "true") || s == "1"
	}
	return false
}

func instagramLatestPosts(user map[string]any, limit int) []string {
	if limit <= 0 {
		limit = 12
	}
	timeline, _ := user["edge_owner_to_timeline_media"].(map[string]any)
	if timeline == nil {
		timeline, _ = user["edge_web_feed_timeline"].(map[string]any)
	}
	if timeline == nil {
		return nil
	}
	out := []string{}
	if edges, ok := timeline["edges"].([]any); ok {
		for _, e := range edges {
			if em, ok := e.(map[string]any); ok {
				if node, ok := em["node"].(map[string]any); ok {
					sc := instagramJSONText(node["shortcode"])
					if sc == "" {
						if id := instagramJSONText(node["id"]); id != "" {
							sc = id
						}
					}
					if sc != "" {
						out = append(out, sc)
						if len(out) >= limit {
							break
						}
					}
				}
			}
		}
	}
	return out
}

func instagramStalkMetaContent(page, key string) string {
	re := regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["']` + regexp.QuoteMeta(key) + `["'][^>]+content=["']([^"']+)["']`)
	m := re.FindStringSubmatch(page)
	if len(m) > 1 {
		return m[1]
	}
	return ""
}

func instagramStalkExtractJSONObject(page string) string {
	marker := "window._sharedData = "
	i := strings.Index(page, marker)
	if i < 0 {
		return ""
	}
	start := i + len(marker)
	for start < len(page) && (page[start] == ' ' || page[start] == '\n' || page[start] == '\r' || page[start] == '\t') {
		start++
	}
	if start >= len(page) || page[start] != '{' {
		return ""
	}
	depth, inString, escaped := 0, false, false
	for j := start; j < len(page); j++ {
		c := page[j]
		if inString {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			continue
		}
		if c == '{' {
			depth++
		}
		if c == '}' {
			depth--
			if depth == 0 {
				return page[start : j+1]
			}
		}
	}
	return ""
}

// InstagramFormatStalk renders a stalk result as WhatsApp-friendly text.
func InstagramFormatStalk(r *InstagramProfileResult) string {
	if r == nil {
		return "Profil Instagram tidak tersedia."
	}
	var b strings.Builder
	b.WriteString("*INSTAGRAM STALK*\n")
	if r.FullName != "" {
		fmt.Fprintf(&b, "Nama: %s\n", r.FullName)
	}
	fmt.Fprintf(&b, "Username: @%s\n", r.Username)
	if r.IsVerified {
		b.WriteString("Terverifikasi: ya\n")
	}
	if r.IsPrivate {
		b.WriteString("Status: privat\n")
	}
	if r.Biography != "" {
		fmt.Fprintf(&b, "Bio: %s\n", strings.ReplaceAll(r.Biography, "\n", " · "))
	}
	if r.ExternalURL != "" {
		fmt.Fprintf(&b, "Link: %s\n", r.ExternalURL)
	}
	if r.Followers != nil {
		fmt.Fprintf(&b, "Followers: %s\n", formatInstagramCount(*r.Followers))
	}
	if r.Following != nil {
		fmt.Fprintf(&b, "Following: %s\n", formatInstagramCount(*r.Following))
	}
	if r.Posts != nil {
		fmt.Fprintf(&b, "Posts: %s\n", formatInstagramCount(*r.Posts))
	}
	if r.ProfilePicURL != "" {
		fmt.Fprintf(&b, "Foto: %s\n", r.ProfilePicURL)
	}
	if len(r.LatestPosts) > 0 {
		fmt.Fprintf(&b, "Post terbaru (%d):\n", len(r.LatestPosts))
		for i, sc := range r.LatestPosts {
			fmt.Fprintf(&b, "%d. https://instagram.com/p/%s\n", i+1, sc)
		}
	}
	fmt.Fprintf(&b, "Sumber: %s", r.Source)
	return b.String()
}

func formatInstagramCount(n int64) string {
	if n < 1000 {
		return strconv.FormatInt(n, 10)
	}
	if n < 1_000_000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000)
	}
	if n < 1_000_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	}
	return fmt.Sprintf("%.2fB", float64(n)/1_000_000_000)
}
