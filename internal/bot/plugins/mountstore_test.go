package plugins

import (
	"testing"

	"mountstore/internal/bot/bridge"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

// TestRegisterMountStoreCommands memastikan semua perintah store bot
// terdaftar dan query bridge bekerja terhadap schema mount_store.db.
func TestRegisterMountStoreCommands(t *testing.T) {
	br, err := bridge.Open("../../../storage/mount_store.db")
	if err != nil {
		t.Skipf("database store tidak tersedia: %v", err)
	}
	defer br.Close()
	SetMountStore(br)

	r := commands.NewRegistry(".")
	registerMountStore(&core.App{}, r)

	want := []string{
		"produk", "item", "kategori", "beli", "statistik", "stok",
		"setstok", "setharga", "produkon", "produkoff", "order",
		"invoice", "konfirmasi", "cancelorder", "selesaikan",
	}
	for _, name := range want {
		if _, ok := r.Get(name); !ok {
			t.Errorf("perintah %q tidak terdaftar", name)
		}
	}

	// Query bridge harus berhasil terhadap schema nyata.
	if _, _, err := br.SearchProducts("", 1, 5, false); err != nil {
		t.Errorf("SearchProducts: %v", err)
	}
	if _, err := br.StoreStats(); err != nil {
		t.Errorf("StoreStats: %v", err)
	}
	if _, err := br.Categories(); err != nil {
		t.Errorf("Categories: %v", err)
	}
	if _, err := br.LowStock(10); err != nil {
		t.Errorf("LowStock: %v", err)
	}
	if _, err := br.RecentOrders("", 5); err != nil {
		t.Errorf("RecentOrders: %v", err)
	}
}
