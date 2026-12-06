package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chumaachike/social/internal/auth"
	"github.com/chumaachike/social/internal/ratelimiter"
	"github.com/chumaachike/social/internal/repository"
	"github.com/chumaachike/social/internal/repository/cache"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

func newTestApplication(t *testing.T) *application {
	t.Helper()
	logger := zap.NewNop().Sugar()
	mockRepository := repository.NewMockRepository()
	mockCacheStore := cache.NewMockStore()
	testRateLimiter := ratelimiter.NewFixedWindowLimiter(20, 5*time.Second)

	testAuth := &auth.TestAuthenticator{}
	return &application{
		logger:        logger,
		repository:    mockRepository,
		cacheStorage:  mockCacheStore,
		authenticator: testAuth,
		rateLimiter:   testRateLimiter,
	}
}

func executeRequest(req *http.Request, mux *chi.Mux) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func checkResponseCode(t *testing.T, expected, actual int) {
	if expected != actual {
		t.Errorf("expected response code %d. got %d", expected, actual)
	}
}
