package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"expim-analytics/internal/api"
	"expim-analytics/internal/web"
)

type stubHealth struct {
	err error
}

func (s stubHealth) Check(context.Context) error {
	return s.err
}

type healthBody struct {
	Status string `json:"status"`
	Error  struct {
		Code    string         `json:"code"`
		Message string         `json:"message"`
		Details map[string]any `json:"details"`
	} `json:"error"`
}

func newTestServer(t *testing.T, health api.HealthChecker) *httptest.Server {
	t.Helper()
	static, err := web.Handler()
	if err != nil {
		t.Fatalf("web.Handler() error: %v", err)
	}
	server := httptest.NewServer(api.New(api.Dependencies{Health: health, Static: static}))
	t.Cleanup(server.Close)
	return server
}

func TestHealthEndpoint(t *testing.T) {
	tests := []struct {
		name        string
		healthErr   error
		wantStatus  int
		wantState   string
		wantErrCode string
	}{
		{
			name:       "healthy database",
			wantStatus: http.StatusOK,
			wantState:  "ok",
		},
		{
			name:        "failing database",
			healthErr:   errors.New("database is unavailable"),
			wantStatus:  http.StatusServiceUnavailable,
			wantErrCode: "internal",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t, stubHealth{err: tt.healthErr})

			resp, err := http.Get(server.URL + "/api/health")
			if err != nil {
				t.Fatalf("GET /api/health error: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if contentType := resp.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
				t.Fatalf("Content-Type = %q, want application/json", contentType)
			}

			var body healthBody
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Status != tt.wantState {
				t.Fatalf("status field = %q, want %q", body.Status, tt.wantState)
			}
			if tt.wantErrCode != "" && body.Error.Code != tt.wantErrCode {
				t.Fatalf("error code = %q, want %q", body.Error.Code, tt.wantErrCode)
			}
		})
	}
}

func TestEmbeddedStaticServed(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		contentType string
	}{
		{name: "index page", path: "/", contentType: "text/html"},
		{name: "stylesheet asset", path: "/styles.css", contentType: "text/css"},
		{name: "script asset", path: "/app.js", contentType: "text/javascript"},
	}

	server := newTestServer(t, stubHealth{})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := http.Get(server.URL + tt.path)
			if err != nil {
				t.Fatalf("GET %s error: %v", tt.path, err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", tt.path, resp.StatusCode, http.StatusOK)
			}
			if contentType := resp.Header.Get("Content-Type"); !strings.HasPrefix(contentType, tt.contentType) {
				t.Fatalf("GET %s Content-Type = %q, want prefix %q", tt.path, contentType, tt.contentType)
			}
			if resp.ContentLength == 0 {
				t.Fatalf("GET %s returned empty body", tt.path)
			}
		})
	}
}
