package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"training/user-service/internal/service"
)

func RegisterUsers(r chi.Router, users *service.Users) {
	r.Post("/api/v1/users", createUser(users))
	r.Patch("/api/v1/users/{id}", editUser(users))
	r.Delete("/api/v1/users/{id}", editUser(users))
	r.Get("/api/v1/users", func(w http.ResponseWriter, r *http.Request) {
		options, err := parseListOptions(r.URL.RawQuery)
		if err != nil {
			WriteError(w, r, APIError{400, "BAD_REQUEST", err.Error(), nil})
			return
		}
		page, err := users.ListUsers(r.Context(), options)
		writeUserResult(w, r, http.StatusOK, page, err)
	})
	r.Get("/api/v1/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, e := userID(r)
		if e != nil {
			WriteError(w, r, *e)
			return
		}
		user, err := users.GetUser(r.Context(), id)
		writeUserResult(w, r, http.StatusOK, user, err)
	})
}

func parseListOptions(raw string) (service.ListOptions, error) {
	o := service.ListOptions{Limit: 20, Sort: "id"}
	q, err := url.ParseQuery(raw)
	if err != nil {
		return o, errors.New("Invalid query string")
	}
	for key, values := range q {
		if len(values) != 1 {
			return o, errors.New("Each query parameter may occur only once")
		}
		v := values[0]
		switch key {
		case "role":
			if v == "" {
				return o, errors.New("Expected role admin or employee")
			}
			o.Role = v
		case "is_active":
			if v != "true" && v != "false" {
				return o, errors.New("Expected is_active=true or false")
			}
			active := v == "true"
			o.Active = &active
		case "q":
			if !utf8.ValidString(v) || strings.IndexByte(v, 0) >= 0 {
				return o, errors.New("Expected valid text in q")
			}
			o.Search = v
		case "sort":
			o.Sort = v
		case "order":
			if v != "asc" && v != "desc" {
				return o, errors.New("Expected order asc or desc")
			}
			o.Descending = v == "desc"
		case "limit", "offset":
			n, err := strconv.ParseUint(v, 10, 63)
			if err != nil {
				return o, fmt.Errorf("Invalid %s", key)
			}
			if key == "limit" {
				if n > 100 {
					return o, errors.New("Limit must be 1–100")
				}
				o.Limit = int(n)
			} else {
				o.Offset = int64(n)
			}
		default:
			return o, errors.New("Unknown query parameter")
		}
	}
	return o, nil
}

func writeUserResult(w http.ResponseWriter, r *http.Request, status int, result any, err error) {
	if err != nil {
		response := APIError{500, "INTERNAL_ERROR", "Internal server error", nil}
		var field *service.FieldError
		switch {
		case errors.As(err, &field):
			response = *invalidField(field.Field, field.Message)
		case errors.Is(err, service.ErrForbidden):
			response = APIError{403, "FORBIDDEN", service.ErrForbidden.Error(), nil}
		case errors.Is(err, service.ErrEmailConflict):
			response = APIError{409, "EMAIL_CONFLICT", service.ErrEmailConflict.Error(), nil}
		case errors.Is(err, service.ErrUserNotFound):
			response = APIError{404, "NOT_FOUND", "User not found", nil}
		case errors.Is(err, service.ErrInvalidInput):
			response = APIError{400, "BAD_REQUEST", err.Error(), nil}
		}
		WriteError(w, r, response)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(result)
}
