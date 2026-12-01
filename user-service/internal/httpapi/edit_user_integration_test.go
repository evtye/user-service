package httpapi_test

import (
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"training/user-service/internal/config"
	"training/user-service/internal/httpapi"
	"training/user-service/internal/postgres"
	"training/user-service/internal/service"
)

func TestEditAndDeleteUserAPI(t *testing.T) {
	pool := createTestPool(t)
	router := httpapi.NewRouter(pool.Ping, slog.Default(), config.Config{})
	httpapi.RegisterUsers(router, service.NewUsers(postgres.NewUsers(pool)))
	call := func(method, path, actor, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1/users"+path, strings.NewReader(body))
		if actor != "" {
			req.Header.Set("X-User-ID", actor)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	check := func(method, path, actor, body string, status int, code string) *httptest.ResponseRecorder {
		t.Helper()
		w := call(method, path, actor, body)
		if w.Code != status || w.Header().Get("X-Request-ID") == "" {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		if code != "" {
			var e struct {
				Code    string
				Details []httpapi.FieldError
			}
			if json.Unmarshal(w.Body.Bytes(), &e) != nil || e.Code != code || status == 422 && len(e.Details) == 0 {
				t.Fatalf("unexpected error %s", w.Body)
			}
		}
		return w
	}
	user := func(w *httptest.ResponseRecorder) service.User {
		t.Helper()
		var u service.User
		if err := json.Unmarshal(w.Body.Bytes(), &u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	before := user(check("GET", "/3", "", "", 200, ""))
	after := user(check("PATCH", "/3", "1", `{"is_active":false}`, 200, ""))
	if after.IsActive || after.ID != before.ID || after.Email != before.Email || after.FirstName != before.FirstName || !after.CreatedAt.Equal(before.CreatedAt) || !after.UpdatedAt.After(before.UpdatedAt) {
		t.Fatal(after)
	}
	for _, body := range []string{`{}`, `{"role":"invalid"}`, `{"is_active":null}`, `{"deleted_at":null}`, `{"id":7}`, `{"email":"bad"}`, `{"last_name":"  "}`} {
		check("PATCH", "/3", "1", body, 422, "VALIDATION_ERROR")
	}
	check("PATCH", "/3", "1", `{"last_name":"Откат","email":" ANNA.SOKOLOVA@example.test "}`, 409, "EMAIL_CONFLICT")
	for _, method := range []string{"PATCH", "DELETE"} {
		body := ""
		if method == "PATCH" {
			body = `{"role":"admin"}`
		}
		check(method, "/3", "", body, 400, "BAD_REQUEST")
		check(method, "/3", "4", body, 403, "FORBIDDEN")
		check(method, "/999", "1", body, 404, "NOT_FOUND")
		check(method, "/0", "1", body, 400, "BAD_REQUEST")
	}
	if stored := user(check("GET", "/3", "", "", 200, "")); stored != after {
		t.Fatalf("failed writes changed row: %+v", stored)
	}
	// Concurrent partial updates to different fields must both survive.
	start := make(chan struct{})
	codes := make(chan int, 2)
	for _, body := range []string{`{"first_name":" Ирина ","is_active":true}`, `{"email":" UPDATED@EXAMPLE.TEST ","last_name":" Тестова "}`} {
		go func() { <-start; codes <- call("PATCH", "/3", "1", body).Code }()
	}
	close(start)
	for i := 0; i < 2; i++ {
		if c := <-codes; c != 200 {
			t.Fatalf("concurrent PATCH: %d", c)
		}
	}
	updated := user(check("GET", "/3", "", "", 200, ""))
	if !updated.IsActive || updated.FirstName != "Ирина" || updated.LastName != "Тестова" || updated.Email != "updated@example.test" || updated.Role != "employee" {
		t.Fatal(updated)
	}
	check("PATCH", "/2", "2", `{"role":"employee"}`, 200, "")
	check("DELETE", "/3", "2", "", 403, "FORBIDDEN")
	check("PATCH", "/3", "2", `{"role":"admin"}`, 403, "FORBIDDEN")
	if w := check("DELETE", "/3", "1", "", 204, ""); w.Body.Len() != 0 {
		t.Fatal(w.Body)
	}
	check("DELETE", "/3", "1", "", 404, "NOT_FOUND")
	check("PATCH", "/3", "1", `{"is_active":true}`, 404, "NOT_FOUND")
	check("GET", "/3", "", "", 404, "NOT_FOUND")
	var page service.UserPage
	if err := json.Unmarshal(check("GET", "?q=updated%40example.test", "", "", 200, "").Body.Bytes(), &page); err != nil || page.Total != 0 || len(page.Items) != 0 {
		t.Fatal(page, err)
	}
	check("POST", "", "1", `{"first_name":"Новый","last_name":"Пользователь","role":"employee","email":"updated@example.test"}`, 409, "EMAIL_CONFLICT")
	check("PATCH", "/4", "1", `{"email":"updated@example.test"}`, 409, "EMAIL_CONFLICT")
	var kept bool
	err := pool.QueryRow(t.Context(), `SELECT NOT is_active AND deleted_at IS NOT NULL AND updated_at=deleted_at AND created_at=$2 AND email=$3 FROM users WHERE id=$1`, before.ID, before.CreatedAt, updated.Email).Scan(&kept)
	if err != nil || !kept {
		t.Fatal("soft deletion did not preserve the original row", err)
	}
}
