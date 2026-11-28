package stalker

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type FFCredential struct {
	UID      string `json:"uid"`
	Password string `json:"password"`
	Pool     string `json:"pool"`
}

type FFSession struct {
	Token      string       `json:"token"`
	ServerURL  string       `json:"server_url"`
	AccountID  string       `json:"account_id"`
	Region     string       `json:"region"`
	LockRegion string       `json:"lock_region"`
	NotiRegion string       `json:"noti_region"`
	ExpiresAt  int64        `json:"expires_at"`
	UID        string       `json:"uid"`
	Credential FFCredential `json:"-"`
}

type FFBasic struct {
	AccountID   uint64  `json:"accountid"`
	AccountType uint64  `json:"accounttype,omitempty"`
	Nickname    string  `json:"nickname"`
	ExternalID  string  `json:"external_id,omitempty"`
	Region      string  `json:"region,omitempty"`
	Level       uint64  `json:"level,omitempty"`
	EXP         uint64  `json:"exp,omitempty"`
	Rank        uint64  `json:"rank,omitempty"`
	RankPoints  uint64  `json:"rankingpoints,omitempty"`
	LastLoginAt int64   `json:"lastloginat,omitempty"`
	CSRank      uint64  `json:"csrank,omitempty"`
	MaxRank     uint64  `json:"maxrank,omitempty"`
	CreateAt    int64   `json:"createat,omitempty"`
	ReleaseVer  string  `json:"release_version,omitempty"`
	Source      string  `json:"source,omitempty"`
}

type FFResult struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Data    struct {
		AccountInfo FFBasic `json:"account_info"`
	} `json:"data"`
	Meta struct {
		DurationMs int64    `json:"duration_ms"`
		Warnings   []string `json:"warnings,omitempty"`
		Sources    string   `json:"sources,omitempty"`
	} `json:"meta"`
}

var ffTokenURLs = []string{
	"https://100067.connect.garena.com/oauth/guest/token/grant",
	"https://ffmconnect.live.gop.garenanow.com/oauth/guest/token/grant",
}

var ffLoginURLs = []string{
	"https://loginbp.ppmainecoonghj.com/MajorLogin",
	"https://loginbp.ggblueshark.com/MajorLogin",
}

var ffXGaSvCandidates = []string{"1790603268", "1789556611"}

const ffReleaseVersion = "OB55"
const ffClientID = "100067"
const ffClientSecret = "2ee44819e9b4598845141067b281621874d0d5d7af9d8f7e00c1e54715b7d1e3"

const ffAuthUserAgent = "GarenaMSDK/4.0.44(SM-G998B ;Android 9;en;US;app 1.132.1 2019121229;)"
const ffUnityLoginUserAgent = "UnityPlayer/2018.4.12f1 (UnityWebRequest/1.0, libcurl/8.5.0-DEV)"
const ffAPIUserAgent = "Dalvik/2.1.0 (Linux; U; Android 13; A063 Build/TKQ1.221220.001)"

var ffAESKey = []byte("Yg&tc%DEuh6%Zc^8")
var ffAESIV = []byte("6oyZDr22E3ychjM%")

var ffCredentials = []FFCredential{
	{UID: "4718507964", Password: "707957DD8BE099FF429D79B49BBA52C5926096BBBEB243C2C9B0849909206AB9", Pool: "IND"},
	{UID: "4718549327", Password: "B789D11291938DAAAC0446F4BDD9DD1D77ABE422686413AA70E130192D8E96A8", Pool: "IND"},
	{UID: "4718548568", Password: "B6B1C8C0C79CA76455F6329353EF803960585E0F453F3E8C0BECD8A8F23FCF26", Pool: "IND"},
	{UID: "4718548953", Password: "AB2F3769CFEC482DA1E83E30CF3DAB4E4792D27BB96EC95C445AE707E79485A3", Pool: "IND"},
	{UID: "4718507823", Password: "506D5EF550F365C89806066468D5327C9FC7E40F60548BF9FE7BAA64D1ACF099", Pool: "IND"},
	{UID: "4718508029", Password: "98A796FACDCBE9C9E1A169A1C589936D988FD0BAC1E7902FE5A0706DB77F5326", Pool: "IND"},
	{UID: "4718548116", Password: "D25435CB701067838FBC9836D3DFB7423FC19B06F7868B88CDB1EB270B9BD164", Pool: "IND"},
	{UID: "4718549095", Password: "67F7BF181585716984F41928A62045D1D4A7716F5D81F3515A75DC78B46559A8", Pool: "IND"},
}

