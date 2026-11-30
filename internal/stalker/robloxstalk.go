package stalker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type RobloxProfile struct {
	UserID           int64  `json:"user_id"`
	Username         string `json:"username"`
	DisplayName      string `json:"display_name"`
	HasVerifiedBadge bool   `json:"has_verified_badge"`
	CreatedAt        string `json:"created_at"`
}

func RobloxCheckUsername(ctx context.Context, username string) (RobloxProfile, error) {
	var profile RobloxProfile
	username = strings.TrimSpace(username)
	if len(username) < 3 || len(username) > 20 {
		return profile, errors.New("username roblox harus 3-20 karakter")
	}
	client := &http.Client{Timeout: 20 * time.Second}
	endpoint := "https://users.roblox.com/v1/usernames/users"
	body := fmt.Sprintf(`{"usernames":[%q],"excludeBannedUsers":false}`, username)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return profile, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return profile, fmt.Errorf("roblox request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return profile, fmt.Errorf("roblox API HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Data []struct {
			RequestedUsername string `json:"requestedUsername"`
			HasVerifiedBadge  bool   `json:"hasVerifiedBadge"`
			ID                int64  `json:"id"`
			Name              string `json:"name"`
			DisplayName       string `json:"displayName"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return profile, err
	}
	for _, entry := range payload.Data {
		if strings.EqualFold(entry.Name, username) || strings.EqualFold(entry.RequestedUsername, username) {
			profile = RobloxProfile{
				UserID:           entry.ID,
				Username:         entry.Name,
				DisplayName:      entry.DisplayName,
				HasVerifiedBadge: entry.HasVerifiedBadge,
			}
			return profile, nil
		}
	}
	return profile, errors.New("username roblox tidak ditemukan")
}
