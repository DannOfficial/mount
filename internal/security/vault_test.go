package security

import (
	"strings"
	"testing"
)

func TestVaultSealOpenRoundTrip(t *testing.T) {
	if err := ConfigureVault("kunci-rahasia-uji-minimal-32-karakter"); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if !VaultReady() {
		t.Fatalf("vault harus siap setelah configure")
	}
	sealed := SealCredentials("passwordRahasia123")
	if !IsSealedCredential(sealed) {
		t.Fatalf("nilai harus tersegel: %q", sealed)
	}
	if strings.Contains(sealed, "passwordRahasia123") {
		t.Fatalf("plaintext tidak boleh muncul pada nilai tersegel")
	}
	opened, err := OpenCredentials(sealed)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if opened != "passwordRahasia123" {
		t.Fatalf("round-trip gagal: %q", opened)
	}
}

func TestVaultPlaintextFallback(t *testing.T) {
	if err := ConfigureVault("kunci-rahasia-uji-minimal-32-karakter"); err != nil {
		t.Fatalf("configure: %v", err)
	}
	// Data lama (pra-enkripsi) tetap terbaca.
	opened, err := OpenCredentials("legacy-plaintext")
	if err != nil || opened != "legacy-plaintext" {
		t.Fatalf("fallback plaintext gagal: %q err=%v", opened, err)
	}
}

func TestVaultEmptyValue(t *testing.T) {
	if err := ConfigureVault("kunci-rahasia-uji-minimal-32-karakter"); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if sealed := SealCredentials(""); sealed != "" {
		t.Fatalf("nilai kosong harus tetap kosong, dapat %q", sealed)
	}
	if opened, _ := OpenCredentials(""); opened != "" {
		t.Fatalf("buka nilai kosong harus kosong")
	}
}

func TestVaultWrongKeyRejected(t *testing.T) {
	if err := ConfigureVault("kunci-rahasia-uji-minimal-32-karakter"); err != nil {
		t.Fatalf("configure: %v", err)
	}
	sealed := SealCredentials("sangat-rahasia")
	// Ganti kunci: dekripsi harus GAGAL (autentikasi GCM), bukan return data salah.
	if err := ConfigureVault("kunci-LAIN-yang-juga-minimal-32-karakt"); err != nil {
		t.Fatalf("reconfigure: %v", err)
	}
	if opened, err := OpenCredentials(sealed); err == nil {
		t.Fatalf("dekripsi dengan kunci salah harus gagal, dapat %q", opened)
	}
}

func TestVaultUnconfiguredPassthrough(t *testing.T) {
	// Tanpa kunci, Seal mengembalikan plaintext apa adanya (kolom tetap
	// tersimpan; masking tetap berlaku di tampilan).
	vaultMu.Lock()
	vaultKey = nil
	vaultMu.Unlock()
	if sealed := SealCredentials("abc"); sealed != "abc" {
		t.Fatalf("tanpa kunci nilai harus apa adanya, dapat %q", sealed)
	}
}

func TestMaskSealedValue(t *testing.T) {
	if MaskSealedValue("enc:v1:apapun") != CredentialPlaceholder {
		t.Fatalf("nilai tersegel harus bermask")
	}
	if MaskSealedValue("plaintext") != CredentialPlaceholder {
		t.Fatalf("nilai sensitif apa pun harus bermask di tampilan daftar")
	}
	if MaskSealedValue("") != "" {
		t.Fatalf("nilai kosong tetap kosong")
	}
}
