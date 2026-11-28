// Package lib — QRIS geocoder & location resolver.
//
// This is a faithful Go port of upload/qris-geocoding.js. The JS module
// exposes four exported functions and four exported lookup tables:
//
//	resolveLocation(parsedQRIS)   // Promise<LocationResult>
//	reverseGeocode(lat, lng)      // Promise<Address|null>
//	forwardGeocode(query)         // Promise<ForwardResult|null>
//	POSTAL_DB, CITY_COORDS, ACQUIRER_CODES, MERCHANT_CRITERIA
//
// The Go port preserves the same behavior, table values, lookup order, and
// fallback chain. Nominatim requests use the same User-Agent and timeout as
// the JS version ("QRMerchantTracker/1.0", 5s) so traffic is consistent.
//
// Note: the JS source as uploaded had its `:` and `,` tokens stripped by a
// formatter mishap (e.g. `'10110' { lat -6.1685, lng 106.8342, city '...' }`
// instead of `{ lat: -6.1685, lng: 106.8342, city: '...' }`). The values
// themselves are intact, so the Go port reproduces them exactly.
package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// PostalRecord is one row of the Indonesia postal-code -> coordinate
// database, mirroring the JS POSTAL_DB entry shape.
type PostalRecord struct {
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	City     string  `json:"city"`
	Province string  `json:"province"`
	District string  `json:"district"`
}

// CityCoord is one row of the city-name -> coordinate database.
type CityCoord struct {
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	Province string  `json:"province"`
}

// AcquirerCode maps a bank/e-wallet BIN or NMID-derived code to its label.
type AcquirerCode struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// MerchantCriteria maps the UMI/UKE/UME/UBE aggregate to its label + MDR.
type MerchantCriteria struct {
	Name string `json:"name"`
	Desc string `json:"desc"`
	MDR  string `json:"mdr"`
}

// QRISGeocodeInput is the subset of QRISParsed the geocoder consumes. Using a
// narrow interface keeps the geocoder decoupled from the parser internals so
// callers can pass any struct that satisfies it.
type QRISGeocodeInput interface {
	GetPostalCode() string
	GetMerchantCity() string
	GetNMID() string
	GetPAN() string
	GetMerchantCriteria() string
	GetMerchantName() string
}

// qrisGeocodeAdapter lets *QRISParsed satisfy QRISGeocodeInput without the
// parser depending on the geocoder interface. The methods are defined here
// (geocoder package) so the parser stays self-contained.
func (p *QRISParsed) GetPostalCode() string       { return p.PostalCode }
func (p *QRISParsed) GetMerchantCity() string     { return p.MerchantCity }
func (p *QRISParsed) GetNMID() string             { return p.NMID }
func (p *QRISParsed) GetPAN() string              { return p.PAN }
func (p *QRISParsed) GetMerchantCriteria() string { return p.MerchantCriteria }
func (p *QRISParsed) GetMerchantName() string     { return p.MerchantName }

// Coordinates is the lat/lng pair returned by every lookup path.
type Coordinates struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Address mirrors the JS reverse-geocode Address shape.
type Address struct {
	DisplayName string                 `json:"displayName"`
	Road        string                 `json:"road"`
	Village     string                 `json:"village"`
	District    string                 `json:"district"`
	City        string                 `json:"city"`
	State       string                 `json:"state"`
	Postcode    string                 `json:"postcode"`
	Country     string                 `json:"country"`
	Raw         map[string]interface{} `json:"raw"`
}

// ForwardResult mirrors the JS forward-geocode return value.
type ForwardResult struct {
	Lat     float64  `json:"lat"`
	Lng     float64  `json:"lng"`
	Address *Address `json:"address"`
}

// LocationResult mirrors the JS resolveLocation() result.
type LocationResult struct {
	Coordinates      *Coordinates      `json:"coordinates"`
	Address          *Address          `json:"address"`
	PostalInfo       *PostalRecord     `json:"postalInfo"`
	CityInfo         *CityCoord        `json:"cityInfo"`
	Province         string            `json:"province"`
	Country          string            `json:"country"`
	Source           string            `json:"source"`
	Confidence       string            `json:"confidence"`
	AcquirerInfo     *AcquirerCode     `json:"acquirerInfo"`
	MerchantCriteria *MerchantCriteria `json:"merchantCriteria"`
	FullAddress      string            `json:"fullAddress"`
	MapURL           string            `json:"mapUrl"`
}

