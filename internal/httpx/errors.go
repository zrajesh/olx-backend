package httpx

import (
	"encoding/json"
	"net/http"
)

type Code string

const (
	CodeInvalidID        Code = "invalid_id"        // 400
	CodeMissingID        Code = "missing_id"        // 400
	CodeMalformedJSON    Code = "malformed_json"    // 400
	CodeUnauthenticated  Code = "unauthenticated"   // 401
	CodeForbidden        Code = "forbidden"         // 403
	CodeNotFound         Code = "not_found"         // 404
	CodeConflict         Code = "conflict"          // 409
	CodeValidationFailed Code = "validation_failed" // 422
	CodeRateLimited      Code = "rate_limited"      // 429
	CodeInternalError    Code = "internal_error"    // 500
)

type errorEnvelope struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Error string `json:"error"`
	Code  Code   `json:"code"`
}

func Error(w http.ResponseWriter, status int, message string, code Code) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorEnvelope{
		Error: errorPayload{
			Error: message,
			Code:  code,
		},
	})
}
