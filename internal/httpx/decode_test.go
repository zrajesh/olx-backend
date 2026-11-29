package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type sample struct {
	Title string `json:"title"`
	Price int64  `json:"price"`
}

type envelope struct {
	Error struct {
		Error   string            `json:"error"`
		Code    string            `json:"code"`
		Details map[string]string `json:"details"`
	} `json:"error"`
}

func TestDecodeJSON(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantErr     bool
		wantStatus  int
		wantCode    string
		wantDetails string // field expected in details, if any
	}{
		{"valid", `{"title":"a","price":5}`, false, http.StatusOK, "", ""},
		{"empty body", ``, true, http.StatusBadRequest, "malformed_json", ""},
		{"broken json", `{"title":`, true, http.StatusBadRequest, "malformed_json", ""},
		{"not json", `hello`, true, http.StatusBadRequest, "malformed_json", ""},
		{"trailing data", `{"title":"a","price":5} {"x":1}`, true, http.StatusBadRequest, "malformed_json", ""},
		{"string where number expected", `{"title":"a","price":"$99"}`, true, http.StatusUnprocessableEntity, "validation_failed", "price"},
		{"number where string expected", `{"title":5,"price":1}`, true, http.StatusUnprocessableEntity, "validation_failed", "title"},
		{"unknown field", `{"title":"a","price":5,"id":"abc"}`, true, http.StatusUnprocessableEntity, "validation_failed", "id"},
		{"body too large", `{"title":"` + strings.Repeat("a", maxBodyBytes) + `"}`, true, http.StatusRequestEntityTooLarge, "payload_too_large", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))

			var dst sample
			err := DecodeJSON(rec, req, &dst)

			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr {
				if rec.Body.Len() != 0 {
					t.Fatalf("nothing should be written on success, got %q", rec.Body.String())
				}
				return
			}

			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			var env envelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("response is not JSON: %v (%q)", err, rec.Body.String())
			}
			if env.Error.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", env.Error.Code, tc.wantCode)
			}
			if tc.wantDetails != "" {
				if _, ok := env.Error.Details[tc.wantDetails]; !ok {
					t.Errorf("details %v missing field %q", env.Error.Details, tc.wantDetails)
				}
			}
		})
	}
}

func TestDecodeJSONFillsDestination(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"title":"Phone","price":99}`))

	var dst sample
	if err := DecodeJSON(rec, req, &dst); err != nil {
		t.Fatal(err)
	}
	if dst.Title != "Phone" || dst.Price != 99 {
		t.Fatalf("unexpected result %+v", dst)
	}
}