// PostalDB is the Indonesia postal code -> coordinate lookup, mirroring the
// JS POSTAL_DB constant.
var PostalDB = map[string]PostalRecord{
	"10110": {-6.1685, 106.8342, "Jakarta Pusat", "DKI Jakarta", "Gambir"},
	"10120": {-6.1754, 106.8272, "Jakarta Pusat", "DKI Jakarta", "Gambir"},
	"10210": {-6.1614, 106.8106, "Jakarta Pusat", "DKI Jakarta", "Tanah Abang"},
	"10310": {-6.1488, 106.8451, "Jakarta Pusat", "DKI Jakarta", "Menteng"},
	"10510": {-6.1862, 106.8456, "Jakarta Pusat", "DKI Jakarta", "Senen"},
	"11110": {-6.1290, 106.7351, "Jakarta Barat", "DKI Jakarta", "Cengkareng"},
	"12110": {-6.2615, 106.7812, "Jakarta Selatan", "DKI Jakarta", "Kebayoran Baru"},
	"12310": {-6.2388, 106.7988, "Jakarta Selatan", "DKI Jakarta", "Kebayoran Lama"},
	"12430": {-6.2846, 106.8439, "Jakarta Selatan", "DKI Jakarta", "Cilandak"},
	"12950": {-6.2382, 106.8531, "Jakarta Selatan", "DKI Jakarta", "Pancoran"},
	"13210": {-6.2174, 106.9000, "Jakarta Timur", "DKI Jakarta", "Jatinegara"},
	"14120": {-6.1214, 106.8906, "Jakarta Utara", "DKI Jakarta", "Kelapa Gading"},
	"15111": {-6.2985, 106.6517, "Tangerang", "Banten", "Ciledug"},
	"15310": {-6.2270, 106.6314, "Tangerang", "Banten", "Tangerang"},
	"15413": {-6.3033, 106.6531, "Tangerang Selatan", "Banten", "Pamulang"},
	"16110": {-6.5880, 106.7506, "Bogor", "Jawa Barat", "Bogor Tengah"},
	"16411": {-6.4912, 106.8530, "Depok", "Jawa Barat", "Pancoran Mas"},
	"17112": {-6.2490, 106.9892, "Bekasi", "Jawa Barat", "Bekasi Timur"},
	"20111": {3.5952, 98.6722, "Medan", "Sumatera Utara", "Medan Kota"},
	"20228": {3.5614, 98.6508, "Medan", "Sumatera Utara", "Medan Helvetia"},
	"24111": {2.9583, 99.0508, "Pematang Siantar", "Sumatera Utara", "Siantar Timur"},
	"25111": {-0.9492, 100.3543, "Padang", "Sumatera Barat", "Padang Selatan"},
	"26111": {-0.5023, 101.4475, "Pekanbaru", "Riau", "Pekanbaru Kota"},
	"28111": {1.7713, 104.0137, "Tanjung Pinang", "Kepulauan Riau", "Tanjung Pinang Kota"},
	"29111": {-1.6000, 103.6167, "Jambi", "Jambi", "Jambi Selatan"},
	"30111": {-2.9909, 104.7566, "Palembang", "Sumatera Selatan", "Ilir Timur I"},
	"34111": {-3.7954, 102.2590, "Bengkulu", "Bengkulu", "Ratu Agung"},
	"35111": {-5.4297, 105.2623, "Bandar Lampung", "Lampung", "Tanjung Karang Pusat"},
	"40111": {-6.9147, 107.6098, "Bandung", "Jawa Barat", "Bandung Wetan"},
	"40264": {-6.8897, 107.5859, "Bandung", "Jawa Barat", "Coblong"},
	"41111": {-6.7063, 108.5570, "Cirebon", "Jawa Barat", "Kesambi"},
	"42111": {-6.7176, 106.6319, "Sukabumi", "Jawa Barat", "Cikole"},
	"45111": {-6.3080, 107.3067, "Karawang", "Jawa Barat", "Karawang Barat"},
	"50111": {-6.9666, 110.4196, "Semarang", "Jawa Tengah", "Semarang Tengah"},
	"51111": {-6.8885, 109.6753, "Tegal", "Jawa Tengah", "Tegal Barat"},
	"53111": {-7.4214, 109.2338, "Purwokerto", "Jawa Tengah", "Purwokerto Selatan"},
	"55111": {-7.7956, 110.3695, "Yogyakarta", "DI Yogyakarta", "Kraton"},
	"55281": {-7.7713, 110.3616, "Yogyakarta", "DI Yogyakarta", "Gondokusuman"},
	"57111": {-7.5701, 110.8259, "Surakarta", "Jawa Tengah", "Laweyan"},
	"60111": {-7.2575, 112.7521, "Surabaya", "Jawa Timur", "Genteng"},
	"60272": {-7.2689, 112.7454, "Surabaya", "Jawa Timur", "Wonokromo"},
	"61111": {-7.4522, 112.7180, "Sidoarjo", "Jawa Timur", "Sidoarjo"},
	"65111": {-7.9780, 112.6309, "Malang", "Jawa Timur", "Klojen"},
	"68111": {-7.1614, 113.7222, "Sumenep", "Jawa Timur", "Sumenep"},
	"70111": {-3.3194, 114.5910, "Banjarmasin", "Kalimantan Selatan", "Banjarmasin Tengah"},
	"75111": {-0.0263, 109.3425, "Pontianak", "Kalimantan Barat", "Pontianak Selatan"},
	"76111": {-1.2379, 116.8529, "Balikpapan", "Kalimantan Timur", "Balikpapan Selatan"},
	"80111": {-8.6500, 115.2167, "Denpasar", "Bali", "Denpasar Selatan"},
	"80361": {-8.7183, 115.1698, "Badung", "Bali", "Kuta"},
	"83111": {-8.5830, 116.1162, "Mataram", "NTB", "Ampenan"},
	"85111": {-10.1772, 123.6070, "Kupang", "NTT", "Kelapa Lima"},
	"90111": {-5.1477, 119.4327, "Makassar", "Sulawesi Selatan", "Ujung Pandang"},
	"90221": {-5.1338, 119.4098, "Makassar", "Sulawesi Selatan", "Tamalate"},
	"91111": {-3.9675, 122.5148, "Kendari", "Sulawesi Tenggara", "Kendari"},
	"92111": {-5.3364, 119.4088, "Gowa", "Sulawesi Selatan", "Somba Opu"},
	"92113": {-5.3116, 119.4553, "Gowa", "Sulawesi Selatan", "Somba Opu Batangkaluku"},
	"92171": {-5.4072, 119.5367, "Gowa", "Sulawesi Selatan", "Pallangga"},
	"93111": {-0.8974, 119.8714, "Palu", "Sulawesi Tengah", "Palu Timur"},
	"94111": {0.5412, 123.0640, "Gorontalo", "Gorontalo", "Kota Tengah"},
	"95111": {1.4748, 124.8421, "Manado", "Sulawesi Utara", "Wenang"},
	"96111": {-2.9897, 104.7566, "Luwuk", "Sulawesi Tengah", "Luwuk"},
	"97111": {-3.6954, 128.1814, "Ambon", "Maluku", "Sirimau"},
	"99111": {-2.5337, 140.7183, "Jayapura", "Papua", "Jayapura Utara"},
}

