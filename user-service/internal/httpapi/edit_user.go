package httpapi

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"training/user-service/internal/service"
)

func userID(r *http.Request) (int32, *APIError) {
	if r.URL.RawQuery != "" {
		return 0, &APIError{400, "BAD_REQUEST", "This endpoint takes no query parameters", nil}
	}
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 31)
	if err != nil || id == 0 {
		return 0, &APIError{400, "BAD_REQUEST", "Expected a positive integer id", nil}
	}
	return int32(id), nil
}

func editUser(users *service.Users) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, e := actorID(r)
		if e != nil {
			WriteError(w, r, *e)
			return
		}
		id, e := userID(r)
		if e != nil {
			WriteError(w, r, *e)
			return
		}
		if r.Method == http.MethodDelete {
			err := users.DeleteUser(r.Context(), actor, id)
			writeUserResult(w, r, http.StatusNoContent, nil, err)
			return
		}
		var input service.UpdateUserInput
		fields := map[string]any{"first_name": &input.FirstName, "last_name": &input.LastName, "email": &input.Email, "role": &input.Role, "is_active": &input.IsActive}
		if e := decodeUserFields(r, fields); e != nil {
			WriteError(w, r, *e)
			return
		}
		user, err := users.UpdateUser(r.Context(), actor, id, input)
		writeUserResult(w, r, http.StatusOK, user, err)
	}
}
