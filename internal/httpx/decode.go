package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
)

const maxBodyBytes = 1 << 20 // 1 MiB

var errTrailingData = errors.New("body must contain a single JSON object")

// DecodeJSON reads a single JSON value from the request body into dst.
// It caps the body size and rejects unknown fields and trailing data.
// On failure it writes the error response itself and returns the cause,
// so the caller only needs to log it and return.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	err := dec.Decode(dst)
	if err == nil {
		if extra := dec.Decode(&struct{}{}); extra != io.EOF {
			err = errTrailingData
		}
	}
	if err == nil {
		return nil
	}

	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var tooLargeErr *http.MaxBytesError

	switch {
	case errors.As(err, &tooLargeErr):
		Error(w, http.StatusRequestEntityTooLarge, "request body too large", CodePayloadTooLarge)
	case errors.As(err, &typeErr):
		field := typeErr.Field
		if field == "" {
			field = "body"
		}
		ValidationError(w, map[string]string{field: "must be " + typeDescription(typeErr.Type)})
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		ValidationError(w, map[string]string{field: "unknown field"})
	case errors.As(err, &syntaxErr),
		errors.Is(err, io.EOF),
		errors.Is(err, io.ErrUnexpectedEOF),
		errors.Is(err, errTrailingData):
		Error(w, http.StatusBadRequest, "malformed JSON", CodeMalformedJSON)
	default:
		Error(w, http.StatusBadRequest, "invalid body", CodeMalformedJSON)
	}
	return err
}

func typeDescription(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "a whole number"
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	default:
		return "a valid " + t.Kind().String()
	}
}