// CityCoords is the Indonesia city-name -> coordinate lookup, mirroring the
// JS CITY_COORDS constant. Keys are upper-cased city names.
var CityCoords = map[string]CityCoord{
	"JAKARTA":         {-6.2088, 106.8456, "DKI Jakarta"},
	"JAKARTA PUSAT":   {-6.1685, 106.8342, "DKI Jakarta"},
	"JAKARTA SELATAN": {-6.2615, 106.7812, "DKI Jakarta"},
	"JAKARTA BARAT":   {-6.1290, 106.7351, "DKI Jakarta"},
	"JAKARTA TIMUR":   {-6.2174, 106.9000, "DKI Jakarta"},
	"JAKARTA UTARA":   {-6.1214, 106.8906, "DKI Jakarta"},
	"BANDUNG":         {-6.9147, 107.6098, "Jawa Barat"},
	"SURABAYA":        {-7.2575, 112.7521, "Jawa Timur"},
	"SEMARANG":        {-6.9666, 110.4196, "Jawa Tengah"},
	"MEDAN":           {3.5952, 98.6722, "Sumatera Utara"},
	"MAKASSAR":        {-5.1477, 119.4327, "Sulawesi Selatan"},
	"PALEMBANG":       {-2.9909, 104.7566, "Sumatera Selatan"},
	"DENPASAR":        {-8.6500, 115.2167, "Bali"},
	"YOGYAKARTA":      {-7.7956, 110.3695, "DI Yogyakarta"},
	"MALANG":          {-7.9780, 112.6309, "Jawa Timur"},
	"BOGOR":           {-6.5880, 106.7506, "Jawa Barat"},
	"DEPOK":           {-6.4912, 106.8530, "Jawa Barat"},
	"TANGERANG":       {-6.2270, 106.6314, "Banten"},
	"BEKASI":          {-6.2490, 106.9892, "Jawa Barat"},
	"PONTIANAK":       {-0.0263, 109.3425, "Kalimantan Barat"},
	"BALIKPAPAN":      {-1.2379, 116.8529, "Kalimantan Timur"},
	"SAMARINDA":       {-0.4948, 117.1436, "Kalimantan Timur"},
	"BANJARMASIN":     {-3.3194, 114.5910, "Kalimantan Selatan"},
	"MANADO":          {1.4748, 124.8421, "Sulawesi Utara"},
	"PALU":            {-0.8974, 119.8714, "Sulawesi Tengah"},
	"KENDARI":         {-3.9675, 122.5148, "Sulawesi Tenggara"},
	"GORONTALO":       {0.5412, 123.0640, "Gorontalo"},
	"PADANG":          {-0.9492, 100.3543, "Sumatera Barat"},
	"PEKANBARU":       {0.5071, 101.4478, "Riau"},
	"JAMBI":           {-1.6000, 103.6167, "Jambi"},
	"BENGKULU":        {-3.7954, 102.2590, "Bengkulu"},
	"LAMPUNG":         {-5.4297, 105.2623, "Lampung"},
	"BANDAR LAMPUNG":  {-5.4297, 105.2623, "Lampung"},
	"MATARAM":         {-8.5830, 116.1162, "NTB"},
	"KUPANG":          {-10.1772, 123.6070, "NTT"},
	"AMBON":           {-3.6954, 128.1814, "Maluku"},
	"JAYAPURA":        {-2.5337, 140.7183, "Papua"},
	"SOLO":            {-7.5701, 110.8259, "Jawa Tengah"},
	"SURAKARTA":       {-7.5701, 110.8259, "Jawa Tengah"},
	"CIREBON":         {-6.7063, 108.5570, "Jawa Barat"},
	"SUKABUMI":        {-6.7176, 106.6319, "Jawa Barat"},
	"GOWA":            {-5.3364, 119.4088, "Sulawesi Selatan"},
	"SUNGGUMINASA":    {-5.3116, 119.4553, "Sulawesi Selatan"},
	"BATANGKALUKU":    {-5.3116, 119.4553, "Sulawesi Selatan"},
	"SIDOARJO":        {-7.4522, 112.7180, "Jawa Timur"},
	"GRESIK":          {-7.1564, 112.6510, "Jawa Timur"},
	"PURWOKERTO":      {-7.4214, 109.2338, "Jawa Tengah"},
	"TEGAL":           {-6.8885, 109.6753, "Jawa Tengah"},
	"KARAWANG":        {-6.3080, 107.3067, "Jawa Barat"},
	"SERANG":          {-6.1103, 106.1533, "Banten"},
	"CILEGON":         {-6.0023, 105.9653, "Banten"},
	"TASIKMALAYA":     {-7.3274, 108.2207, "Jawa Barat"},
	"GARUT":           {-7.2167, 107.9000, "Jawa Barat"},
	"MAGELANG":        {-7.4797, 110.2177, "Jawa Tengah"},
	"KLATEN":          {-7.7056, 110.6042, "Jawa Tengah"},
	"KUDUS":           {-6.8048, 110.8405, "Jawa Tengah"},
	"PEKALONGAN":      {-6.8885, 109.6753, "Jawa Tengah"},
	"BATU":            {-7.8696, 112.5263, "Jawa Timur"},
	"KEDIRI":          {-7.8160, 112.0126, "Jawa Timur"},
	"JEMBER":          {-8.1724, 113.6867, "Jawa Timur"},
	"MOJOKERTO":       {-7.4707, 112.4340, "Jawa Timur"},
	"MADIUN":          {-7.6299, 111.5300, "Jawa Timur"},
	"PROBOLINGGO":     {-7.7543, 113.2159, "Jawa Timur"},
	"PASURUAN":        {-7.6453, 112.9075, "Jawa Timur"},
	"BLITAR":          {-8.0954, 112.1611, "Jawa Timur"},
	"PALANGKARAYA":    {-2.2136, 113.9108, "Kalimantan Tengah"},
	"PANGKALPINANG":   {-2.1316, 106.1137, "Bangka Belitung"},
	"BANDA ACEH":      {5.5483, 95.3238, "Aceh"},
	"LHOKSEUMAWE":     {5.1801, 97.1507, "Aceh"},
	"BATAM":           {1.0456, 104.0305, "Kepulauan Riau"},
	"TANJUNGPINANG":   {0.9179, 104.4615, "Kepulauan Riau"},
	"SORONG":          {-0.8762, 131.2870, "Papua Barat"},
	"TERNATE":         {0.7900, 127.3800, "Maluku Utara"},
	"MAMUJU":          {-2.6803, 118.8885, "Sulawesi Barat"},
	"PARE-PARE":       {-4.0135, 119.6255, "Sulawesi Selatan"},
	"PALOPO":          {-2.9924, 120.1969, "Sulawesi Selatan"},
	"MAROS":           {-5.0089, 119.5723, "Sulawesi Selatan"},
	"TAKALAR":         {-5.4100, 119.4700, "Sulawesi Selatan"},
	"BONE":            {-4.5400, 120.3300, "Sulawesi Selatan"},
	"BULUKUMBA":       {-5.5528, 120.2054, "Sulawesi Selatan"},
	"SINJAI":          {-5.1237, 120.2467, "Sulawesi Selatan"},
	"WAJO":            {-4.0585, 120.1733, "Sulawesi Selatan"},
	"PINRANG":         {-3.7858, 119.6523, "Sulawesi Selatan"},
	"ENREKANG":        {-3.5622, 119.7856, "Sulawesi Selatan"},
	"BANTAENG":        {-5.5468, 119.9508, "Sulawesi Selatan"},
	"JENEPONTO":       {-5.5448, 119.7013, "Sulawesi Selatan"},
	"PANGKEP":         {-4.8200, 119.5600, "Sulawesi Selatan"},
	"BARRU":           {-4.3856, 119.6225, "Sulawesi Selatan"},
	"SOPPENG":         {-4.3400, 120.0000, "Sulawesi Selatan"},
	"SELAYAR":         {-6.0786, 120.5013, "Sulawesi Selatan"},
	"LUWU":            {-3.0300, 120.1700, "Sulawesi Selatan"},
	"TANA TORAJA":     {-3.0571, 119.8480, "Sulawesi Selatan"},
}

