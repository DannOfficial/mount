package security

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	emailPattern = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$`)
	phonePattern = regexp.MustCompile(`^(?:\+62|62|0)8[0-9]{7,11}$`)
)

func NormalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	local, _, found := strings.Cut(email, "@")
	if len(email) < 8 || len(email) > 190 || !found || !emailPattern.MatchString(email) || strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return "", fmt.Errorf("email harus valid dan berisi 8-190 karakter")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return "", fmt.Errorf("format email tidak valid")
	}
	return email, nil
}

func ValidatePassword(value string) error {
	length := utf8.RuneCountInString(value)
	if length < 8 || length > 20 {
		return fmt.Errorf("password harus berisi 8-20 karakter")
	}
	hasLetter, hasDigit := false, false
	for _, char := range value {
		hasLetter = hasLetter || unicode.IsLetter(char)
		hasDigit = hasDigit || unicode.IsDigit(char)
	}
	if !hasLetter || !hasDigit {
		return fmt.Errorf("password harus mengandung huruf dan angka")
	}
	return nil
}

func NormalizePhone(value string) (string, error) {
	phone := strings.TrimSpace(value)
	replacer := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
	phone = replacer.Replace(phone)
	if len(phone) > 20 || !phonePattern.MatchString(phone) {
		return "", fmt.Errorf("nomor telepon harus valid, contoh 081234567890 atau +6281234567890")
	}
	if strings.HasPrefix(phone, "0") {
		phone = "+62" + phone[1:]
	} else if strings.HasPrefix(phone, "62") {
		phone = "+" + phone
	}
	return phone, nil
}
