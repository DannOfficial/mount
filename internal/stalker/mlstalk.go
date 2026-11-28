package stalker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const mlGame = "Mobile Legends: Bang Bang"

var mlIDPattern = regexp.MustCompile(`^\d{3,20}$`)
var mlZonePattern = regexp.MustCompile(`^\d{1,6}$`)

var mlEndpoints = struct {
	isanFind     string
	isanNickname string
	gopay        string
}{
	isanFind:     "https://mlbb-api.isan.eu.org/find",
	isanNickname: "https://api.isan.eu.org/nickname/ml",
	gopay:        "https://gopay.co.id/games/v1/order/user-account",
}

type MLAccount struct {
	ID          string `json:"id"`
	Zone        string `json:"zone"`
	Nickname    string `json:"nickname"`
	Country     string `json:"country,omitempty"`
	CountryCode string `json:"country_code,omitempty"`
	Found       bool   `json:"found"`
	Verified    bool   `json:"verified"`
}

type MLResult struct {
	Status  string     `json:"status"`
	Game    string     `json:"game"`
	Account *MLAccount `json:"account,omitempty"`
	Errors  []string   `json:"errors,omitempty"`
}

type mlIdentity struct {
	Provider     string
	Nickname     string
	Country      string
	CountryCode  string
}

type mlProviderFailure struct {
	Provider string
	Kind     string
	Status   int
	Message  string
}

func mlUserAgent() string {
	return "mlbb-stalker/1.0.0 (+public account lookup)"
}

