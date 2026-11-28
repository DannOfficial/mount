package supplier

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

var ErrNotConfigured = errors.New("supplier integration is not configured")
var ErrUnverified = errors.New("supplier API documentation has not been verified")

type Product struct {
	SKU            string
	Name           string
	Category       string
	Brand          string
	Type           string
	Description    string
	Price          int64
	Stock          int
	UnlimitedStock bool
	StockKnown     bool
	Available      bool
}

type TransactionRequest struct {
	OrderID     string
	SKU         string
	CustomerNo  string
	Contact     string
	ReferenceID string
	MaxPrice    int64
	CallbackURL string
	Testing     bool
}

type TransactionResult struct {
	ReferenceID      string
	CustomerNo       string
	TransactionID    string
	SupplierCode     string
	Status           string
	Message          string
	Code             string
	Price            int64
	SerialNumber     string
	Raw              []byte
	MayHaveProcessed bool
}

type Health struct {
	Available bool
	Balance   int64
	LatencyMS int64
	Message   string
}

type Adapter interface {
	Code() string
	Configured() bool
	GetProducts(ctx context.Context, kind string) ([]Product, error)
	CheckBalance(ctx context.Context) (int64, error)
	CreateTransaction(ctx context.Context, request TransactionRequest) (TransactionResult, error)
	CanCheckStatus() bool
	CheckTransactionStatus(ctx context.Context, request TransactionRequest) (TransactionResult, error)
	HealthCheck(ctx context.Context) (Health, error)
}

func NormalizeStatus(status, code string) string {
	status = strings.ToLower(strings.TrimSpace(status))
	if code == "00" || status == "sukses" || status == "success" || status == "succeeded" {
		return "success"
	}
	if code == "03" || code == "99" || status == "pending" || status == "processing" {
		return "pending"
	}
	if status == "gagal" || status == "failed" || status == "error" {
		return "failed"
	}
	return "unknown"
}

func MayHaveProcessed(code string) bool {
	if code == "" || code == "00" || code == "03" || code == "99" {
		return true
	}
	var number int
	if _, err := strconv.Atoi(code); err != nil {
		return true
	}
	if number >= 50 && number <= 60 {
		return true
	}
	if number >= 70 && number <= 74 {
		return true
	}
	return number >= 84 && number <= 86
}

func Latency(start time.Time) int64 {
	return time.Since(start).Milliseconds()
}
