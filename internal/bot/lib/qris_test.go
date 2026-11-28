package lib

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// qrisBuildTag builds a single TLV fragment "TTLL" + value.
func qrisBuildTag(tag, value string) string {
	return fmt.Sprintf("%s%02d%s", tag, len(value), value)
}

// qrisBuildPayload assembles a valid QRIS payload from the parts we need for
// testing and appends a freshly-computed CRC (MODBUS) tag 63. This avoids the
// hand-typing errors that broke the earlier fixture.
func qrisBuildPayload(merchantName, city, postal string) string {
	// Merchant Account Information (tag 02): sub-tag "00" = PAN,
	// "01" = NMID, "02" = Merchant ID, "03" = Issuer.
	merchantAccount := qrisBuildTag("00", "ID1234567890123") +
		qrisBuildTag("01", "ID1022EXAMPLE01") +
		qrisBuildTag("03", "TestIssuer")
	body := qrisBuildTag("00", "01") + // payload format indicator
		qrisBuildTag("01", "12") + // dynamic
		qrisBuildTag("02", merchantAccount) +
		qrisBuildTag("52", "5999") + // MCC
		qrisBuildTag("53", "360") + // IDR
		qrisBuildTag("58", "ID") + // country
		qrisBuildTag("59", merchantName) +
		qrisBuildTag("60", city) +
		qrisBuildTag("61", postal) +
		qrisBuildTag("99", "UMI") // merchant criteria
	body += "6304" // CRC tag placeholder
	crc := qrisCRC16MODBUS(body)
	return body + crc
}

func TestParseQRIS_BasicFields(t *testing.T) {
	payload := qrisBuildPayload("Toko Contoh", "Jakarta", "10110")
	p, err := ParseQRIS(payload)
	if err != nil {
		t.Fatalf("ParseQRIS err: %v", err)
	}
	if !p.Valid {
		t.Errorf("expected Valid=true, got false. warnings=%v", p.Warnings)
	}
	if p.MerchantName != "Toko Contoh" {
		t.Errorf("MerchantName=%q want %q", p.MerchantName, "Toko Contoh")
	}
	if p.MerchantCity != "Jakarta" {
		t.Errorf("MerchantCity=%q want %q", p.MerchantCity, "Jakarta")
	}
	if p.PostalCode != "10110" {
		t.Errorf("PostalCode=%q want %q", p.PostalCode, "10110")
	}
	if p.CountryCode != "ID" {
		t.Errorf("CountryCode=%q want %q", p.CountryCode, "ID")
	}
	if p.MerchantCategoryCode != "5999" {
		t.Errorf("MCC=%q want %q", p.MerchantCategoryCode, "5999")
	}
	if p.TransactionCurrency != "360" || p.TransactionCurrencyAlpha != "IDR" {
		t.Errorf("currency=%q alpha=%q, want 360/IDR", p.TransactionCurrency, p.TransactionCurrencyAlpha)
	}
	if !p.CRCValid {
		t.Errorf("CRC should be valid for self-built payload; warnings=%v", p.Warnings)
	}
}

func TestParseQRIS_RejectsEmpty(t *testing.T) {
	if _, err := ParseQRIS(""); err == nil {
		t.Errorf("expected error for empty payload")
	}
}

func TestParseQRIS_SatisfiesGeocodeInput(t *testing.T) {
	payload := qrisBuildPayload("Toko Contoh", "Jakarta", "10110")
	p, _ := ParseQRIS(payload)
	var _ QRISGeocodeInput = p
	if p.GetMerchantName() != "Toko Contoh" {
		t.Errorf("GetMerchantName=%q", p.GetMerchantName())
	}
	if p.GetMerchantCity() != "Jakarta" {
		t.Errorf("GetMerchantCity=%q", p.GetMerchantCity())
	}
	if p.GetPostalCode() != "10110" {
		t.Errorf("GetPostalCode=%q", p.GetPostalCode())
	}
}