func mlCleanNickname(value string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.TrimSpace(value) {
		if r == ' ' || r == '\t' {
			space = true
			continue
		}
		if space {
			b.WriteRune(' ')
			space = false
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	runes := []rune(out)
	if len(runes) > 64 {
		runes = runes[:64]
	}
	return string(runes)
}

func mlNormalizeCountryCode(value string) string {
	text := strings.ToUpper(strings.TrimSpace(value))
	if text == "" {
		return ""
	}
	switch text {
	case "UK":
		return "GB"
	case "USA":
		return "US"
	case "UAE":
		return "AE"
	}
	if len(text) == 2 || len(text) == 3 {
		return text
	}
	return ""
}

var mlCountryNames = map[string]string{
	"AE": "United Arab Emirates", "AR": "Argentina", "AU": "Australia", "BD": "Bangladesh",
	"BN": "Brunei", "BR": "Brazil", "CL": "Chile", "CN": "China", "CO": "Colombia",
	"DE": "Germany", "ES": "Spain", "FR": "France", "GB": "United Kingdom", "HK": "Hong Kong",
	"ID": "Indonesia", "IN": "India", "IT": "Italy", "JP": "Japan", "KH": "Cambodia",
	"KR": "South Korea", "LA": "Laos", "MM": "Myanmar", "MX": "Mexico", "MY": "Malaysia",
	"PE": "Peru", "PH": "Philippines", "PK": "Pakistan", "RU": "Russia", "SA": "Saudi Arabia",
	"SG": "Singapore", "TH": "Thailand", "TL": "Timor-Leste", "TR": "Turkey", "TW": "Taiwan",
	"US": "United States", "VN": "Vietnam",
}

func mlCountryNameFromCode(code string) string {
	if name, ok := mlCountryNames[code]; ok {
		return name
	}
	return code
}

func mlExtractCountry(candidate interface{}) (string, string) {
	var code, name string
	switch v := candidate.(type) {
	case map[string]interface{}:
		for _, key := range []string{"countryCode", "country_code", "countryOrigin", "country_origin", "country"} {
			if raw, ok := v[key].(string); ok {
				normalized := mlNormalizeCountryCode(raw)
				if normalized != "" {
					code = normalized
					break
				}
			}
		}
		for _, key := range []string{"countryName", "country_name", "country", "region"} {
			if raw, ok := v[key].(string); ok && strings.TrimSpace(raw) != "" {
				if mlNormalizeCountryCode(raw) == "" {
					name = raw
					break
				}
			}
		}
	}
	if name == "" && code != "" {
		name = mlCountryNameFromCode(code)
	}
	return name, code
}

type mlHTTPClient struct {
	client *http.Client
}

func (m *mlHTTPClient) getJSON(ctx context.Context, endpoint string) (map[string]interface{}, []byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, nil, 0, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,id;q=0.8")
	req.Header.Set("User-Agent", mlUserAgent())
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, nil, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var parsed map[string]interface{}
	if json.Unmarshal(body, &parsed) == nil {
		return parsed, body, resp.StatusCode, nil
	}
	return nil, body, resp.StatusCode, nil
}

func (m *mlHTTPClient) postJSON(ctx context.Context, endpoint string, payload map[string]interface{}) (map[string]interface{}, []byte, int, error) {
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return nil, nil, 0, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,id;q=0.8")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://gopay.co.id")
	req.Header.Set("Referer", "https://gopay.co.id/")
	req.Header.Set("User-Agent", mlUserAgent())
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, nil, 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var parsed map[string]interface{}
	if json.Unmarshal(raw, &parsed) == nil {
		return parsed, raw, resp.StatusCode, nil
	}
	return nil, raw, resp.StatusCode, nil
}

func mlFirstString(m map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if v, ok := m[key]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	return ""
}

func mlAPIErrorMessage(payload map[string]interface{}, raw []byte) string {
	for _, key := range []string{"message", "error", "error_description", "msg", "title", "detail", "statusMessage"} {
		if v, ok := payload[key]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	text := strings.TrimSpace(string(raw))
	if len(text) > 240 {
		text = text[:240]
	}
	return text
}

func mlDecodeFormComponent(value string) string {
	decoded := strings.ReplaceAll(value, "+", "%20")
	if out, err := url.QueryUnescape(decoded); err == nil {
		return out
	}
	return value
}

func mlLookupIsanFind(ctx context.Context, client *mlHTTPClient, id, zone string) (mlIdentity, error) {
	endpoint := fmt.Sprintf("%s?id=%s&zone=%s", mlEndpoints.isanFind, url.QueryEscape(id), url.QueryEscape(zone))
	payload, raw, status, err := client.getJSON(ctx, endpoint)
	if err != nil {
		return mlIdentity{}, fmt.Errorf("network: %w", err)
	}
	if payload == nil {
		return mlIdentity{}, fmt.Errorf("invalid response (HTTP %d)", status)
	}
	if ok, _ := payload["success"].(bool); !ok {
		return mlIdentity{}, fmt.Errorf("%s", mlAPIErrorMessage(payload, raw))
	}
	if payloadID := mlFirstString(payload, "id"); payloadID != "" && payloadID != id {
		return mlIdentity{}, errors.New("identity mismatch")
	}
	if payloadZone := mlFirstString(payload, "zone", "server"); payloadZone != "" && payloadZone != zone {
		return mlIdentity{}, errors.New("identity mismatch")
	}
	nickname := mlCleanNickname(mlFirstString(payload, "name", "nickname", "username"))
	if nickname == "" {
		return mlIdentity{}, errors.New("response did not include a nickname")
	}
	country, code := mlExtractCountry(payload)
	return mlIdentity{Provider: "mlbb-api.isan.eu.org", Nickname: nickname, Country: country, CountryCode: code}, nil
}

func mlLookupIsanNickname(ctx context.Context, client *mlHTTPClient, id, zone string) (mlIdentity, error) {
	endpoint := fmt.Sprintf("%s?id=%s&zone=%s", mlEndpoints.isanNickname, url.QueryEscape(id), url.QueryEscape(zone))
	payload, raw, status, err := client.getJSON(ctx, endpoint)
	if err != nil {
		return mlIdentity{}, fmt.Errorf("network: %w", err)
	}
	if payload == nil {
		return mlIdentity{}, fmt.Errorf("invalid response (HTTP %d)", status)
	}
	if ok, _ := payload["success"].(bool); !ok {
		return mlIdentity{}, fmt.Errorf("%s", mlAPIErrorMessage(payload, raw))
	}
	nickname := mlCleanNickname(mlFirstString(payload, "name", "nickname", "username"))
	if nickname == "" {
		return mlIdentity{}, errors.New("response did not include a nickname")
	}
	country, code := mlExtractCountry(payload)
	return mlIdentity{Provider: "api.isan.eu.org", Nickname: nickname, Country: country, CountryCode: code}, nil
}

func mlLookupGoPay(ctx context.Context, client *mlHTTPClient, id, zone string) (mlIdentity, error) {
	payloadMap := map[string]interface{}{
		"code": "MOBILE_LEGENDS",
		"data": map[string]interface{}{
			"userId": id,
			"zoneId": zone,
		},
	}
	payload, raw, status, err := client.postJSON(ctx, mlEndpoints.gopay, payloadMap)
	if err != nil {
		return mlIdentity{}, fmt.Errorf("network: %w", err)
	}
	if payload == nil {
		return mlIdentity{}, fmt.Errorf("invalid response (HTTP %d)", status)
	}
	data, _ := payload["data"].(map[string]interface{})
	if data == nil {
		message := mlAPIErrorMessage(payload, raw)
		if strings.Contains(strings.ToLower(message), "not recognized") || strings.Contains(strings.ToLower(message), "not found") {
			return mlIdentity{}, errors.New("not found")
		}
		return mlIdentity{}, errors.New("response did not include a username")
	}
	username := mlCleanNickname(mlDecodeFormComponent(mlFirstString(data, "username")))
	if username == "" {
		return mlIdentity{}, errors.New("response included an empty username")
	}
	country, code := mlExtractCountry(data)
	if code == "" {
		if raw, ok := data["countryOrigin"].(string); ok {
			code = mlNormalizeCountryCode(raw)
		}
	}
	if country == "" && code != "" {
		country = mlCountryNameFromCode(code)
	}
	return mlIdentity{Provider: "gopay.co.id", Nickname: username, Country: country, CountryCode: code}, nil
}

func mlLookupNotFound(message string) bool {
	combined := strings.ToLower(message)
	return strings.Contains(combined, "not found") || strings.Contains(combined, "not recognized") ||
		strings.Contains(combined, "tidak ditemukan") || strings.Contains(combined, "tidak terdaftar") ||
		strings.Contains(combined, "akun tidak")
}

func mlLookupAll(ctx context.Context, id, zone string) ([]mlIdentity, []mlProviderFailure) {
	client := &mlHTTPClient{client: &http.Client{Timeout: 15 * time.Second}}
	providers := []struct {
		id     string
		label  string
		lookup func(context.Context, *mlHTTPClient, string, string) (mlIdentity, error)
	}{
		{"isan-find", "mlbb-api.isan.eu.org", mlLookupIsanFind},
		{"isan-nickname", "api.isan.eu.org", mlLookupIsanNickname},
		{"gopay", "gopay.co.id", mlLookupGoPay},
	}
	var mu sync.Mutex
	var successes []mlIdentity
	var failures []mlProviderFailure
	var wg sync.WaitGroup
	for _, provider := range providers {
		wg.Add(1)
		go func(label string, lookup func(context.Context, *mlHTTPClient, string, string) (mlIdentity, error)) {
			defer wg.Done()
			identity, err := lookup(ctx, client, id, zone)
			mu.Lock()
			defer mu.Unlock()
			if err == nil && identity.Nickname != "" {
				successes = append(successes, identity)
				return
			}
			kind := "provider_error"
			if mlLookupNotFound(err.Error()) {
				kind = "not_found"
			}
			failures = append(failures, mlProviderFailure{Provider: label, Kind: kind, Message: err.Error()})
		}(provider.label, provider.lookup)
	}
	wg.Wait()
	return successes, failures
}

func ScrapeStalkML(ctx context.Context, id, zone string) MLResult {
	result := MLResult{Status: "failed", Game: mlGame}
	if !mlIDPattern.MatchString(id) {
		result.Errors = []string{fmt.Sprintf("INVALID_USER_ID: User ID must contain 3-20 digits (received: %s).", id)}
		return result
	}
	if !mlZonePattern.MatchString(zone) {
		result.Errors = []string{fmt.Sprintf("INVALID_ZONE_ID: Zone ID must contain 1-6 digits (received: %s).", zone)}
		return result
	}
	successes, failures := mlLookupAll(ctx, id, zone)
	if len(successes) == 0 {
		var errs []string
		notFound := len(failures) > 0
		for _, failure := range failures {
			if failure.Kind != "not_found" {
				notFound = false
			}
		}
		if notFound {
			errs = append(errs, fmt.Sprintf("ACCOUNT_NOT_FOUND: No Mobile Legends account matched User ID %s (Zone %s). Verify both IDs.", id, zone))
		} else {
			errs = append(errs, "LOOKUP_FAILED: The account could not be verified with any public provider.")
		}
		for _, failure := range failures {
			errs = append(errs, fmt.Sprintf("PROVIDER_FAILED: %s [%s]: %s", failure.Provider, failure.Kind, failure.Message))
		}
		result.Errors = errs
		return result
	}
	primary := successes[0]
	var warnings []string
	for _, success := range successes[1:] {
		if !strings.EqualFold(success.Nickname, primary.Nickname) {
			warnings = append(warnings, fmt.Sprintf("IDENTITY_MISMATCH: providers returned different nicknames (%s: %s; %s: %s).", primary.Provider, primary.Nickname, success.Provider, success.Nickname))
			break
		}
	}
	account := &MLAccount{ID: id, Zone: zone, Nickname: primary.Nickname, Country: primary.Country, CountryCode: primary.CountryCode, Found: true, Verified: true}
	result.Account = account
	result.Errors = warnings
	if len(warnings) > 0 {
		result.Status = "partial"
	} else {
		result.Status = "success"
	}
	return result
}

func MLCheckAccount(ctx context.Context, id, zone string) (MLAccount, error) {
	var account MLAccount
	result := ScrapeStalkML(ctx, id, zone)
	if result.Account == nil || result.Status == "failed" {
		messages := result.Errors
		if len(messages) == 0 {
			messages = []string{"account lookup failed"}
		}
		return account, errors.New(strings.Join(messages, " | "))
	}
	return *result.Account, nil
}
