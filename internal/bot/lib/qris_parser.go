package lib

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

type QRISTag string

const (
	QRISPayloadFormatIndicator QRISTag = "00"
	QRISPointOfInitiation      QRISTag = "01"
	QRISMerchantAccount        QRISTag = "02"
	QRISMerchantCategoryCode   QRISTag = "52"
	QRISTransactionCurrency    QRISTag = "53"
	QRISTransactionAmount      QRISTag = "54"
	QRISTipOrConvenience       QRISTag = "55"
	QRISValueOfConvenience     QRISTag = "56"
	QRISCountryCode            QRISTag = "58"
	QRISMerchantName           QRISTag = "59"
	QRISMerchantCity           QRISTag = "60"
	QRISPostalCode             QRISTag = "61"
	QRISAdditionalData         QRISTag = "62"
	QRISCRC                    QRISTag = "63"
	QRISMerchantCriteria       QRISTag = "99"
)

type QRISParsed struct {
	Raw                      string                        `json:"raw"`
	Valid                    bool                          `json:"valid"`
	CRCValid                 bool                          `json:"crc_valid"`
	PayloadFormat            string                        `json:"payload_format,omitempty"`
	PointOfInitiation        string                        `json:"point_of_initiation,omitempty"`
	IsDynamic                bool                          `json:"is_dynamic"`
	PAN                      string                        `json:"pan,omitempty"`
	NMID                     string                        `json:"nmid,omitempty"`
	MerchantID               string                        `json:"merchant_id,omitempty"`
	Issuer                   string                        `json:"issuer,omitempty"`
	MerchantName             string                        `json:"merchant_name,omitempty"`
	MerchantCity             string                        `json:"merchant_city,omitempty"`
	PostalCode               string                        `json:"postal_code,omitempty"`
	CountryCode              string                        `json:"country_code,omitempty"`
	MerchantCategoryCode     string                        `json:"merchant_category_code,omitempty"`
	TransactionCurrency      string                        `json:"transaction_currency,omitempty"`
	TransactionCurrencyAlpha string                        `json:"transaction_currency_alpha,omitempty"`
	TransactionAmount        float64                       `json:"transaction_amount,omitempty"`
	HasAmount                bool                          `json:"has_amount,omitempty"`
	TipOrConvenience         string                        `json:"tip_or_convenience,omitempty"`
	ValueOfConvenience       string                        `json:"value_of_convenience,omitempty"`
	MerchantCriteria         string                        `json:"merchant_criteria,omitempty"`
	AdditionalData           map[string]string             `json:"additional_data,omitempty"`
	Tags                     map[QRISTag]string            `json:"tags,omitempty"`
	SubTags                  map[QRISTag]map[string]string `json:"sub_tags,omitempty"`
	Warnings                 []string                      `json:"warnings,omitempty"`
}

var qrisCurrencyCodes = map[string]string{
	"360": "IDR",
	"840": "USD",
	"978": "EUR",
	"036": "AUD",
	"392": "JPY",
	"702": "SGD",
	"458": "MYR",
	"764": "THB",
}