func TestParseQRIS_AdditionalDataExtracted(t *testing.T) {
	// Wrap an additional-data tag (62) with a sub-tag 07 (invoice number).
	merchantAccount := qrisBuildTag("00", "ID1234567890123") + qrisBuildTag("01", "ID1022EXAMPLE01")
	additional := qrisBuildTag("07", "INV-20261119-001")
	body := qrisBuildTag("00", "01") +
		qrisBuildTag("01", "12") +
		qrisBuildTag("02", merchantAccount) +
		qrisBuildTag("52", "5999") +
		qrisBuildTag("53", "360") +
		qrisBuildTag("58", "ID") +
		qrisBuildTag("59", "Toko Contoh") +
		qrisBuildTag("60", "Jakarta") +
		qrisBuildTag("61", "10110") +
		qrisBuildTag("62", additional) +
		qrisBuildTag("99", "UMI")
	body += "6304"
	crc := qrisCRC16MODBUS(body)
	p, _ := ParseQRIS(body + crc)
	if got := p.AdditionalData["07"]; got != "INV-20261119-001" {
		t.Errorf("AdditionalData[07]=%q want INV-20261119-001", got)
	}
}

func TestResolveLocation_PostalLookup(t *testing.T) {
	payload := qrisBuildPayload("Toko Contoh", "Jakarta", "10110")
	p, _ := ParseQRIS(payload)
	res := ResolveLocation(context.Background(), p)
	if res == nil {
		t.Fatal("ResolveLocation returned nil")
	}
	if res.Source != "postal_code" {
		t.Errorf("Source=%q want postal_code", res.Source)
	}
	if res.Coordinates == nil {
		t.Fatal("Coordinates nil after postal lookup")
	}
	if res.Province != "DKI Jakarta" {
		t.Errorf("Province=%q want DKI Jakarta", res.Province)
	}
}

func TestResolveLocation_CityFallback(t *testing.T) {
	p := &QRISParsed{
		MerchantCity: "Surabaya",
	}
	res := ResolveLocation(context.Background(), p)
	if res == nil || res.Coordinates == nil {
		t.Fatal("expected coordinates from city lookup")
	}
	if res.Source != "city_name" {
		t.Errorf("Source=%q want city_name", res.Source)
	}
	if res.CityInfo == nil || res.CityInfo.Province != "Jawa Timur" {
		t.Errorf("CityInfo province wrong: %+v", res.CityInfo)
	}
}

func TestAcquirerCodesLookup(t *testing.T) {
	if ac, ok := AcquirerCodes["9360"]; !ok || ac.Name != "Dana" {
		t.Errorf("expected Dana for 9360, got %+v ok=%v", ac, ok)
	}
	if ac, ok := AcquirerCodes["0014"]; !ok || ac.Name != "BCA" {
		t.Errorf("expected BCA for 0014, got %+v ok=%v", ac, ok)
	}
}

func TestMerchantCriteriaDB(t *testing.T) {
	if mc, ok := MerchantCriteriaDB["UMI"]; !ok || mc.Name != "Usaha Mikro" {
		t.Errorf("UMI lookup wrong: %+v ok=%v", mc, ok)
	}
	if mc, ok := MerchantCriteriaDB["UBE"]; !ok || mc.MDR != "0.7%" {
		t.Errorf("UBE MDR wrong: %+v ok=%v", mc, ok)
	}
}

func TestQRISFormat_HasMerchant(t *testing.T) {
	payload := qrisBuildPayload("Toko Contoh", "Jakarta", "10110")
	p, _ := ParseQRIS(payload)
	out := QRISFormat(p)
	if !strings.Contains(out, "Toko Contoh") {
		t.Errorf("format missing merchant name: %s", out)
	}
	if !strings.Contains(out, "Jakarta") {
		t.Errorf("format missing city: %s", out)
	}
}

func TestQRISVerifyCRC_Valid(t *testing.T) {
	payload := qrisBuildPayload("Toko Contoh", "Jakarta", "10110")
	variant, ok := QRISVerifyCRC(payload)
	if !ok {
		t.Errorf("expected CRC to verify, got variant=%q ok=%v", variant, ok)
	}
}

func TestQRISRenderBytes_Roundtrip(t *testing.T) {
	payload := qrisBuildPayload("Toko Contoh", "Jakarta", "10110")
	p, _ := ParseQRIS(payload)
	rendered := QRISRenderBytes(p)
	if rendered == "" {
		t.Fatal("rendered payload empty")
	}
	p2, err := ParseQRIS(rendered)
	if err != nil {
		t.Fatalf("re-parse failed: %v", err)
	}
	if p2.MerchantName != p.MerchantName {
		t.Errorf("merchant name changed on roundtrip: %q -> %q", p.MerchantName, p2.MerchantName)
	}
}
