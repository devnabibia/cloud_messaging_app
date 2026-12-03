package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthRateLimit(t *testing.T) {
	handler := rateLimit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		req.RemoteAddr = "192.0.2.10:1234"
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, res.Code)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusTooManyRequests {
		t.Fatalf("expected rate limit 429, got %d", res.Code)
	}
	if res.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header")
	}
}

func TestSecurityHeaders(t *testing.T) {
	handler := securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
	for _, header := range []string{
		"X-Content-Type-Options",
		"X-Frame-Options",
		"Referrer-Policy",
		"Permissions-Policy",
		"Content-Security-Policy",
	} {
		if res.Header().Get(header) == "" {
			t.Errorf("missing security header %s", header)
		}
	}
}

func TestRateLimitSkipsStaticAssets(t *testing.T) {
	handler := rateLimit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for i := 0; i < 20; i++ {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
		if res.Code != http.StatusOK {
			t.Fatalf("static request %d unexpectedly limited: %d", i+1, res.Code)
		}
	}
}

func TestAccountDeletionRequiresAuthentication(t *testing.T) {
    s := &server{}
    req := httptest.NewRequest(http.MethodDelete, "/api/account", nil)
    res := httptest.NewRecorder()
    s.account(res, req)
    if res.Code != http.StatusUnauthorized {
        t.Fatalf("expected 401 for unauthenticated account deletion, got %d", res.Code)
    }
}

func TestSafetyReportsRequireAuthentication(t *testing.T) {
    s := &server{}
    req := httptest.NewRequest(http.MethodPost, "/api/reports", nil)
    res := httptest.NewRecorder()
    s.reports(res, req)
    if res.Code != http.StatusUnauthorized {
        t.Fatalf("expected 401 for unauthenticated report, got %d", res.Code)
    }
}
