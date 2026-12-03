package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// Vault menyandikan data kredensial pelanggan (password akun game dsb.)
// dengan AES-256-GCM (authenticated encryption). Kunci diturunkan dari
// APP_SECRET milik environment — kunci TIDAK pernah disimpan di database.
//
// Format tersandi: "enc:v1:<base64(nonce || ciphertext+tag)>".
// Nilai yang tidak berawalan "enc:v1:" dianggap plaintext lama dan tetap
// bisa dibuka (kompatibilitas data pra-enkripsi) oleh Open.

const (
	vaultPrefix = "enc:v1:"
	vaultKeyLen = 32 // AES-256
)

var (
	vaultMu  sync.RWMutex
	vaultKey []byte
)

// ConfigureVault menyiapkan kunci enkripsi dari secret environment
// (APP_SECRET). Dipanggil sekali saat boot sebelum layanan commerce aktif.
func ConfigureVault(secret string) error {
	key := deriveVaultKey(secret)
	if len(key) != vaultKeyLen {
		return errors.New("kunci vault tidak valid")
	}
	vaultMu.Lock()
	vaultKey = key
	vaultMu.Unlock()
	return nil
}

// VaultReady melaporkan apakah kunci vault sudah dikonfigurasi.
func VaultReady() bool {
	vaultMu.RLock()
	defer vaultMu.RUnlock()
	return len(vaultKey) == vaultKeyLen
}

// deriveVaultKey menurunkan sub-kunci enkripsi dari APP_SECRET dengan
// HMAC-SHA256 berlabel, sehingga APP_SECRET untuk sesi/cookie tetap terpisah
// dari kunci enkripsi kredensial.
func deriveVaultKey(secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("mountstore/credential-vault/v1"))
	return mac.Sum(nil)
}

// SealCredentials menyandi plaintext. Bila vault belum dikonfigurasi atau
// plaintext kosong, nilai dikembalikan apa adanya (kolom tetap tersimpan,
// administrator dapat mengaktifkan enkripsi dengan APP_SECRET yang benar).
func SealCredentials(plaintext string) string {
	if plaintext == "" {
		return ""
	}
	vaultMu.RLock()
	key := vaultKey
	vaultMu.RUnlock()
	if len(key) != vaultKeyLen {
		return plaintext
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return plaintext
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return plaintext
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return plaintext
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return vaultPrefix + base64.StdEncoding.EncodeToString(sealed)
}

// OpenCredentials membuka nilai tersimpan: mendukung format enc:v1 dan
// plaintext lama (pra-enkripsi) demi kompatibilitas data historis.
func OpenCredentials(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if !IsSealedCredential(stored) {
		return stored, nil
	}
	vaultMu.RLock()
	key := vaultKey
	vaultMu.RUnlock()
	if len(key) != vaultKeyLen {
		return "", errors.New("kunci enkripsi kredensial belum dikonfigurasi (APP_SECRET)")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, vaultPrefix))
	if err != nil {
		return "", fmt.Errorf("format kredensial tersandi tidak valid: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("kredensial tersandi terpotong")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", errors.New("kredensial gagal didekripsi (kunci berubah atau data rusak)")
	}
	return string(plaintext), nil
}

// IsSealedCredential melaporkan apakah nilai sudah tersandi enc:v1.
func IsSealedCredential(stored string) bool {
	return strings.HasPrefix(stored, vaultPrefix)
}

// CredentialPlaceholder adalah tampilan masking untuk daftar/admin.
const CredentialPlaceholder = "••••••••"

// MaskSealedValue mengembalikan bentuk tampilan aman untuk nilai kredensial:
// nilai tersandi/plaintext tidak pernah tampil apa adanya di daftar.
func MaskSealedValue(stored string) string {
	if strings.TrimSpace(stored) == "" {
		return ""
	}
	return CredentialPlaceholder
}
