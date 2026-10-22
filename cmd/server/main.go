package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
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

	apiKey := os.Getenv("ASGARDEO_MOESIF_API_KEY")
	baseURL := os.Getenv("MOESIF_BASE_URL")
	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}

	client := moesif.NewClient(moesif.Config{
		APIKey:  apiKey,
		BaseURL: baseURL,
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	classifier := classification.NewClient(classification.Config{
		BaseURL:    os.Getenv("CLASSIFICATION_API_BASE_URL"),
		AuthHeader: os.Getenv("CLASSIFICATION_API_AUTH_HEADER"),
		AuthValue:  os.Getenv("CLASSIFICATION_API_AUTH_VALUE"),
	})
	mux.HandleFunc("GET /asgardeo/validate", handler.Validate(client, classifier))

	apimClient := apim.NewClient(apim.Config{
		APIKey:  os.Getenv("APIM_MOESIF_API_KEY"),
		BaseURL: os.Getenv("MOESIF_BASE_URL"),
	})
	mux.HandleFunc("GET /apim/validate", handler.APIMValidate(apimClient, classifier))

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
	mux.HandleFunc("GET /asgardeo/generate-email", handler.GenerateEmail(client, classifier, emailGenerator))
	mux.HandleFunc("GET /apim/generate-email", handler.APIMGenerateEmail(apimClient, classifier, emailGenerator))

	// Raw activity endpoints (/asgardeo/events, /apim/events) are
	// internal-only per team direction (2026-09-16): only
	// /asgardeo/validate, /apim/validate, and /generate-email should be
	// publicly exposed (confirmed 2026-09-29, now that APIM exists too —
	// /validate was renamed to /asgardeo/validate for consistency with
	// /apim/validate). Kept available locally for testing/debugging via
	// ENABLE_RAW_ACTIVITY_ROUTES=true in .env — omit it (or set to
	// anything else) on any real deployment to keep them off.
	if os.Getenv("ENABLE_RAW_ACTIVITY_ROUTES") == "true" {
		mux.HandleFunc("GET /asgardeo/events", handler.Events(client))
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
	slog.Info("starting server", "port", port)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server failed", "error", err)
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
		slog.Warn("writing health response failed", "error", err)
	}
}
