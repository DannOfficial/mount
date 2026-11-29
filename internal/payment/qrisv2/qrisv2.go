package qrisv2

import (
	"fmt"
	"strconv"
	"strings"
)

type tlv struct {
	tag   string
	value string
}

func DetectCRC(base string) (func(string) string, bool) {
	body, expected := splitCRC(base)
	if body == "" {
		return crc16CCITT, false
	}
	if crc16CCITT(body) == expected {
		return crc16CCITT, true
	}
	if crc16Modbus(body) == expected {
		return crc16Modbus, true
	}
	return crc16CCITT, false
}
func splitCRC(raw string) (string, string) {
	index := strings.LastIndex(raw, "6304")
	if index < 0 {
		return "", ""
	}
	return raw[:index+4], strings.ToUpper(raw[index+4:])
}
func parseTLV(raw string) []tlv {
	var tags []tlv
	for len(raw) >= 4 {
		tag := raw[:2]
		length, err := strconv.Atoi(raw[2:4])
		if err != nil || length < 0 || len(raw) < 4+length {
			return tags
		}
		tags = append(tags, tlv{tag: tag, value: raw[4 : 4+length]})
		raw = raw[4+length:]
	}
	return tags
}
func renderTLV(tags []tlv) string {
	var builder strings.Builder
	for _, item := range tags {
		builder.WriteString(item.tag)
		builder.WriteString(fmt.Sprintf("%02d", len(item.value)))
		builder.WriteString(item.value)
	}
	return builder.String()
}
func BuildDynamic(base string, amount int64) (string, error) {
	base = strings.TrimSpace(base)
	if len(base) < 20 {
		return "", fmt.Errorf("string QRIS dasar terlalu pendek")
	}
	if amount <= 0 {
		return "", fmt.Errorf("nominal QRIS harus lebih dari 0")
	}
	crcFunc, _ := DetectCRC(base)
	tags := parseTLV(base)
	hasFormat := false
	for _, item := range tags {
		if item.tag == "00" {
			hasFormat = true
		}
	}
	filtered := make([]tlv, 0, len(tags)+3)
	if !hasFormat {
		filtered = append(filtered, tlv{tag: "00", value: "01"})
	}
	for _, item := range tags {
		switch item.tag {
		case "63", "54":
			continue
		case "01":
			filtered = append(filtered, item)
		default:
			filtered = append(filtered, item)
		}
	}
	amountText := strconv.FormatInt(amount, 10)
	rebuilt := renderTLV(filtered)
	rebuilt += "54" + fmt.Sprintf("%02d", len(amountText)) + amountText
	rebuilt += "6304"
	return rebuilt + crcFunc(rebuilt), nil
}
func MerchantName(base string) (name, city string) {
	for _, item := range parseTLV(strings.TrimSpace(base)) {
		switch item.tag {
		case "59":
			name = strings.TrimSpace(item.value)
		case "60":
			city = strings.TrimSpace(item.value)
		}
	}
	return name, city
}
func crc16CCITT(s string) string {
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
func crc16Modbus(s string) string {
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
