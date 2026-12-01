package httpapi_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"training/user-service/internal/config"
	"training/user-service/internal/httpapi"
	"training/user-service/internal/postgres"
	"training/user-service/internal/service"
	"training/user-service/migrations"
)

// Separate connections must share the same constraints for the concurrent POST test.
// Use the real migrations in a private schema, including the five demo users.
func createTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("TEST_POSTGRES") != "1" {
		t.Skip("requires PostgreSQL")
	}
	cfg, err := pgxpool.ParseConfig("")
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_u05_" + strings.ToLower(rand.Text())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	name := pgx.Identifier{schema}.Sanitize()
	if _, err := pool.Exec(t.Context(), "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestCreateUserAPI(t *testing.T) {
	pool := createTestPool(t)
	router := httpapi.NewRouter(pool.Ping, slog.Default(), config.Config{})
	httpapi.RegisterUsers(router, service.NewUsers(postgres.NewUsers(pool)))
	post := func(ids []string, media, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(body))
		for _, id := range ids {
			r.Header.Add("X-User-ID", id)
		}
		r.Header.Set("Content-Type", media)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	admin := []string{"1"}
	const media = "application/json"
	const valid = `{"first_name":" Майя ","last_name":" Орлова ","email":" MAYA@EXAMPLE.TEST ","role":"employee"}`
	w := post(admin, media+"; charset=utf-8", valid)
	var user service.User
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &user) != nil || user.ID <= 5 || !user.IsActive || user.FirstName != "Майя" || user.LastName != "Орлова" || user.Email != "maya@example.test" || user.Role != "employee" || user.CreatedAt.IsZero() || user.UpdatedAt.IsZero() {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	other := strings.Replace(valid, "MAYA@", "other@", 1)
	w = post(admin, media, strings.Replace(other, `"employee"`, `"admin","is_active":false`, 1))
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &user) != nil || user.IsActive || user.Role != "admin" {
		t.Fatalf("inactive admin: %d %s", w.Code, w.Body)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE users SET deleted_at=now() WHERE id=2;
 UPDATE users SET role='admin' WHERE id=5`); err != nil {
		t.Fatal(err)
	}
	checkErr := func(ids []string, contentType, body string, status int, code, field string) {
		t.Helper()
		w := post(ids, contentType, body)
		var e struct {
			Code, Message string
			RequestID     string `json:"request_id"`
			Details       []httpapi.FieldError
		}
		if w.Code != status || json.Unmarshal(w.Body.Bytes(), &e) != nil || e.Code != code || e.Message == "" || e.RequestID == "" || e.RequestID != w.Header().Get("X-Request-ID") {
			t.Fatalf("expected %d %s: %d %s", status, code, w.Code, w.Body)
		}
		if field != "" && !slices.ContainsFunc(e.Details, func(d httpapi.FieldError) bool { return d.Field == field && d.Message != "" }) {
			t.Fatalf("missing field %s: %+v", field, e)
		}
	}
	for _, ids := range [][]string{nil, {"0"}, {"-1"}, {"bad"}, {"1", "1"}, {"1,2"}, {"2147483648"}} {
		checkErr(ids, media, valid, 400, "BAD_REQUEST", "")
	}
	for _, id := range []string{"2", "3", "5", "99"} {
		checkErr([]string{id}, media, valid, 403, "FORBIDDEN", "")
	}
	checkErr(admin, "text/plain", valid, 415, "UNSUPPORTED_MEDIA_TYPE", "")
	checkErr(admin, media, "{", 400, "BAD_REQUEST", "")
	checkErr(admin, media, strings.Replace(valid, "Майя", string([]byte{255}), 1), 400, "BAD_REQUEST", "")
	checkErr(admin, media, valid, 409, "EMAIL_CONFLICT", "")
	checkErr(admin, media, strings.Replace(valid, "MAYA@EXAMPLE.TEST", "ivan.petrov@example.test", 1), 409, "EMAIL_CONFLICT", "")
	for _, c := range []struct{ body, field string }{
		{"{}", "first_name"}, {strings.Replace(valid, " Майя ", "  ", 1), "first_name"},
		{strings.Replace(valid, " Орлова ", strings.Repeat("я", 81), 1), "last_name"},
		{strings.Replace(valid, " Майя ", `a\u0000b`, 1), "first_name"},
		{strings.Replace(valid, " MAYA@EXAMPLE.TEST ", "Name <mail@example.test>", 1), "email"},
		{strings.Replace(valid, " MAYA@EXAMPLE.TEST ", "a@@b", 1), "email"},
		{strings.Replace(valid, "employee", "boss", 1), "role"},
		{strings.Replace(valid, `"employee"`, `"employee","is_active":null`, 1), "is_active"},
		{strings.Replace(valid, `"employee"`, `"employee","is_active":"false"`, 1), "is_active"},
		{strings.Replace(valid, "first_name", "FIRST_NAME", 1), "FIRST_NAME"},
		{strings.Replace(valid, `"employee"`, `"employee","id":123`, 1), "id"},
	} {
		checkErr(admin, media, c.body, 422, "VALIDATION_ERROR", c.field)
	}
	start := make(chan struct{})
	results := make(chan int, 2)
	for _, email := range []string{" RACE@EXAMPLE.TEST ", "race@example.test"} {
		go func() {
			<-start
			results <- post(admin, media, strings.Replace(valid, " MAYA@EXAMPLE.TEST ", email, 1)).Code
		}()
	}
	close(start)
	statuses := []int{<-results, <-results}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{201, 409}) {
		t.Fatal(statuses)
	}
	var count int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM users").Scan(&count); err != nil || count != 8 {
		t.Fatalf("stored %d users: %v", count, err)
	}
}