var ffJWTRe = regexp.MustCompile(`^eyJ[\w-]+\.[\w-]+\.[\w-]+$`)

var ffErrNotFound = errors.New("ff account not found")

type ffProtoField struct {
	field int
	wire  int
	value []byte
	num   uint64
}

func readVarint(buf []byte, offset int) (uint64, int, error) {
	var value uint64
	var shift uint
	cursor := offset
	for i := 0; i < 10; i++ {
		if cursor >= len(buf) {
			return 0, 0, errors.New("unexpected end of varint")
		}
		b := buf[cursor]
		cursor++
		value += uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return value, cursor, nil
		}
		shift += 7
	}
	return 0, 0, errors.New("varint is too long")
}

func writeVarint(value uint64) []byte {
	var out []byte
	n := value
	for n > 0x7f {
		out = append(out, byte(n&0x7f)|0x80)
		n >>= 7
	}
	out = append(out, byte(n))
	return out
}

func encodeTag(fieldNumber, wireType int) []byte {
	return writeVarint(uint64(fieldNumber)*8 + uint64(wireType))
}

func encodeUintField(fieldNumber int, value uint64) []byte {
	return append(encodeTag(fieldNumber, 0), writeVarint(value)...)
}

func encodeStringField(fieldNumber int, value string) []byte {
	body := []byte(value)
	out := append(encodeTag(fieldNumber, 2), writeVarint(uint64(len(body)))...)
	return append(out, body...)
}

func parseProtoFields(buf []byte) ([]ffProtoField, error) {
	var fields []ffProtoField
	offset := 0
	for offset < len(buf) {
		tag, next, err := readVarint(buf, offset)
		if err != nil {
			return fields, err
		}
		offset = next
		fieldNumber := int(tag >> 3)
		wireType := int(tag & 0x07)
		switch wireType {
		case 0:
			value, next, err := readVarint(buf, offset)
			if err != nil {
				return fields, err
			}
			offset = next
			fields = append(fields, ffProtoField{field: fieldNumber, wire: 0, num: value})
		case 1:
			if offset+8 > len(buf) {
				return fields, errors.New("truncated fixed64")
			}
			fields = append(fields, ffProtoField{field: fieldNumber, wire: 1, value: buf[offset : offset+8]})
			offset += 8
		case 2:
			length, next, err := readVarint(buf, offset)
			if err != nil {
				return fields, err
			}
			offset = next
			if offset+int(length) > len(buf) {
				return fields, errors.New("truncated bytes")
			}
			fields = append(fields, ffProtoField{field: fieldNumber, wire: 2, value: buf[offset : offset+int(length)]})
			offset += int(length)
		case 5:
			if offset+4 > len(buf) {
				return fields, errors.New("truncated fixed32")
			}
			fields = append(fields, ffProtoField{field: fieldNumber, wire: 5, value: buf[offset : offset+4]})
			offset += 4
		default:
			return fields, fmt.Errorf("unsupported wire type %d", wireType)
		}
	}
	return fields, nil
}

func firstFFField(fields []ffProtoField, fieldNumber int) *ffProtoField {
	for i := range fields {
		if fields[i].field == fieldNumber {
			return &fields[i]
		}
	}
	return nil
}

func fieldBuffer(fields []ffProtoField, fieldNumber int) []byte {
	entry := firstFFField(fields, fieldNumber)
	if entry == nil || entry.wire != 2 {
		return nil
	}
	return entry.value
}

func fieldNumberValue(fields []ffProtoField, fieldNumber int) uint64 {
	entry := firstFFField(fields, fieldNumber)
	if entry == nil || entry.wire != 0 {
		return 0
	}
	return entry.num
}

