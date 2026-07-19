package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"

	"github.com/ai-assistant/whatsapp-agent/internal/llm"
	"github.com/ai-assistant/whatsapp-agent/internal/router"
	"github.com/ai-assistant/whatsapp-agent/internal/secrets"
	"github.com/ai-assistant/whatsapp-agent/internal/store"
	"github.com/ai-assistant/whatsapp-agent/internal/tools"
	"github.com/ai-assistant/whatsapp-agent/internal/types"
	"github.com/ai-assistant/whatsapp-agent/internal/whatsapp"
)

type slogAdapter struct {
	l *slog.Logger
}

func (a *slogAdapter) Info(msg string, args ...any) { a.l.Info(msg, args...) }
func (a *slogAdapter) Error(msg string, args ...any) { a.l.Error(msg, args...) }
func (a *slogAdapter) Warn(msg string, args ...any) { a.l.Warn(msg, args...) }

func loadConfig() *types.Config {
	return &types.Config{
		OpenRouterAPIKey:    os.Getenv("OPENROUTER_API_KEY"),
		OpenRouterModel:     getEnv("OPENROUTER_MODEL", "google/gemma-4-26b-a4b-it:free"),
		ComposioAPIKey:      os.Getenv("COMPOSIO_API_KEY"),
		ComposioBaseURL:     getEnv("COMPOSIO_BASE_URL", "https://backend.composio.dev/api"),
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		WhatsAppPhoneNumber: os.Getenv("WHATSAPP_PHONE_NUMBER"),
		MaxTurnsRaw:         getEnvInt("MAX_TURNS_RAW", 10),
		ContextWindow:       getEnvInt("CONTEXT_WINDOW", 172000),
	}
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	n, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return n
}

func loadEnvFile(log *slogAdapter) error {
	if _, err := os.Stat(".env.age"); err == nil {
		if _, err := os.Stat("key.age"); err == nil {
			log.Info("encrypted .env.age + key.age found, decrypting with age")
			return secrets.LoadEncryptedEnv(".env.age", "key.age")
		}
	}
	if err := godotenv.Load(); err != nil {
		return err
	}
	return nil
}

func connectDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return db, nil
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))
	log := &slogAdapter{slog.Default()}

	if err := loadEnvFile(log); err != nil {
		log.Warn("no .env or .env.age found, using environment variables")
	}

	cfg := loadConfig()

	if cfg.DatabaseURL == "" {
		log.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	if cfg.OpenRouterAPIKey == "" {
		log.Warn("OPENROUTER_API_KEY not set - echo mode only")
	}

	log.Info("starting whatsapp agent",
		"model", cfg.OpenRouterModel,
		"max_turns_raw", cfg.MaxTurnsRaw,
	)

	db, err := connectDB(cfg.DatabaseURL)
	if err != nil {
		log.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	log.Info("connected to postgres")

	pgStore := store.NewPostgresStore(db, log)

	ctx := context.Background()
	if err := pgStore.Migrate(ctx); err != nil {
		log.Error("failed to migrate database", "error", err)
		os.Exit(1)
	}

	waClient := whatsapp.New(log, db)
	llmClient := llm.NewEchoClient(log)
	toolDispatcher := tools.NewStubDispatcher(log)
	agentRouter := router.NewAgentRouter(pgStore, llmClient, toolDispatcher, waClient, log, cfg)

	waClient.SetHandler(func(ctx context.Context, msg types.IncomingMessage) error {
		return agentRouter.HandleMessage(ctx, msg)
	})

	if err := waClient.Start(ctx); err != nil {
		log.Error("failed to start whatsapp client", "error", err)
		os.Exit(1)
	}

	log.Info("agent is running. press Ctrl+C to stop")

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Info("shutting down...")
	waClient.Stop()
	fmt.Println("shutdown complete")
}
