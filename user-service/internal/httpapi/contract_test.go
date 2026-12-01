package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"training/user-service/internal/config"
)

func TestHTTPContract(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	router := NewRouter(func(context.Context) error { return nil }, logger, config.Config{LogBodies: true, CORSOrigins: []string{"http://localhost:3000"}})
	router.Post("/objects/{id}", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Name string `json:"name"`
		}
		if e := DecodeJSON(r, &input); e != nil {
			WriteError(w, r, *e)
			return
		}
		w.WriteHeader(204)
	})
	router.Get("/panic", func(http.ResponseWriter, *http.Request) { panic("token=hidden-value") })
	for _, c := range []struct {
		method, path, body, media string
		status                    int
		code                      string
	}{
		{"POST", "/objects/7", `{"name":"demo"}`, "application/json; charset=utf-8", 204, ""},
		{"POST", "/objects/7", `{"password":"hidden-value"`, "application/json", 400, "BAD_REQUEST"},
		{"POST", "/objects/7", "{} {}", "application/json", 400, "BAD_REQUEST"},
		{"POST", "/objects/7", "null", "application/json", 422, "VALIDATION_ERROR"},
		{"POST", "/objects/7", `{"name":9}`, "application/json", 422, "VALIDATION_ERROR"},
		{"POST", "/objects/7", `{"password":"hidden-value"}`, "application/json", 422, "VALIDATION_ERROR"},
		{"POST", "/objects/7", "bad", "text/plain", 415, "UNSUPPORTED_MEDIA_TYPE"},
		{"PATCH", "/objects/7", "", "", 405, "METHOD_NOT_ALLOWED"},
		{"GET", "/missing", "", "", 404, "NOT_FOUND"},
		{"GET", "/panic", "", "", 500, "INTERNAL_ERROR"},
	} {
		req := httptest.NewRequest(c.method, c.path+"?access_token=hidden-value", strings.NewReader(c.body))
		req.Header.Set("Content-Type", c.media)
		req.Header.Set("Authorization", "Bearer hidden-value")
		req.Header.Set("X-Request-ID", "test-42")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != c.status || w.Header().Get("X-Request-ID") != "test-42" {
			t.Fatalf("%s %s: %d %s", c.method, c.path, w.Code, w.Body.String())
		}
		if c.status == 204 {
			if w.Body.Len() != 0 {
				t.Fatal("204 has body")
			}
			continue
		}
		if c.status == 405 && w.Header().Get("Allow") != "POST" {
			t.Fatalf("Allow: %v", w.Header())
		}
		var e struct {
			Code, Message string
			ID            string `json:"request_id"`
			Details       []FieldError
		}
		if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || e.Code != c.code || e.ID != "test-42" || e.Message == "" || c.status == 422 && len(e.Details) == 0 {
			t.Fatalf("unexpected error: %s", w.Body.String())
		}
	}
	if strings.Contains(logs.String(), "hidden-value") || !strings.Contains(logs.String(), `"id":"7"`) || !strings.Contains(logs.String(), `"name":"demo"`) {
		t.Fatalf("log redaction or capture failed: %s", logs.String())
	}
}

func TestRequestIDAndPreflight(t *testing.T) {
	router := NewRouter(func(context.Context) error { return nil }, slog.Default(), config.Config{CORSOrigins: []string{"http://localhost:3000"}})
	for _, ids := range [][]string{nil, {"bad id"}, {"one", "two"}, {strings.Repeat("x", 65)}} {
		r := httptest.NewRequest("OPTIONS", "/healthz", nil)
		r.Header["X-Request-Id"] = ids
		r.Header.Set("Origin", "http://localhost:3000")
		r.Header.Set("Access-Control-Request-Method", "GET")
		r.Header.Set("Access-Control-Request-Headers", "x-user-id, x-request-id")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != 204 || w.Body.Len() != 0 || w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" || !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "X-User-ID") || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(w.Header().Get("X-Request-ID")) {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
	}
}

func TestLoggedBodiesDoNotChangePayload(t *testing.T) {
	var logs bytes.Buffer
	router := NewRouter(func(context.Context) error { return nil }, slog.New(slog.NewJSONHandler(&logs, nil)), config.Config{LogBodies: true})
	router.Post("/echo", func(w http.ResponseWriter, r *http.Request) {
		_, err := io.Copy(w, r.Body)
		if err != nil {
			t.Fatal(err)
		}
	})
	for _, payload := range []string{
		`{"nested":[{"access_token":"secret-to-hide","name":"visible"}]}`,
		`{"large":"` + strings.Repeat("a", captureLimit) + `secret-to-hide"}`,
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/echo", strings.NewReader(payload))
		router.ServeHTTP(w, r)
		if w.Body.String() != payload {
			t.Fatal("changed HTTP payload")
		}
	}
	if strings.Contains(logs.String(), "secret-to-hide") || !strings.Contains(logs.String(), "visible") || !strings.Contains(logs.String(), "body too large") {
		t.Fatal("incorrect capture")
	}
}

func TestDeniedCORS(t *testing.T) {
	router := NewRouter(func(context.Context) error { return nil }, slog.Default(), config.Config{CORSOrigins: []string{"http://localhost:3000"}})
	for _, c := range []struct{ origin, method, headers string }{{"https://other.test", "GET", ""}, {"http://localhost:3000", "TRACE", ""}, {"http://localhost:3000", "GET", "Authorization"}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("OPTIONS", "/healthz", nil)
		r.Header.Set("Origin", c.origin)
		r.Header.Set("Access-Control-Request-Method", c.method)
		r.Header.Set("Access-Control-Request-Headers", c.headers)
		router.ServeHTTP(w, r)
		if w.Code != 403 || w.Header().Get("Access-Control-Allow-Methods") != "" {
			t.Fatal(w.Code, w.Header())
		}
	}
}