func fieldStringValue(fields []ffProtoField, fieldNumber int) string {
	buf := fieldBuffer(fields, fieldNumber)
	if buf == nil {
		return ""
	}
	return string(buf)
}

func ffEncryptAES(plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(ffAESKey)
	if err != nil {
		return nil, err
	}
	padding := aes.BlockSize - len(plaintext)%aes.BlockSize
	padded := append(append([]byte{}, plaintext...), bytes.Repeat([]byte{byte(padding)}, padding)...)
	cbc := cipher.NewCBCEncrypter(block, ffAESIV)
	out := make([]byte, len(padded))
	cbc.CryptBlocks(out, padded)
	return out, nil
}

func replaceTemplateFields(tpl []byte, replacements map[int]string) ([]byte, error) {
	var parts [][]byte
	offset := 0
	for offset < len(tpl) {
		start := offset
		tag, next, err := readVarint(tpl, offset)
		if err != nil {
			return nil, err
		}
		offset = next
		fieldNumber := int(tag >> 3)
		wireType := int(tag & 0x07)
		switch wireType {
		case 0:
			_, next, err := readVarint(tpl, offset)
			if err != nil {
				return nil, err
			}
			offset = next
			if replacement, ok := replacements[fieldNumber]; ok {
				parts = append(parts, encodeStringField(fieldNumber, replacement))
			} else {
				parts = append(parts, tpl[start:offset])
			}
		case 2:
			length, next, err := readVarint(tpl, offset)
			if err != nil {
				return nil, err
			}
			offset = next
			offset += int(length)
			if replacement, ok := replacements[fieldNumber]; ok {
				parts = append(parts, encodeStringField(fieldNumber, replacement))
			} else {
				parts = append(parts, tpl[start:offset])
			}
		case 1:
			offset += 8
			parts = append(parts, tpl[start:offset])
		case 5:
			offset += 4
			parts = append(parts, tpl[start:offset])
		default:
			return nil, fmt.Errorf("unsupported wire type %d in login template", wireType)
		}
	}
	var out []byte
	for _, part := range parts {
		out = append(out, part...)
	}
	return out, nil
}

func decodeJWTExpiry(token string) int64 {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return 0
	}
	if claims.Exp > 0 {
		return claims.Exp
	}
	return 0
}

func isFFValidJWT(token string) bool {
	return len(token) > 40 && ffJWTRe.MatchString(token)
}

type ffStalker struct {
	client     *http.Client
	mu         sync.Mutex
	session    *FFSession
	loginMu    sync.Mutex
	credential int
	template   []byte
}

func newFFStalker(timeout time.Duration) *ffStalker {
	raw, err := base64.StdEncoding.DecodeString(loginTemplateB64)
	if err != nil || len(raw) == 0 {
		raw = make([]byte, 0)
	}
	return &ffStalker{
		client:   &http.Client{Timeout: timeout},
		template: raw,
	}
}

