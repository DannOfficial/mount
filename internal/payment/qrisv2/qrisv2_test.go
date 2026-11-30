package qrisv2

import (
	"fmt"
	"strings"
	"testing"
)

const sampleBase = "00020101021126480014ID.CO.QRIS.WWW011936400052812345678900203UKN51470014ID.CO.QRIS.WWW01183640001234567890120203UMI5204482953033605802ID5922AASTARPLASTIC SURABAYA6008SURABAYA6105601986209010503UMI6304BBC1"

func TestBuildDynamic(t *testing.T) {
	payload, err := BuildDynamic(sampleBase, 50000)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	fmt.Println("PAYLOAD:", payload)
	if !strings.Contains(payload, "540550000") {
		t.Fatalf("amount tag 54 missing/wrong: want 540550000")
	}
	crcFunc, ok := DetectCRC(sampleBase)
	if !ok {
		t.Fatalf("CRC algorithm not detected from sample")
	}
	body, expected := splitCRC(payload)
	if crcFunc(body) != expected {
		t.Fatalf("CRC mismatch")
	}
	name, city := MerchantName(sampleBase)
	fmt.Println("MERCHANT:", name, "|", city)
	if name != "AASTARPLASTIC SURABAYA" || city != "SURABAYA" {
		t.Fatalf("merchant parse wrong")
	}
}
