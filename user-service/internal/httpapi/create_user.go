package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"

	"training/user-service/internal/service"
)

func actorID(r *http.Request) (int32, *APIError) {
	values := r.Header.Values("X-User-ID")
	if len(values) == 1 {
		id, err := strconv.ParseUint(values[0], 10, 31)
		if err == nil && id > 0 {
			return int32(id), nil
		}
	}
	return 0, &APIError{400, "BAD_REQUEST", "Expected a single positive integer X-User-ID", nil}
}

func createUser(users *service.Users) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, e := actorID(r)
		if e != nil {
			WriteError(w, r, *e)
			return
		}
		if r.URL.RawQuery != "" {
			WriteError(w, r, APIError{400, "BAD_REQUEST", "This endpoint takes no query parameters", nil})
			return
		}
		var input service.CreateUserInput
		// Match JSON keys exactly and distinguish omitted fields from explicit null.
		fields := map[string]any{"first_name": &input.FirstName, "last_name": &input.LastName, "email": &input.Email, "role": &input.Role, "is_active": &input.IsActive}
		if e := decodeUserFields(r, fields); e != nil {
			WriteError(w, r, *e)
			return
		}
		user, err := users.CreateUser(r.Context(), id, input)
		writeUserResult(w, r, http.StatusCreated, user, err)
	}
}

func decodeUserFields(r *http.Request, targets map[string]any) *APIError {
	var fields map[string]json.RawMessage
	if e := DecodeJSON(r, &fields); e != nil {
		return e
	}
	for name, raw := range fields {
		dst, ok := targets[name]
		if !ok {
			return invalidField(name, "Unknown field")
		}
		if bytes.Equal(raw, []byte("null")) {
			return invalidField(name, "Null is not allowed")
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return invalidField(name, "Invalid field type")
		}
	}
	return nil
}