func (f *ffStalker) requestGuestToken(ctx context.Context, credential FFCredential) (string, string, error) {
	form := url.Values{}
	form.Set("uid", credential.UID)
	form.Set("password", credential.Password)
	form.Set("response_type", "token")
	form.Set("client_type", "2")
	form.Set("client_secret", ffClientSecret)
	form.Set("client_id", ffClientID)
	form.Set("app_id", ffClientID)
	var errs []string
	for _, tokenURL := range ffTokenURLs {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		req.Header.Set("User-Agent", ffAuthUserAgent)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := f.client.Do(req)
		if err != nil {
			errs = append(errs, tokenURL+": "+err.Error())
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode == 200 {
			var data struct {
				AccessToken string `json:"access_token"`
				OpenID      string `json:"open_id"`
			}
			if json.Unmarshal(body, &data) == nil && data.AccessToken != "" && data.OpenID != "" {
				return data.AccessToken, data.OpenID, nil
			}
		}
		errs = append(errs, fmt.Sprintf("%s HTTP %d", tokenURL, resp.StatusCode))
	}
	return "", "", fmt.Errorf("garena token grant failed: %s", strings.Join(errs, " | "))
}

func (f *ffStalker) parseMajorLoginResponse(body []byte) *FFSession {
	limit := len(body)
	if limit > 256 {
		limit = 256
	}
	for offset := 0; offset < limit; offset++ {
		fields, err := parseProtoFields(body[offset:])
		if err != nil {
			continue
		}
		token := fieldStringValue(fields, 8)
		serverURL := fieldStringValue(fields, 10)
		accountID := fieldNumberValue(fields, 1)
		if !isFFValidJWT(token) || !strings.HasPrefix(serverURL, "https://") || accountID == 0 {
			continue
		}
		ttl := fieldNumberValue(fields, 9)
		expiresAt := decodeJWTExpiry(token)
		if expiresAt == 0 {
			expiresAt = time.Now().Unix() + 3600
			if ttl > 300 {
				expiresAt = time.Now().Unix() + int64(ttl)
			}
		}
		lockRegion := fieldStringValue(fields, 2)
		notiRegion := fieldStringValue(fields, 3)
		return &FFSession{
			Token:      token,
			ServerURL:  strings.TrimRight(serverURL, "/"),
			AccountID:  strconv.FormatUint(accountID, 10),
			LockRegion: lockRegion,
			NotiRegion: notiRegion,
			Region:     firstNonEmpty(notiRegion, lockRegion),
			ExpiresAt:  expiresAt,
		}
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (f *ffStalker) loginWithCredential(ctx context.Context, credential FFCredential) (*FFSession, error) {
	accessToken, openID, err := f.requestGuestToken(ctx, credential)
	if err != nil {
		return nil, err
	}
	loginBody, err := replaceTemplateFields(f.template, map[int]string{22: openID, 29: accessToken})
	if err != nil {
		return nil, err
	}
	encrypted, err := ffEncryptAES(loginBody)
	if err != nil {
		return nil, err
	}
	var errs []string
	for _, loginURL := range ffLoginURLs {
		for _, xGaSv := range ffXGaSvCandidates {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, loginURL, bytes.NewReader(encrypted))
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			req.Header.Set("User-Agent", ffUnityLoginUserAgent)
			req.Header.Set("Connection", "Keep-Alive")
			req.Header.Set("Accept-Encoding", "deflate, gzip")
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Expect", "100-continue")
			req.Header.Set("X-GA-SV", xGaSv)
			req.Header.Set("X-Unity-Version", "2018.4.12f1")
			req.Header.Set("X-GA", "v1 1")
			req.Header.Set("ReleaseVersion", ffReleaseVersion)
			resp, err := f.client.Do(req)
			if err != nil {
				errs = append(errs, loginURL+": "+err.Error())
				continue
			}
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
			resp.Body.Close()
			session := f.parseMajorLoginResponse(body)
			if session != nil {
				session.UID = credential.UID
				session.Credential = credential
				return session, nil
			}
			errs = append(errs, fmt.Sprintf("%s HTTP %d", loginURL, resp.StatusCode))
		}
	}
	return nil, fmt.Errorf("MajorLogin failed: %s", strings.Join(errs, " | "))
}

func (f *ffStalker) sessionExpired(session *FFSession) bool {
	if session == nil || session.Token == "" || session.ServerURL == "" {
		return true
	}
	return session.ExpiresAt <= time.Now().Unix()+120
}

func (f *ffStalker) ensureSession(ctx context.Context, force bool) (*FFSession, error) {
	f.loginMu.Lock()
	defer f.loginMu.Unlock()
	if !force {
		f.mu.Lock()
		valid := !f.sessionExpired(f.session)
		f.mu.Unlock()
		if valid {
			return f.session, nil
		}
	}
	var errs []string
	total := len(ffCredentials)
	for offset := 0; offset < total; offset++ {
		index := (f.credential + offset) % total
		credential := ffCredentials[index]
		session, err := f.loginWithCredential(ctx, credential)
		if err == nil {
			f.mu.Lock()
			f.session = session
			f.credential = (index + 1) % total
			f.mu.Unlock()
			return session, nil
		}
		errs = append(errs, credential.UID+": "+err.Error())
	}
	return nil, fmt.Errorf("unable to establish a guest session: %s", strings.Join(errs, " | "))
}

func (f *ffStalker) invalidateSession() {
	f.mu.Lock()
	f.session = nil
	f.mu.Unlock()
}

func (f *ffStalker) apiPost(ctx context.Context, pathname string, payload []byte) ([]byte, error) {
	encrypted, err := ffEncryptAES(payload)
	if err != nil {
		return nil, err
	}
	var lastError error
	for attempt := 0; attempt < 3; attempt++ {
		session, err := f.ensureSession(ctx, attempt > 0)
		if err != nil {
			return nil, fmt.Errorf("guest login failed: %w", err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, session.ServerURL+pathname, bytes.NewReader(encrypted))
		if err != nil {
			lastError = err
			continue
		}
		req.Header.Set("User-Agent", ffAPIUserAgent)
		req.Header.Set("Connection", "Keep-Alive")
		req.Header.Set("Accept-Encoding", "gzip")
		req.Header.Set("Expect", "100-continue")
		req.Header.Set("X-Unity-Version", "2018.4.11f1")
		req.Header.Set("X-GA", "v1 1")
		req.Header.Set("ReleaseVersion", ffReleaseVersion)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Bearer "+session.Token)
		resp, err := f.client.Do(req)
		if err != nil {
			lastError = fmt.Errorf("%s request failed: %w", pathname, err)
			f.invalidateSession()
			time.Sleep(250 * time.Duration(attempt+1) * time.Millisecond)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode == 200 && len(body) > 0 {
			text := ffPrintable(body)
			if ffLooksLikeErrorText(body) {
				lastError = fmt.Errorf("%s failed: %s", pathname, text)
				if ffIsAuthErrorText(text) && attempt < 2 {
					f.invalidateSession()
					continue
				}
				return nil, lastError
			}
			return body, nil
		}
		lastError = fmt.Errorf("%s failed (HTTP %d)", pathname, resp.StatusCode)
		if resp.StatusCode == 401 || resp.StatusCode == 403 || ffIsAuthErrorText(ffPrintable(body)) {
			f.invalidateSession()
			continue
		}
		return nil, lastError
	}
	if lastError == nil {
		lastError = fmt.Errorf("%s failed", pathname)
	}
	return nil, lastError
}

func ffPrintable(buf []byte) string {
	if len(buf) == 0 {
		return ""
	}
	text := strings.Map(func(r rune) rune {
		if r >= 0x20 && r <= 0x7e {
			return r
		}
		if r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		return ' '
	}, string(buf))
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 240 {
		text = text[:240]
	}
	return text
}

var ffErrorTextRe = regexp.MustCompile(`^(RE_|ERR_|[A-Z][A-Z0-9_]{3,})`)
var ffAuthErrorRe = regexp.MustCompile(`(?i)\b(TOKEN|LOGIN|AUTH|SESSION|EXPIRED|RE_LOGIN|RE_TOKEN|UNAUTHORIZED)\b`)

func ffLooksLikeErrorText(buf []byte) bool {
	text := strings.TrimSpace(string(buf))
	if text == "" || len(text) > 240 {
		return false
	}
	if strings.Contains(text, "\x00") {
		return false
	}
	return ffErrorTextRe.MatchString(text)
}

func ffIsAuthErrorText(text string) bool {
	return ffAuthErrorRe.MatchString(text)
}

func encodeProfileRequest(uid uint64) []byte {
	var out []byte
	out = append(out, encodeUintField(1, uid)...)
	out = append(out, encodeUintField(2, 7)...)
	out = append(out, encodeUintField(3, 1)...)
	return out
}

func encodeSearchRequest(keyword string) []byte {
	return encodeStringField(1, keyword)
}

func mapFFBasic(fields []ffProtoField) FFBasic {
	return FFBasic{
		AccountID:   fieldNumberValue(fields, 1),
		AccountType: fieldNumberValue(fields, 2),
		Nickname:    fieldStringValue(fields, 3),
		ExternalID:  fieldStringValue(fields, 4),
		Region:      fieldStringValue(fields, 5),
		Level:       fieldNumberValue(fields, 6),
		EXP:         fieldNumberValue(fields, 7),
		Rank:        fieldNumberValue(fields, 14),
		RankPoints:  fieldNumberValue(fields, 15),
		LastLoginAt: int64(fieldNumberValue(fields, 24)),
		CSRank:      fieldNumberValue(fields, 30),
		MaxRank:     fieldNumberValue(fields, 35),
		CreateAt:    int64(fieldNumberValue(fields, 44)),
		ReleaseVer:  fieldStringValue(fields, 50),
	}
}

func (f *ffStalker) getOfficialProfile(ctx context.Context, uid uint64) (*FFBasic, error) {
	body, err := f.apiPost(ctx, "/GetPlayerPersonalShow", encodeProfileRequest(uid))
	if err != nil {
		return nil, err
	}
	top, err := parseProtoFields(body)
	if err != nil {
		return nil, err
	}
	basicBuffer := fieldBuffer(top, 1)
	if basicBuffer == nil {
		return nil, errors.New("official profile response did not contain basic account data")
	}
	basicFields, err := parseProtoFields(basicBuffer)
	if err != nil {
		return nil, err
	}
	basic := mapFFBasic(basicFields)
	if basic.AccountID == 0 {
		return nil, errors.New("official profile response did not contain an account id")
	}
	if basic.AccountID != uid {
		return nil, fmt.Errorf("official profile response returned uid %d instead of %d", basic.AccountID, uid)
	}
	basic.Source = "official"
	return &basic, nil
}

func (f *ffStalker) getAhmythProfile(ctx context.Context, uid uint64) (*FFBasic, error) {
	endpoint := fmt.Sprintf("https://info.ahmyth.pro/player?uid=%d", uid)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 13; SM-G998B) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Mobile Safari/537.36")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Referer", "https://www.ahmyth.pro/")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ahmyth.pro request failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == 404 {
		return nil, ffErrNotFound
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("ahmyth.pro returned HTTP %d", resp.StatusCode)
	}
	var data struct {
		Error     string `json:"error"`
		BasicInfo *struct {
			AccountID       json.Number `json:"accountId"`
			Nickname        string      `json:"nickname"`
			Region          string      `json:"region"`
			Level           json.Number `json:"level"`
			Rank            json.Number `json:"rank"`
			RankingPoints   json.Number `json:"rankingPoints"`
			LastLoginAt     json.Number `json:"lastLoginAt"`
			CSRank          json.Number `json:"csRank"`
			ReleaseVersion  string      `json:"releaseVersion"`
		} `json:"basicInfo"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	if data.Error != "" {
		return nil, errors.New(data.Error)
	}
	if data.BasicInfo == nil {
		return nil, errors.New("ahmyth.pro response did not contain basicInfo")
	}
	accountID, _ := data.BasicInfo.AccountID.Int64()
	level, _ := data.BasicInfo.Level.Int64()
	rank, _ := data.BasicInfo.Rank.Int64()
	rankPoints, _ := data.BasicInfo.RankingPoints.Int64()
	lastLogin, _ := data.BasicInfo.LastLoginAt.Int64()
	csRank, _ := data.BasicInfo.CSRank.Int64()
	return &FFBasic{
		AccountID:   uint64(accountID),
		Nickname:    data.BasicInfo.Nickname,
		Region:      data.BasicInfo.Region,
		Level:       uint64(level),
		Rank:        uint64(rank),
		RankPoints:  uint64(rankPoints),
		LastLoginAt: lastLogin,
		CSRank:      uint64(csRank),
		ReleaseVer:  data.BasicInfo.ReleaseVersion,
		Source:      "ahmyth.pro",
	}, nil
}

func (f *ffStalker) searchByNickname(ctx context.Context, keyword string) ([]FFBasic, error) {
	keyword = strings.TrimSpace(keyword)
	if len(keyword) < 3 {
		return nil, errors.New("nickname search needs at least 3 characters")
	}
	body, err := f.apiPost(ctx, "/FuzzySearchAccountByName", encodeSearchRequest(keyword))
	if err != nil {
		return nil, err
	}
	top, err := parseProtoFields(body)
	if err != nil {
		return nil, err
	}
	var infos []FFBasic
	for _, entry := range top {
		if entry.field != 1 || entry.wire != 2 {
			continue
		}
		accountFields, err := parseProtoFields(entry.value)
		if err != nil {
			continue
		}
		basic := mapFFBasic(accountFields)
		if basic.AccountID != 0 {
			infos = append(infos, basic)
		}
	}
	if len(infos) == 0 {
		return nil, ffErrNotFound
	}
	return infos, nil
}

func ScrapeFFStalk(ctx context.Context, input string) FFResult {
	started := time.Now()
	var result FFResult
	uid, err := strconv.ParseUint(strings.TrimSpace(input), 10, 64)
	if err == nil && uid > 0 {
		st := newFFStalker(30 * time.Second)
		basic, profErr := st.getOfficialProfile(ctx, uid)
		if profErr != nil {
			basic, profErr = st.getAhmythProfile(ctx, uid)
		}
		if profErr != nil {
			result.Status = "error"
			result.Message = profErr.Error()
			result.Meta.DurationMs = time.Since(started).Milliseconds()
			return result
		}
		result.Status = "success"
		result.Message = "Player profile retrieved successfully."
		result.Data.AccountInfo = *basic
		result.Meta.DurationMs = time.Since(started).Milliseconds()
		result.Meta.Sources = basic.Source
		return result
	}
	st := newFFStalker(30 * time.Second)
	infos, searchErr := st.searchByNickname(ctx, input)
	if searchErr != nil {
		result.Status = "error"
		result.Message = searchErr.Error()
		result.Meta.DurationMs = time.Since(started).Milliseconds()
		return result
	}
	result.Status = "success"
	result.Message = fmt.Sprintf("%d player(s) matched nickname %q.", len(infos), input)
	if len(infos) > 0 {
		result.Data.AccountInfo = infos[0]
	}
	result.Meta.DurationMs = time.Since(started).Milliseconds()
	result.Meta.Sources = "official"
	return result
}

func FFCheckAccount(ctx context.Context, input string) (FFBasic, error) {
	trimmed := strings.TrimSpace(input)
	var basic FFBasic
	uid, err := strconv.ParseUint(trimmed, 10, 64)
	if err == nil && uid > 0 {
		st := newFFStalker(25 * time.Second)
		profile, profErr := st.getOfficialProfile(ctx, uid)
		if profErr != nil {
			profile, profErr = st.getAhmythProfile(ctx, uid)
		}
		if profErr != nil {
			return basic, profErr
		}
		return *profile, nil
	}
	if len(trimmed) < 3 {
		return basic, errors.New("input must be a numeric Free Fire ID or a nickname of at least 3 characters")
	}
	st := newFFStalker(25 * time.Second)
	infos, searchErr := st.searchByNickname(ctx, trimmed)
	if searchErr != nil {
		return basic, searchErr
	}
	if len(infos) == 0 {
		return basic, ffErrNotFound
	}
	return infos[0], nil
}

func FFRankName(rankID uint64) string {
	names := map[uint64]string{
		301: "Bronze I", 302: "Bronze II", 303: "Bronze III", 304: "Silver I", 305: "Silver II",
		306: "Silver III", 307: "Gold I", 308: "Gold II", 309: "Gold III", 310: "Gold IV",
		311: "Platinum I", 312: "Platinum II", 313: "Platinum III", 314: "Platinum IV",
		315: "Diamond I", 316: "Diamond II", 317: "Diamond III", 318: "Diamond IV", 319: "Heroic",
	}
	if name, ok := names[rankID]; ok {
		return name
	}
	return ""
}

var _ = big.NewInt
var _ = url.Values{}
var _ = errors.New
