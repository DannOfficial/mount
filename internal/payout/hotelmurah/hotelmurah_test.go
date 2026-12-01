package hotelmurah

import (
	"encoding/json"
	"testing"
)

func TestParseProducts(t *testing.T) {
	fixture := `{"status":"1","data":{"daftar_product":[{"id":"24","harga_jual":"10000","harga_admin":"1000","nama_produk":"GoPay 10.000","provider_aktif":"78","enable":"1"},{"id":"8075","harga_jual":"3800","harga_admin":"","nama_produk":"16 Token","provider_aktif":"79","enable":""}]},"csrf":"abc"}`
	var parsed productsResponse
	if err := json.Unmarshal([]byte(fixture), &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if parsed.Status != "1" {
		t.Fatalf("status = %s", parsed.Status)
	}
	if len(parsed.Data.Products) != 2 {
		t.Fatalf("products = %d", len(parsed.Data.Products))
	}
	if parsed.Data.Products[0].ID != "24" || parsed.Data.Products[0].Price != "10000" {
		t.Fatalf("first product parsed wrong: %+v", parsed.Data.Products[0])
	}
}

func TestParseInt(t *testing.T) {
	if parseInt("10000") != 10000 {
		t.Fatalf("parseInt 10000 failed")
	}
	if parseInt("") != 0 {
		t.Fatalf("parseInt empty failed")
	}
	if parseInt("10a0") != 0 {
		t.Fatalf("parseInt non numeric should be 0")
	}
}