func ParseQRIS(raw string) (*QRISParsed, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("payload QRIS kosong")
	}
	if !utf8.ValidString(raw) {
		return nil, errors.New("payload QRIS bukan UTF-8 valid")
	}
	out := &QRISParsed{
		Raw:            raw,
		Tags:           map[QRISTag]string{},
		SubTags:        map[QRISTag]map[string]string{},
		AdditionalData: map[string]string{},
	}
	body := raw
	for len(body) >= 4 {
		tag := body[:2]
		lengthStr := body[2:4]
		length, err := strconv.Atoi(lengthStr)
		if err != nil || length < 0 || length > 99 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("tag %s: panjang tidak valid (%q)", tag, lengthStr))
			break
		}
		if len(body) < 4+length {
			out.Warnings = append(out.Warnings, fmt.Sprintf("tag %s: value terpotong (butuh %d byte, sisa %d)", tag, length, len(body)-4))
			break
		}
		value := body[4 : 4+length]
		body = body[4+length:]
		out.Tags[QRISTag(tag)] = value
		switch QRISTag(tag) {
		case QRISPayloadFormatIndicator:
			out.PayloadFormat = value
		case QRISPointOfInitiation:
			out.PointOfInitiation = value
			out.IsDynamic = value == "12"
		case QRISMerchantAccount:
			subs, warns := parseQRISSubTags(value)
			out.SubTags[QRISTag(tag)] = subs
			if pan := subs["00"]; pan != "" {
				out.PAN = pan
			}
			if nmid := subs["01"]; nmid != "" {
				out.NMID = nmid
			}
			if mid := subs["02"]; mid != "" {
				out.MerchantID = mid
			}
			if iss := subs["03"]; iss != "" {
				out.Issuer = iss
			}
			out.Warnings = append(out.Warnings, warns...)
		case QRISMerchantCategoryCode:
			out.MerchantCategoryCode = value
		case QRISTransactionCurrency:
			out.TransactionCurrency = value
			out.TransactionCurrencyAlpha = qrisCurrencyCodes[value]
		case QRISTransactionAmount:
			if amt, err := strconv.ParseFloat(value, 64); err == nil {
				out.TransactionAmount = amt
				out.HasAmount = true
			} else {
				out.Warnings = append(out.Warnings, fmt.Sprintf("tag 54: jumlah tidak valid (%q)", value))
			}
		case QRISTipOrConvenience:
			out.TipOrConvenience = value
		case QRISValueOfConvenience:
			out.ValueOfConvenience = value
		case QRISCountryCode:
			out.CountryCode = value
		case QRISMerchantName:
			out.MerchantName = value
		case QRISMerchantCity:
			out.MerchantCity = value
		case QRISPostalCode:
			out.PostalCode = value
		case QRISAdditionalData:
			subs, warns := parseQRISSubTags(value)
			out.SubTags[QRISTag(tag)] = subs
			for k, v := range subs {
				out.AdditionalData[k] = v
			}
			out.Warnings = append(out.Warnings, warns...)
		case QRISMerchantCriteria:
			out.MerchantCriteria = value
		case QRISCRC:
			crcPos := strings.LastIndex(raw, "6304")
			if crcPos > 0 {
				computed := qrisCRC16MODBUS(raw[:crcPos+4])
				out.CRCValid = strings.EqualFold(computed, value)
				if !out.CRCValid {
					out.Warnings = append(out.Warnings, fmt.Sprintf("CRC tidak cocok: diharapkan %s, ditemukan %s", computed, value))
				}
			}
		}
	}
	out.Valid = out.PayloadFormat != "" && out.MerchantName != "" && out.MerchantCity != "" && out.CountryCode != ""
	if !out.Valid && len(out.Tags) > 0 {
		out.Warnings = append(out.Warnings, "field wajib (00/52/58/59/60/63) tidak lengkap")
	}
	return out, nil
}
func parseQRISSubTags(value string) (map[string]string, []string) {
	out := map[string]string{}
	var warns []string
	for len(value) >= 4 {
		tag := value[:2]
		length, err := strconv.Atoi(value[2:4])
		if err != nil || length < 0 || length > 99 {
			warns = append(warns, fmt.Sprintf("sub-tag %s: panjang tidak valid", tag))
			break
		}
		if len(value) < 4+length {
			warns = append(warns, fmt.Sprintf("sub-tag %s: value terpotong", tag))
			break
		}
		out[tag] = value[4 : 4+length]
		value = value[4+length:]
	}
	return out, warns
}
func qrisCRC16MODBUS(s string) string {
	crc := uint16(0xFFFF)
	for i := 0; i < len(s); i++ {
		crc ^= uint16(s[i])
		for j := 0; j < 8; j++ {
			if crc&0x0001 != 0 {
				crc = (crc >> 1) ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return fmt.Sprintf("%04X", crc)
}
func qrisCRC16CCITT(s string) string {
	crc := uint16(0xFFFF)
	for i := 0; i < len(s); i++ {
		crc ^= uint16(s[i]) << 8
		for j := 0; j < 8; j++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return fmt.Sprintf("%04X", crc)
}
func QRISVerifyCRC(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	crcPos := strings.LastIndex(raw, "6304")
	if crcPos <= 0 {
		return "", false
	}
	expected := strings.ToUpper(raw[crcPos+4:])
	body := raw[:crcPos+4]
	if modbus := qrisCRC16MODBUS(body); modbus == expected {
		return "MODBUS", true
	}
	if ccitt := qrisCRC16CCITT(body); ccitt == expected {
		return "CCITT-FALSE", true
	}
	return "", false
}
func QRISFormat(p *QRISParsed) string {
	if p == nil {
		return "Payload QRIS tidak tersedia."
	}
	var b strings.Builder
	b.WriteString("*QRIS PARSED*\n")
	fmt.Fprintf(&b, "Valid: %v\n", p.Valid)
	fmt.Fprintf(&b, "CRC valid: %v\n", p.CRCValid)
	if p.IsDynamic {
		b.WriteString("Tipe: dinamis\n")
	} else {
		b.WriteString("Tipe: statis\n")
	}
	if p.MerchantName != "" {
		fmt.Fprintf(&b, "Merchant: %s\n", p.MerchantName)
	}
	if p.MerchantCity != "" {
		fmt.Fprintf(&b, "Kota: %s\n", p.MerchantCity)
	}
	if p.PostalCode != "" {
		fmt.Fprintf(&b, "Kodepos: %s\n", p.PostalCode)
	}
	if p.CountryCode != "" {
		fmt.Fprintf(&b, "Negara: %s\n", p.CountryCode)
	}
	if p.MerchantCategoryCode != "" {
		fmt.Fprintf(&b, "MCC: %s\n", p.MerchantCategoryCode)
	}
	if p.PAN != "" {
		fmt.Fprintf(&b, "PAN: %s\n", p.PAN)
	}
	if p.NMID != "" {
		fmt.Fprintf(&b, "NMID: %s\n", p.NMID)
	}
	if p.MerchantID != "" {
		fmt.Fprintf(&b, "Merchant ID: %s\n", p.MerchantID)
	}
	if p.Issuer != "" {
		fmt.Fprintf(&b, "Issuer: %s\n", p.Issuer)
	}
	if p.HasAmount {
		fmt.Fprintf(&b, "Nominal: %.2f %s\n", p.TransactionAmount, p.TransactionCurrencyAlpha)
	}
	if p.MerchantCriteria != "" {
		fmt.Fprintf(&b, "Kriteria merchant: %s\n", p.MerchantCriteria)
	}
	if len(p.AdditionalData) > 0 {
		b.WriteString("Data tambahan:\n")
		for k, v := range p.AdditionalData {
			fmt.Fprintf(&b, "  %s: %s\n", k, v)
		}
	}
	if len(p.Warnings) > 0 {
		fmt.Fprintf(&b, "Peringatan: %s\n", strings.Join(p.Warnings, "; "))
	}
	return b.String()
}
func QRISRenderBytes(p *QRISParsed) string {
	if p == nil || len(p.Tags) == 0 {
		return ""
	}
	var b strings.Builder
	for _, tag := range qrisSortedTagKeys(p.Tags) {
		value := p.Tags[tag]
		fmt.Fprintf(&b, "%s%02d%s", tag, len(value), value)
	}
	body := b.String() + "6304"
	crc := qrisCRC16MODBUS(body)
	return body + crc
}
func qrisSortedTagKeys(tags map[QRISTag]string) []QRISTag {
	keys := make([]QRISTag, 0, len(tags))
	for k := range tags {
		if k == QRISCRC {
			continue
		}
		keys = append(keys, k)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			ai, _ := strconv.Atoi(string(keys[i]))
			aj, _ := strconv.Atoi(string(keys[j]))
			if aj < ai {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}
func hex2bytes(s string) ([]byte, error) {
	return hex.DecodeString(s)
}
func ParseQRISFromHex(hexStr string) (*QRISParsed, error) {
	b, err := hex2bytes(strings.TrimSpace(hexStr))
	if err != nil {
		return nil, fmt.Errorf("hex decode gagal: %w", err)
	}
	return ParseQRIS(string(b))
}
