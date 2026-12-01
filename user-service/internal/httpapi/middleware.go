package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"training/user-service/internal/config"
	"training/user-service/internal/requestlog"
)

const captureLimit = 32 << 10

type capture struct {
	bytes.Buffer
	overflow bool
}

func (c *capture) Write(p []byte) (int, error) {
	n := len(p)
	if room := captureLimit - c.Len(); n > room {
		c.overflow = true
		p = p[:room]
	}
	_, err := c.Buffer.Write(p)
	return n, err
}

func loggedBody(p []byte, overflow bool) any {
	if overflow {
		return "[body too large to log]"
	}
	if len(p) == 0 {
		return nil
	}
	var value any
	if !json.Valid(p) {
		return "[non-JSON body omitted]"
	}
	d := json.NewDecoder(bytes.NewReader(p))
	d.UseNumber()
	if d.Decode(&value) != nil {
		return "[body omitted]"
	}
	return requestlog.SafeValue(value)
}

type replayBody struct {
	io.Reader
	io.Closer
}

func requestAttrs(router chi.Routes, r *http.Request, id string) []any {
	path := r.URL.EscapedPath()
	route := chi.NewRouteContext()
	router.Match(route, r.Method, path)
	params := map[string]string{}
	for i, k := range route.URLParams.Keys {
		params[k] = requestlog.Text(route.URLParams.Values[i])
	}
	query := r.URL.Query()
	for k, vs := range query {
		for i, v := range vs {
			if requestlog.SensitiveKey(k) {
				vs[i] = requestlog.Redacted
			} else {
				vs[i] = requestlog.Text(v)
			}
		}
	}
	safeURL := (&url.URL{Path: requestlog.Text(r.URL.Path), RawPath: r.URL.RawPath, RawQuery: query.Encode()}).RequestURI()
	headers := map[string]string{"X-Request-ID": id}
	for _, k := range []string{"Content-Type", "X-User-ID", "Origin"} {
		if v := r.Header.Get(k); v != "" {
			headers[k] = requestlog.Text(v)
		}
	}
	return []any{"event", "http.request", "request_id", id, "method", r.Method, "url", safeURL, "path", requestlog.Text(r.URL.Path), "path_params", params, "query", query, "headers", headers}
}

func observe(router chi.Routes, logger *slog.Logger, logBodies bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ctx := requestlog.WithID(r.Context(), r.Header.Values("X-Request-ID"))
			r = r.WithContext(ctx)
			id := requestlog.ID(ctx)
			w.Header().Set("X-Request-ID", id)
			out := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			attrs := requestAttrs(router, r, id)
			var response capture
			if logBodies {
				out.Tee(&response)
				var body any
				if r.Body != nil && r.Body != http.NoBody {
					original := r.Body
					prefix, err := io.ReadAll(io.LimitReader(original, captureLimit+1))
					if err != nil {
						body = "[body read failed]"
						WriteError(out, r, APIError{400, "BAD_REQUEST", "Could not read request body", nil})
					} else {
						r.Body = replayBody{io.MultiReader(bytes.NewReader(prefix), original), original}
						body = loggedBody(prefix, len(prefix) > captureLimit)
					}
				}
				attrs = append(attrs, "body", body)
			}
			logger.InfoContext(ctx, "HTTP request", attrs...)
			defer func() {
				abortResponse := false
				if p := recover(); p != nil {
					logger.ErrorContext(ctx, "Handler panic", "event", "http.panic", "request_id", id, "panic_type", fmt.Sprintf("%T", p), "stack", string(debug.Stack()))
					if out.Status() == 0 {
						WriteError(out, r, APIError{500, "INTERNAL_ERROR", "Internal server error", nil})
					} else {
						abortResponse = true
					}
				}
				status := out.Status()
				if status == 0 {
					status = 200
				}
				level := slog.LevelInfo
				fields := []any{"event", "http.response", "request_id", id, "status", status, "duration_ms", float64(time.Since(start).Microseconds()) / 1000}
				if status >= 400 {
					level = slog.LevelWarn
					fields = append(fields, "error", http.StatusText(status))
				}
				if status >= 500 {
					level = slog.LevelError
				}
				if logBodies {
					fields = append(fields, "body", loggedBody(response.Bytes(), response.overflow))
				}
				if abortResponse {
					fields = append(fields, "aborted", true)
					level = slog.LevelError
				}
				logger.Log(ctx, level, "HTTP response", fields...)
				if abortResponse {
					panic(http.ErrAbortHandler)
				}
			}()
			if out.Status() == 0 {
				next.ServeHTTP(out, r)
			}
		})
	}
}

const allowMethods = "GET, POST, PATCH, DELETE, OPTIONS"
const allowHeaders = "Content-Type, X-User-ID, X-Request-ID"

func cors(cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Add("Vary", "Origin")
			allowed := origin != "" && slices.Contains(cfg.CORSOrigins, origin)
			if allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")
			}
			if r.Method == "OPTIONS" && origin != "" && r.Header.Get("Access-Control-Request-Method") != "" {
				w.Header().Add("Vary", "Access-Control-Request-Method")
				w.Header().Add("Vary", "Access-Control-Request-Headers")
				if !allowed || !slices.Contains(strings.Split(allowMethods, ", "), r.Header.Get("Access-Control-Request-Method")) {
					WriteError(w, r, APIError{403, "FORBIDDEN", "CORS preflight denied", nil})
					return
				}
				for _, h := range strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",") {
					if h = strings.TrimSpace(h); h != "" && !slices.ContainsFunc(strings.Split(allowHeaders, ", "), func(s string) bool { return strings.EqualFold(s, h) }) {
						WriteError(w, r, APIError{403, "FORBIDDEN", "CORS header denied", nil})
						return
					}
				}
				w.Header().Set("Access-Control-Allow-Methods", allowMethods)
				w.Header().Set("Access-Control-Allow-Headers", allowHeaders)
				w.WriteHeader(204)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
