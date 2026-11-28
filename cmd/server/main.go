package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"mountstore/internal/bot"
	"mountstore/internal/bot/bridge"
	"mountstore/internal/config"
	"mountstore/internal/database"
	"mountstore/internal/email"
	"mountstore/internal/handler"
	"mountstore/internal/payment"
	"mountstore/internal/payment/kasera"
	"mountstore/internal/repository"
	"mountstore/internal/service"
	"mountstore/internal/supplier"
	"mountstore/internal/supplier/digiflazz"
	"mountstore/internal/supplier/miraclegaming"
	"mountstore/internal/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuration: %v", err)
	}
	db, err := database.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer database.Close(db)
	repo := repository.New(db)
	hub := service.NewHub()
	settings := service.NewSettingsService(repo, &cfg)
	var sender email.Sender
	if cfg.SMTPEnabled {
		sender = email.NewSMTPSender(&cfg)
	}
	emails := email.NewService(repo, sender)
	notifications := service.NewNotificationService(repo, hub, emails)
	notifications.Configure(cfg.AppURL, cfg.AppSecret)
	auth := service.NewAuthService(repo, &cfg, settings, emails)
	if err := auth.BootstrapAdmin(); err != nil {
		log.Fatalf("bootstrap admin: %v", err)
	}
	adapters := map[string]supplier.Adapter{
		"digiflazz":     digiflazz.New(cfg.DigiflazzUsername, cfg.DigiflazzAPIKey, cfg.DigiflazzBaseURL, nil),
		"miraclegaming": miraclegaming.New(cfg.MiracleAPIKey, cfg.MiracleBaseURL, nil),
	}
	var gateway payment.Gateway
	if cfg.PaymentMode != "disabled" {
		gateway = kasera.New(cfg.KaseraAPIKey, cfg.KaseraBaseURL, nil)
	}
	commerce := service.NewCommerceService(repo, &cfg, settings, notifications, adapters, gateway)
	admin := service.NewAdminService(repo, &cfg, hub, settings)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Bot WhatsApp terintegrasi: melihat/mengatur produk & order dari
	// WhatsApp (role admin) + notifikasi pembayaran berhasil/gagal.
	botBridge := bot.Start(ctx, bot.OptionsFromEnv(cfg.DBPath))
	if botBridge != nil {
		commerce.SetOrderNotifier(botBridge)
		botBridge.SetOrderActions(bridge.OrderActions{
			Confirm: func(orderRef string) (string, error) {
				return commerce.ConfirmManualPayment(orderRef)
			},
			Cancel: func(orderRef string) (string, error) {
				return commerce.CancelManualOrder(orderRef)
			},
			Complete: func(orderRef string) (string, error) {
				if _, err := commerce.CompleteJokiOrder(orderRef); err != nil {
					return "", err
				}
				return orderRef, nil
			},
		})
		if numbers := botBridge.SettingsAdminNumbers(); len(numbers) > 0 {
			botBridge.SetExtraAdmins(numbers)
		}
		if enabled, ok := botBridge.SettingsNotifications(); ok {
			botBridge.SetNotifications(enabled)
		}
	}

	app, err := handler.New(&cfg, repo, auth, settings, commerce, admin, notifications, emails, hub, botBridge, adapters)
	if err != nil {
		log.Fatalf("handler: %v", err)
	}

	worker.New(repo, &cfg, commerce, emails, notifications).Start(ctx)

	server := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           normalizePath(app.Router()),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("MOUNT STORE listening on http://localhost:%d env=%s database=%s", cfg.Port, cfg.AppEnv, cfg.DBPath)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server: %v", err)
	}
}

// normalizePath strips trailing slashes (except the root path) BEFORE the
// request reaches gin. The z.ai preview gateway rewrites bare redirect
// Locations by appending a trailing slash; combined with gin's
// RedirectTrailingSlash 301 this produced an infinite
// /dashboard <-> /dashboard/ redirect loop (ERR_TOO_MANY_REDIRECTS).
// By accepting ".../" paths directly and serving them without a 301,
// the app never emits a slash-only redirect, so the loop cannot occur.
func normalizePath(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if path := r.URL.Path; len(path) > 1 && strings.HasSuffix(path, "/") {
			r.URL.Path = strings.TrimRight(path, "/")
			if r.URL.Path == "" {
				r.URL.Path = "/"
			}
			r.URL.RawPath = ""
		}
		next.ServeHTTP(w, r)
	})
}