// AcquirerCodes maps the 4-digit bank/e-wallet BIN or NMID-derived code to
// its label, mirroring the JS ACQUIRER_CODES constant.
var AcquirerCodes = map[string]AcquirerCode{
	"0002": {"BRI", "Bank"},
	"0008": {"Bank Mandiri", "Bank"},
	"0009": {"BNI", "Bank"},
	"0013": {"Bank Permata", "Bank"},
	"0014": {"BCA", "Bank"},
	"0016": {"Bank Maybank Indonesia", "Bank"},
	"0019": {"Bank Panin", "Bank"},
	"0022": {"CIMB Niaga", "Bank"},
	"0026": {"Bank Mega", "Bank"},
	"0028": {"OCBC NISP", "Bank"},
	"0200": {"BNI", "Bank"},
	"0213": {"Bank BTPN", "Bank"},
	"0441": {"Bank KEB Hana", "Bank"},
	"0451": {"Bank Syariah Indonesia", "Bank"},
	"0501": {"Bank DKI", "Bank Daerah"},
	"0503": {"Bank Jateng", "Bank Daerah"},
	"0508": {"Bank Jatim", "Bank Daerah"},
	"0542": {"Bank BJB", "Bank Daerah"},
	"1002": {"BRI", "Acquiring Bank"},
	"1008": {"Bank Mandiri", "Acquiring Bank"},
	"1009": {"BNI", "Acquiring Bank"},
	"1013": {"BCA", "Acquiring Bank"},
	"1014": {"BCA (Digital)", "Acquiring Bank"},
	"1016": {"Maybank", "Acquiring Bank"},
	"1022": {"CIMB Niaga", "Acquiring Bank"},
	"1026": {"Bank Mega Digital Merchant", "Acquiring Bank"},
	"1028": {"OCBC NISP", "Acquiring Bank"},
	"1036": {"Bank Permata", "Acquiring Bank"},
	"9360": {"Dana", "E-Wallet"},
	"9370": {"OVO", "E-Wallet"},
	"9380": {"GoPay GoTo Financial", "E-Wallet"},
	"9390": {"LinkAja", "E-Wallet"},
	"9400": {"ShopeePay", "E-Wallet"},
	"9410": {"i.saku", "E-Wallet"},
}

