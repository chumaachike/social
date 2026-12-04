package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chumaachike/social/internal/repository"
	"github.com/chumaachike/social/internal/repository/cache"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

func newTestApplication(t *testing.T) *application {
	t.Helper()
	logger := zap.Must(zap.NewProduction()).Sugar()
	mockRepository := repository.NewMockRepository()
	mockCacheStore := cache.NewMockStore()
	return &application{
		logger:       logger,
		repository:   mockRepository,
		cacheStorage: mockCacheStore,
	}
}

func executeRequest(req *http.Request, mux *chi.Mux) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}
