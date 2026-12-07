package main

import (
	"context"
	"errors"
	"expvar"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/chumaachike/social/docs"
	"github.com/chumaachike/social/internal/auth"
	"github.com/chumaachike/social/internal/mailer"
	"github.com/chumaachike/social/internal/ratelimiter"
	"github.com/chumaachike/social/internal/repository"
	"github.com/chumaachike/social/internal/repository/cache"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger/v2"
	"go.uber.org/zap"
)

type application struct {
	config        config
	repository    repository.Repository
	cacheStorage  cache.Storage
	logger        *zap.SugaredLogger
	mailer        mailer.Client
	authenticator auth.Authenticator
	rateLimiter   ratelimiter.Limiter
}

type config struct {
	addr        string
	db          dbConfig
	env         string
	apiURL      string
	mail        mailConfig
	frontendURL string
	auth        authConfig
	redisCfg    redisConfig
}

type redisConfig struct {
	addr    string
	pw      string
	db      int
	enabled bool
}

type authConfig struct {
	basic basicConfig
	token tokenConfig
}

type tokenConfig struct {
	secret string
	exp    time.Duration
	iss    string
}

type basicConfig struct {
	user     string
	password string
}

type mailConfig struct {
	exp          time.Duration
	resend       resendConfig
	fromEmail    string
	sandboxEmail string
}

type resendConfig struct {
	apiKey string
}

type dbConfig struct {
	addr         string
	maxOpenConns int
	maxIdleConns int
	maxIdleTime  time.Duration
}

func (app *application) mount() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.ClientIPFromRemoteAddr)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(15 * time.Second))
	r.Use(app.RateLimiterMiddleware)

	r.Route("/v1", func(r chi.Router) {
		r.Get("/health", app.healthCheckHandler)
		r.Get("/debug/vars", expvar.Handler().ServeHTTP)
		r.Get("/swagger/*", httpSwagger.Handler(
			httpSwagger.URL("/v1/swagger/doc.json"),
		))

		r.Route("/posts", func(r chi.Router) {
			r.Use(app.AuthTokenMiddleware)
			r.Post("/", app.createPost)
			r.Route("/{postID}", func(r chi.Router) {
				r.Use(app.postContextMiddleware) //allow routes under /postID to use postID context
				r.Get("/", app.getPost)
				r.Delete("/", app.checkPostOwnership("admin", app.deletePost))
				r.Patch("/", app.checkPostOwnership("moderator", app.updatePost))
			})
		})
		r.Route("/users", func(r chi.Router) {
			r.Put("/activate/{token}", app.activateUserHandler)
			r.Route("/{userID}", func(r chi.Router) {
				r.Use(app.userContextMiddleware)
				r.Use(app.AuthTokenMiddleware)
				r.Get("/", app.getUserProfile)
				r.Put("/follow", app.followUser)
				r.Delete("/unfollow", app.unfollowUser)
			})
			r.Group(func(r chi.Router) {
				r.Use(app.AuthTokenMiddleware)
				r.Get("/feed", app.getUserFeed)
			})
		})
		// Public routes
		r.Route("/authentication", func(r chi.Router) {
			r.Post("/user", app.registerUserHandler)
			r.Post("/token", app.createToken)
		})
	})
	err := chi.Walk(r, func(
		method string,
		route string,
		handler http.Handler,
		middlewares ...func(http.Handler) http.Handler,
	) error {
		fmt.Printf("%s %s\n", method, route)
		return nil
	})

	if err != nil {
		log.Println(err)
	}

	return r
}

func (app *application) run(ctx context.Context, mux http.Handler) error {
	// Docs
	docs.SwaggerInfo.Version = version
	docs.SwaggerInfo.Host = app.config.apiURL
	docs.SwaggerInfo.BasePath = "/v1"
	docs.SwaggerInfo.Schemes = []string{"http"}
	srv := &http.Server{
		Addr:              app.config.addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}

	serveErrors := make(chan error, 1)
	go func() {
		app.logger.Infow("Server starting", "addr", app.config.addr, "env", app.config.env)
		serveErrors <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		app.logger.Info("shutdown signal recieved")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)

		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			app.logger.Errorw(
				"graceful shutdown failed",
				"error", err,
			)

			return errors.Join(err, srv.Close())
		}
		app.logger.Info("server stopped gracefully")
		return nil

	}

}
