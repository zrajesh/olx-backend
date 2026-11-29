package httpx

import (
	"encoding/json"
	"net/http"
)

type Code string

const (
	CodeInvalidID        Code = "invalid_id"         // 400
	CodeMissingID        Code = "missing_id"         // 400
	CodeMalformedJSON    Code = "malformed_json"     // 400
	CodeUnauthenticated  Code = "unauthenticated"    // 401
	CodeForbidden        Code = "forbidden"          // 403
	CodeNotFound         Code = "not_found"          // 404
	CodeMethodNotAllowed Code = "method_not_allowed" // 405
	CodeConflict         Code = "conflict"           // 409
	CodePayloadTooLarge  Code = "payload_too_large"  // 413
	CodeValidationFailed Code = "validation_failed"  // 422
	CodeRateLimited      Code = "rate_limited"       // 429
	CodeInternalError    Code = "internal_error"     // 500
)

type errorEnvelope struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Error   string            `json:"error"`
	Code    Code              `json:"code"`
	Details map[string]string `json:"details,omitempty"`
}

func Error(w http.ResponseWriter, status int, message string, code Code) {
	write(w, status, errorPayload{Error: message, Code: code})
}

// ValidationError responds with 422 and a per-field map of what is wrong.
func ValidationError(w http.ResponseWriter, details map[string]string) {
	write(w, http.StatusUnprocessableEntity, errorPayload{
		Error:   "validation failed",
		Code:    CodeValidationFailed,
		Details: details,
	})
}

func write(w http.ResponseWriter, status int, payload errorPayload) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorEnvelope{Error: payload})
}
