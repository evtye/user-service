package httpapi_test

import (
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"training/user-service/internal/config"
	"training/user-service/internal/httpapi"
	"training/user-service/internal/postgres"
	"training/user-service/internal/service"
)

func TestUserReadAPI(t *testing.T) {
	if os.Getenv("TEST_POSTGRES") != "1" {
		t.Skip("requires PostgreSQL")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig("")
	if err != nil {
		t.Fatal(err)
	}
	// A single physical connection keeps these temporary fixtures private.
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `CREATE TEMP TABLE users (
 id integer PRIMARY KEY, first_name text, last_name text, email text, role text,
 is_active boolean, created_at timestamptz DEFAULT now(), updated_at timestamptz DEFAULT now(), deleted_at timestamptz);
 INSERT INTO users(id,first_name,last_name,email,role,is_active) VALUES
 (1,'Анна','Белова','first@example.test','admin',true),
 (2,'Анна','Орлова','under_score@example.test','employee',true),
 (3,'Иван','Процент%','third@example.test','employee',false),
 (4,'Анна','Белова','fourth@example.test','employee',false),
 (5,'Анна','Белова','fifth@example.test','employee',false);
 UPDATE users SET deleted_at=now() WHERE id=5`)
	if err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewRouter(pool.Ping, slog.Default(), config.Config{})
	httpapi.RegisterUsers(router, service.NewUsers(postgres.NewUsers(pool)))
	get := func(path string, status int, dst any) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/users"+path, nil))
		if w.Code != status || w.Header().Get("Content-Type") != "application/json" || w.Header().Get("X-Request-ID") == "" {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		if dst != nil {
			if err := json.Unmarshal(w.Body.Bytes(), dst); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range []struct {
		query                string
		ids                  []int
		total, limit, offset int
	}{
		{"", []int{1, 2, 3, 4}, 4, 20, 0},
		{"?q=НнА&role=employee&is_active=false", []int{4}, 1, 20, 0},
		{"?q=%25", []int{3}, 1, 20, 0}, {"?q=_", []int{2}, 1, 20, 0}, {"?q=EXAMPLE.TEST", []int{1, 2, 3, 4}, 4, 20, 0},
		{"?sort=first_name&order=desc&limit=2&offset=1", []int{4, 2}, 4, 2, 1},
		{"?sort=last_name&q=белова", []int{1, 4}, 2, 20, 0},
		{"?sort=email", []int{1, 4, 3, 2}, 4, 20, 0}, {"?sort=created_at&order=desc", []int{4, 3, 2, 1}, 4, 20, 0},
		{"?q=Анна&offset=99", []int{}, 3, 20, 99}, {"?role=admin&is_active=false", []int{}, 0, 20, 0},
	} {
		var p struct {
			Items                []struct{ ID int }
			Total, Limit, Offset int
		}
		get(c.query, 200, &p)
		var ids []int
		for _, u := range p.Items {
			ids = append(ids, u.ID)
		}
		if p.Items == nil || !slices.Equal(ids, c.ids) || p.Total != c.total || p.Limit != c.limit || p.Offset != c.offset {
			t.Fatalf("%s: %+v", c.query, p)
		}
	}
	var u map[string]any
	get("/3", 200, &u)
	if len(u) != 8 || u["id"] != float64(3) || u["is_active"] != false || u["first_name"] != "Иван" || u["role"] != "employee" {
		t.Fatal(u)
	}
	for _, path := range []string{"/5", "/999"} {
		var e struct{ Code string }
		get(path, 404, &e)
		if e.Code != "NOT_FOUND" {
			t.Fatal(e)
		}
	}
	for _, path := range []string{"/0", "/-1", "/x", "/2147483648", "/1?q=x", "?role=other", "?role=", "?is_active=1", "?unknown=1", "?q=a&q=b", "?limit=0", "?limit=101", "?limit=2.1", "?offset=-1", "?sort=id%20desc", "?order=other", "?q=%00", "?q=%ff", "?q=%xy"} {
		var e struct{ Code string }
		get(path, 400, &e)
		if e.Code != "BAD_REQUEST" {
			t.Fatalf("%s: %+v", path, e)
		}
	}
}