// MerchantCriteriaDB maps UMI/UKE/UME/UBE to its label + MDR, mirroring the
// JS MERCHANT_CRITERIA constant.
var MerchantCriteriaDB = map[string]MerchantCriteria{
	"UMI": {"Usaha Mikro", "Omzet <= Rp300 juta/tahun", "0%"},
	"UKE": {"Usaha Kecil", "Omzet Rp300 juta - Rp2,5 miliar/tahun", "0.3%"},
	"UME": {"Usaha Menengah", "Omzet Rp2,5 miliar - Rp50 miliar/tahun", "0.5%"},
	"UBE": {"Usaha Besar", "Omzet >= Rp50 miliar/tahun", "0.7%"},
}

// ResolveLocation mirrors the JS resolveLocation() function: walks the
// postal-code -> city-name -> acquirer -> merchant-criteria -> reverse-geocode
// -> forward-geocode chain and assembles the LocationResult. Each step falls
// back gracefully. The ctx drives the Nominatim HTTP calls; cancel it to
// short-circuit network lookups.
func ResolveLocation(ctx context.Context, parsed QRISGeocodeInput) *LocationResult {
	if parsed == nil {
		parsed = &QRISParsed{}
	}
	result := &LocationResult{
		Country:    "Indonesia",
		Source:     "unknown",
		Confidence: "low",
	}

	// 1. Postal code lookup
	if postal := parsed.GetPostalCode(); postal != "" {
		if rec, ok := PostalDB[postal]; ok {
			result.Coordinates = &Coordinates{Lat: rec.Lat, Lng: rec.Lng}
			result.PostalInfo = &rec
			result.Province = rec.Province
			result.Source = "postal_code"
			result.Confidence = "high"
		}
	}

	// 2. City name lookup
	cityName := strings.ToUpper(strings.TrimSpace(parsed.GetMerchantCity()))
	if cityName != "" {
		if cityData, ok := CityCoords[cityName]; ok {
			rec := cityData
			result.CityInfo = &rec
			if result.Coordinates == nil {
				result.Coordinates = &Coordinates{Lat: rec.Lat, Lng: rec.Lng}
				result.Source = "city_name"
				result.Confidence = "medium"
			}
			if result.Province == "" {
				result.Province = rec.Province
			}
		}
	}

	// 3. Acquirer info from NMID
	if nmid := parsed.GetNMID(); strings.HasPrefix(nmid, "ID") && len(nmid) >= 6 {
		acqCode := nmid[2:6]
		if acq, ok := AcquirerCodes[acqCode]; ok {
			rec := acq
			result.AcquirerInfo = &rec
		}
	}

	// 4. Acquirer from PAN
	if pan := parsed.GetPAN(); len(pan) >= 4 {
		panPrefix := pan[:4]
		if acq, ok := AcquirerCodes[panPrefix]; ok {
			rec := acq
			result.AcquirerInfo = &rec
		}
	}

	// 5. Merchant criteria
	if mc := parsed.GetMerchantCriteria(); mc != "" {
		if criteria, ok := MerchantCriteriaDB[mc]; ok {
			rec := criteria
			result.MerchantCriteria = &rec
		}
	}

	// 6. Reverse geocoding via Nominatim for detailed address
	if result.Coordinates != nil {
		if detailed, err := ReverseGeocode(ctx, result.Coordinates.Lat, result.Coordinates.Lng); err == nil && detailed != nil {
			result.Address = detailed
		}
		result.MapURL = fmt.Sprintf("https://www.google.com/maps?q=%g,%g", result.Coordinates.Lat, result.Coordinates.Lng)
	}

	// 7. Forward geocoding when no coordinates yet
	if result.Coordinates == nil && cityName != "" {
		if fwd, err := ForwardGeocode(ctx, cityName+", Indonesia"); err == nil && fwd != nil {
			result.Coordinates = &Coordinates{Lat: fwd.Lat, Lng: fwd.Lng}
			result.Address = fwd.Address
			result.Source = "forward_geocode"
			result.Confidence = "medium"
			result.MapURL = fmt.Sprintf("https://www.google.com/maps?q=%g,%g", fwd.Lat, fwd.Lng)
		}
	}

	// 8. Build full address string
	parts := []string{}
	if name := parsed.GetMerchantName(); name != "" {
		parts = append(parts, name)
	}
	if result.PostalInfo != nil && result.PostalInfo.District != "" {
		parts = append(parts, "Kec. "+result.PostalInfo.District)
	}
	if city := parsed.GetMerchantCity(); city != "" {
		parts = append(parts, city)
	}
	if result.Province != "" {
		parts = append(parts, result.Province)
	}
	if postal := parsed.GetPostalCode(); postal != "" {
		parts = append(parts, postal)
	}
	parts = append(parts, "Indonesia")
	result.FullAddress = strings.Join(parts, ", ")

	return result
}

