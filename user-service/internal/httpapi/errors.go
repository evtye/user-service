package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"training/user-service/internal/requestlog"
)

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type APIError struct {
	Status  int          `json:"-"`
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Details []FieldError `json:"details,omitempty"`
}

func WriteError(w http.ResponseWriter, r *http.Request, e APIError) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.Status)
	_ = json.NewEncoder(w).Encode(struct {
		APIError
		RequestID string `json:"request_id"`
	}{e, requestlog.ID(r.Context())})
}

func invalidField(field, message string) *APIError {
	return &APIError{422, "VALIDATION_ERROR", "Request validation failed", []FieldError{{field, message}}}
}

// DecodeJSON validates the complete document before decoding fields, so malformed
// trailing data always produces 400 even when a preceding field has a wrong type.
func DecodeJSON(r *http.Request, dst any) *APIError {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return &APIError{415, "UNSUPPORTED_MEDIA_TYPE", "Expected application/json", nil}
	}
	dec := json.NewDecoder(r.Body)
	var doc json.RawMessage
	if dec.Decode(&doc) != nil || !utf8.Valid(doc) || dec.Decode(new(json.RawMessage)) != io.EOF {
		return &APIError{400, "BAD_REQUEST", "Expected one valid JSON document", nil}
	}
	if doc[0] != '{' {
		return invalidField("body", "Expected a JSON object")
	}
	fields := json.NewDecoder(bytes.NewReader(doc))
	fields.DisallowUnknownFields()
	if err := fields.Decode(dst); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			return invalidField(typeErr.Field, "Invalid field type")
		}
		if key, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return invalidField(strings.Trim(key, "\""), "Unknown field")
		}
		return invalidField("body", "Invalid field value")
	}
	return nil
}
