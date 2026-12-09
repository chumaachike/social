package main

import (
	"context"
	"errors"
	"expvar"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/chumaachike/social/internal/auth"
	"github.com/chumaachike/social/internal/db"
	"github.com/chumaachike/social/internal/env"
	"github.com/chumaachike/social/internal/mailer"
	"github.com/chumaachike/social/internal/ratelimiter"
	"github.com/chumaachike/social/internal/repository"
	"github.com/chumaachike/social/internal/repository/cache"
	"github.com/go-redis/redis/v8"
	"go.uber.org/zap"
)

const version = "0.0.1"

// @title						Social API
// @version					0.0.1
// @description				API for a social networking application.
//
// @contact.name				Chuma Achike
// @contact.url				http://www.chumaachike.io/support
// @contact.email				edwardachike@gmail.com
//
// @BasePath					/v1
//
// @securityDefinitions.apikey	ApiKeyAuth
// @in							header
// @name						Authorization
// @description				Enter Bearer followed by a space and your JWT token.
func main() {
	if err := run(); err != nil {
		log.Printf("application failed: %v", err)
		os.Exit(1)
	}
}

func run() error {
	// Add signal aware context
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM,
	)
	defer stop()

	// Initialize configuration
	cfg := config{
		addr:        env.GetString("ADDR", ":8080"),
		apiURL:      env.GetString("EXTERNAL_URL", "localhost:8080"),
		frontendURL: env.GetString("FRONTEND_URL", "http://localhost:4000"),
		env:         env.GetString("ENV", "development"),
		mail: mailConfig{
			exp:          time.Hour * 24 * 3,
			fromEmail:    env.GetString("FROM_EMAIL", ""),
			sandboxEmail: env.GetString("SANDBOX_EMAIL", ""),
			resend: resendConfig{
				apiKey: env.GetString("RESEND_API_KEY", ""),
			},
		},
		auth: authConfig{
			basic: basicConfig{
				user:     env.GetString("AUTH_BASIC_USER", "admin"),
				password: env.GetString("AUTH_BASIC_PASSWORD", "admin"),
			},
			token: tokenConfig{
				secret: env.GetString("AUTH_TOKEN_SECRET", "example"),
				exp:    time.Hour * 24 * 3,
				iss:    "my_app",
			},
		},

		db: dbConfig{
			addr:         env.GetString("DB_ADDR", "postgres://admin:adminpassword@localhost:5432/social?sslmode=disable"),
			maxOpenConns: env.GetInt("DB_MAX_OPEN_CONNS", 30),
			maxIdleConns: env.GetInt("DB_MAX_IDLE_CONNS", 30),
			maxIdleTime:  env.GetDuration("DB_MAX_IDLE_TIME", time.Duration(15*time.Minute)),
		},

		redisCfg: redisConfig{
			addr:    env.GetString("REDIS_ADDR", "localhost:6379"),
			pw:      env.GetString("REDIS_PW", ""),
			db:      env.GetInt("REDIS_DB", 0),
			enabled: env.GetBool("REDIS_ENABLED", false),
		},
	}

	// Validate configuration
	if cfg.mail.resend.apiKey == "" {
		return errors.New("RESEND_API_KEY is required")
	}

	if cfg.env != "production" && cfg.mail.sandboxEmail == "" {
		return errors.New("SANDBOX_EMAIL is required in development")
	}

	if cfg.env == "production" && cfg.mail.fromEmail == "" {
		return errors.New("FROM_EMAIL is required in production")
	}

	// Initialize logger
	zapConfig := zap.NewProductionConfig()
	zapConfig.DisableStacktrace = true

	logger, err := zapConfig.Build()
	if err != nil {
		return fmt.Errorf("initialize logger %w", err)
	}
	defer logger.Sync()
	sugar := logger.Sugar()

	// Database initialization
	db, err := db.New(cfg.db.addr, cfg.db.maxOpenConns, cfg.db.maxIdleConns, cfg.db.maxIdleTime)
	if err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}

	defer db.Close()
	sugar.Info("db connection pool established")

	// Redis initialization
	var rdb *redis.Client
	if cfg.redisCfg.enabled {
		rdb = cache.NewRedisClient(cfg.redisCfg.addr, cfg.redisCfg.pw, cfg.redisCfg.db)

		defer rdb.Close()
		if err := rdb.Ping(ctx).Err(); err != nil {
			sugar.Errorw("redis connection failed", "error", err)
			return err
		}

		sugar.Info("redis cache connection established")
	}

	// Application initialization
	repo := repository.NewRepository(db)
	cacheStorage := cache.NewRedisStorage(rdb)

	jwtAuthenticator := auth.NewJWTAuthenticator(cfg.auth.token.secret, cfg.auth.token.iss, cfg.auth.token.iss)
	mailClient := mailer.NewResendMailer(cfg.mail.resend.apiKey, cfg.mail.fromEmail, cfg.mail.sandboxEmail)
	fixedWindowRateLimiter := ratelimiter.NewFixedWindowLimiter(20, time.Minute)

	app := &application{
		config:        cfg,
		repository:    repo,
		cacheStorage:  cacheStorage,
		logger:        sugar,
		mailer:        mailClient,
		authenticator: jwtAuthenticator,
		rateLimiter:   fixedWindowRateLimiter,
	}

	expvar.NewString("version").Set(version)

	mux := app.mount()
	if err := app.run(ctx, mux); err != nil {
		return fmt.Errorf("run HTTP server: %w", err)
	}
	return nil

}
