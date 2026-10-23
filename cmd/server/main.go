package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
	"github.com/uvini-wso2/plg-activity-service/internal/apim"
	"github.com/uvini-wso2/plg-activity-service/internal/classification"
	emailpkg "github.com/uvini-wso2/plg-activity-service/internal/email"
	"github.com/uvini-wso2/plg-activity-service/internal/handler"
	"github.com/uvini-wso2/plg-activity-service/internal/moesif"
)

func main() {
	// Load .env if present — silently ignored if it doesn't exist.
	_ = godotenv.Load()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}

	// One Moesif client per product, each with its own key.
	asgardeoClient := moesif.NewClient(moesif.Config{
		APIKey:  os.Getenv("ASGARDEO_MOESIF_API_KEY"),
		BaseURL: os.Getenv("MOESIF_BASE_URL"),
	})
	apimClient := apim.NewClient(apim.Config{
		APIKey:  os.Getenv("APIM_MOESIF_API_KEY"),
		BaseURL: os.Getenv("MOESIF_BASE_URL"),
	})

	classifier := classification.NewClient(classification.Config{
		BaseURL:    os.Getenv("CLASSIFICATION_API_BASE_URL"),
		AuthHeader: os.Getenv("CLASSIFICATION_API_AUTH_HEADER"),
		AuthValue:  os.Getenv("CLASSIFICATION_API_AUTH_VALUE"),
	})

	// The model can be set in Choreo (ANTHROPIC_MODEL) without a code
	// change; the default is used when it is not set.
	anthropicModel := os.Getenv("ANTHROPIC_MODEL")
	if anthropicModel == "" {
		anthropicModel = "claude-sonnet-4-5"
	}
	emailGenerator := emailpkg.NewClient(emailpkg.Config{
		APIKey: os.Getenv("ANTHROPIC_API_KEY"),
		Model:  anthropicModel,
	})

	// One route per job; the `product` query parameter picks the Moesif
	// key and the product's activity rules (team decision 2026-10-23).
	// To add a product, add its source here.
	window := onboardingWindow()
	products := handler.Products{
		"asgardeo": handler.AsgardeoSource(asgardeoClient, window),
		"apim":     handler.APIMSource(apimClient, window),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	// Milestones 01 (classify) and 02 (validate).
	mux.HandleFunc("GET /validate", handler.Validate(products, classifier))
	// Milestone 03 (extra output): draft an outreach email.
	mux.HandleFunc("GET /generate-email", handler.GenerateEmail(products, classifier, emailGenerator))
	// Full activity list behind the portal fields (mentor decision 2026-10-23).
	mux.HandleFunc("GET /activity", handler.Activity(products))

	// Raw activity routes are for local debugging only and are never
	// exposed: they are not in openapi.yaml, and they are registered only
	// when ENABLE_RAW_ACTIVITY_ROUTES=true (never set in deployments).
	if os.Getenv("ENABLE_RAW_ACTIVITY_ROUTES") == "true" {
		mux.HandleFunc("GET /asgardeo/events", handler.Events(asgardeoClient))
		mux.HandleFunc("GET /apim/events", handler.APIMEvents(apimClient))
		slog.Info("raw activity routes enabled (local/testing only)")
	}

	// Timeouts protect against slow or stuck clients holding connections
	// open (gosec G114, threat model 2026-10-22). WriteTimeout is long
	// because a draft can wait on several Moesif pages and Claude.
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	slog.Info("starting server", "port", port, "onboardingWindow", window)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server failed", "error", err)
	}
}

// onboardingWindow reads ONBOARDING_WINDOW_DAYS: how many days after
// sign-up count as the user's onboarding (team lead, 2026-10-23: 1-3 days).
// Falls back to the default for a missing or invalid value.
func onboardingWindow() time.Duration {
	raw := os.Getenv("ONBOARDING_WINDOW_DAYS")
	if raw == "" {
		return handler.DefaultOnboardingWindow
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days < 1 || days > 30 {
		slog.Warn("invalid ONBOARDING_WINDOW_DAYS, using the default", "value", raw)
		return handler.DefaultOnboardingWindow
	}
	return time.Duration(days) * 24 * time.Hour
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
		slog.Warn("writing health response failed", "error", err)
	}
}