// ReverseGeocode mirrors the JS reverseGeocode() function. Returns nil on
// any failure (network, non-2xx, parse) — the JS version swallowed errors
// the same way.
func ReverseGeocode(ctx context.Context, lat, lng float64) (*Address, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	u := fmt.Sprintf("https://nominatim.openstreetmap.org/reverse?format=jsonv2&lat=%s&lon=%s&zoom=18&addressdetails=1&accept-language=id",
		strconv.FormatFloat(lat, 'f', -1, 64), strconv.FormatFloat(lng, 'f', -1, 64))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "QRMerchantTracker/1.0")
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("nominatim HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var raw struct {
		DisplayName string                 `json:"display_name"`
		Address     map[string]interface{} `json:"address"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := &Address{Raw: raw.Address, Country: "Indonesia"}
	out.DisplayName = raw.DisplayName
	if raw.Address != nil {
		out.Road = qrisString(raw.Address["road"])
		out.Village = qrisFirstNonEmpty(raw.Address["village"], raw.Address["suburb"])
		out.District = qrisFirstNonEmpty(raw.Address["city_district"], raw.Address["county"])
		out.City = qrisFirstNonEmpty(raw.Address["city"], raw.Address["town"])
		out.State = qrisString(raw.Address["state"])
		out.Postcode = qrisString(raw.Address["postcode"])
		if c := qrisString(raw.Address["country"]); c != "" {
			out.Country = c
		}
	}
	return out, nil
}

// ForwardGeocode mirrors the JS forwardGeocode() function. Returns the first
// match or nil.
func ForwardGeocode(ctx context.Context, query string) (*ForwardResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	u := "https://nominatim.openstreetmap.org/search?format=jsonv2&q=" + url.QueryEscape(query) + "&limit=1&addressdetails=1&accept-language=id"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "QRMerchantTracker/1.0")
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("nominatim HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var arr []struct {
		Lat         string                 `json:"lat"`
		Lon         string                 `json:"lon"`
		DisplayName string                 `json:"display_name"`
		Address     map[string]interface{} `json:"address"`
	}
	if err := json.Unmarshal(body, &arr); err != nil {
		return nil, err
	}
	if len(arr) == 0 {
		return nil, nil
	}
	first := arr[0]
	lat, _ := strconv.ParseFloat(first.Lat, 64)
	lng, _ := strconv.ParseFloat(first.Lon, 64)
	addr := &Address{Raw: first.Address, Country: "Indonesia", DisplayName: first.DisplayName}
	if first.Address != nil {
		addr.Road = qrisString(first.Address["road"])
		addr.Village = qrisFirstNonEmpty(first.Address["village"], first.Address["suburb"])
		addr.District = qrisFirstNonEmpty(first.Address["city_district"], first.Address["county"])
		addr.City = qrisFirstNonEmpty(first.Address["city"], first.Address["town"])
		addr.State = qrisString(first.Address["state"])
		addr.Postcode = qrisString(first.Address["postcode"])
		if c := qrisString(first.Address["country"]); c != "" {
			addr.Country = c
		}
	}
	return &ForwardResult{Lat: lat, Lng: lng, Address: addr}, nil
}

// FormatLocationResult renders a LocationResult as WhatsApp-friendly text.
func FormatLocationResult(r *LocationResult) string {
	if r == nil {
		return "Lokasi QRIS tidak tersedia."
	}
	var b strings.Builder
	b.WriteString("*QRIS LOCATION*\n")
	if r.Coordinates != nil {
		fmt.Fprintf(&b, "Koordinat: %.4f, %.4f\n", r.Coordinates.Lat, r.Coordinates.Lng)
	}
	if r.Source != "" {
		fmt.Fprintf(&b, "Sumber: %s\n", r.Source)
	}
	if r.Confidence != "" {
		fmt.Fprintf(&b, "Confidence: %s\n", r.Confidence)
	}
	if r.Province != "" {
		fmt.Fprintf(&b, "Provinsi: %s\n", r.Province)
	}
	if r.Country != "" {
		fmt.Fprintf(&b, "Negara: %s\n", r.Country)
	}
	if r.PostalInfo != nil {
		fmt.Fprintf(&b, "Kodepos: %s (%s, %s)\n", r.PostalInfo.District, r.PostalInfo.City, r.PostalInfo.Province)
	}
	if r.CityInfo != nil {
		fmt.Fprintf(&b, "Kota: %s (%s)\n", r.CityInfo.Province, "")
	}
	if r.AcquirerInfo != nil {
		fmt.Fprintf(&b, "Acquirer: %s (%s)\n", r.AcquirerInfo.Name, r.AcquirerInfo.Type)
	}
	if r.MerchantCriteria != nil {
		fmt.Fprintf(&b, "Kriteria: %s — %s (MDR %s)\n", r.MerchantCriteria.Name, r.MerchantCriteria.Desc, r.MerchantCriteria.MDR)
	}
	if r.Address != nil && r.Address.DisplayName != "" {
		fmt.Fprintf(&b, "Alamat: %s\n", r.Address.DisplayName)
	}
	if r.FullAddress != "" {
		fmt.Fprintf(&b, "Alamat lengkap: %s\n", r.FullAddress)
	}
	if r.MapURL != "" {
		fmt.Fprintf(&b, "Map: %s\n", r.MapURL)
	}
	return b.String()
}

// qrisString returns a string from an interface{} that may be string, float64,
// or nil. JSON unmarshal produces these types.
func qrisString(v interface{}) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "true"
		}
		return "false"
	}
	return fmt.Sprintf("%v", v)
}

// qrisFirstNonEmpty returns the first non-empty string representation of v....
func qrisFirstNonEmpty(values ...interface{}) string {
	for _, v := range values {
		if s := qrisString(v); s != "" {
			return s
		}
	}
	return ""
}
