package server

import (
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/zrajesh/olx-backend/internal/db"
)

const (
	defaultTestDatabaseURL = "postgres://olx:olx_local@localhost:5432/olx?sslmode=disable"
	titlePrefix            = "e2e-"
)

type listing struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Price       int64  `json:"price"`
	City        string `json:"city"`
	CreatedAt   string `json:"created_at"`
}

type apiError struct {
	Error struct {
		Error   string            `json:"error"`
		Code    string            `json:"code"`
		Details map[string]string `json:"details"`
	} `json:"error"`
}

// setup runs the real router against the local Postgres (make db-up) and
// removes every row the tests created. The test is skipped if there is no database.
func setup(t *testing.T) (*httptest.Server, *sql.DB) {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = defaultTestDatabaseURL
	}
	conn, err := db.Connect(dsn)
	if err != nil {
		t.Skipf("database not available, run make db-up: %v", err)
	}

	clean := func() { conn.Exec("DELETE FROM listings WHERE title LIKE $1", titlePrefix+"%") }
	clean()
	t.Cleanup(func() { clean(); conn.Close() })

	srv := httptest.NewServer(New(conn, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(srv.Close)
	return srv, conn
}

func do(t *testing.T, method, url, body string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func create(t *testing.T, srv *httptest.Server, body string) *http.Response {
	t.Helper()
	return do(t, http.MethodPost, srv.URL+"/listings", body, map[string]string{"Content-Type": "application/json"})
}

func decode[T any](t *testing.T, res *http.Response) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
		t.Fatalf("response is not the expected JSON: %v", err)
	}
	return v
}

func countByTitle(t *testing.T, conn *sql.DB, title string) int {
	t.Helper()
	var n int
	if err := conn.QueryRow("SELECT count(*) FROM listings WHERE title = $1", title).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func validBody(title string) string {
	return `{"title":"` + title + `","description":"d","price":10,"city":"Mumbai"}`
}

func TestHealth(t *testing.T) {
	srv, _ := setup(t)

	res := do(t, http.MethodGet, srv.URL+"/health", "", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content type = %q", ct)
	}
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	srv, _ := setup(t)

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/health"},
		{http.MethodGet, "/listings"},
		{http.MethodGet, "/does-not-exist"},
		{http.MethodDelete, "/listings/not-a-uuid"},
	} {
		res := do(t, tc.method, srv.URL+tc.path, "", nil)
		if got := res.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s %s: X-Content-Type-Options = %q", tc.method, tc.path, got)
		}
		if got := res.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s %s: Cache-Control = %q", tc.method, tc.path, got)
		}
		if got := res.Header.Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'none'") {
			t.Errorf("%s %s: Content-Security-Policy = %q", tc.method, tc.path, got)
		}
	}
}

func TestRequestID(t *testing.T) {
	srv, _ := setup(t)

	t.Run("generated when absent", func(t *testing.T) {
		res := do(t, http.MethodGet, srv.URL+"/health", "", nil)
		if len(res.Header.Get("X-Request-ID")) != 36 {
			t.Errorf("expected a generated UUID, got %q", res.Header.Get("X-Request-ID"))
		}
	})

	t.Run("safe client value is echoed", func(t *testing.T) {
		res := do(t, http.MethodGet, srv.URL+"/health", "", map[string]string{"X-Request-ID": "trace-abc_123.4"})
		if got := res.Header.Get("X-Request-ID"); got != "trace-abc_123.4" {
			t.Errorf("got %q", got)
		}
	})

	for name, bad := range map[string]string{
		"too long":       strings.Repeat("a", 65),
		"has spaces":     "bad id",
		"has quotes":     `a"b`,
		"log injection":  `x","level":"FATAL`,
		"html":           "<script>alert(1)</script>",
		"path traversal": "../../etc/passwd",
		"sql":            "1' OR '1'='1",
		"non-ascii":      "préfix-ünï",
	} {
		t.Run("unsafe value replaced: "+name, func(t *testing.T) {
			res := do(t, http.MethodGet, srv.URL+"/health", "", map[string]string{"X-Request-ID": bad})
			got := res.Header.Get("X-Request-ID")
			if got == bad || len(got) != 36 {
				t.Errorf("unsafe request id must be replaced by a UUID, got %q", got)
			}
		})
	}
}

func TestUnknownRouteReturnsJSON(t *testing.T) {
	srv, _ := setup(t)

	for _, path := range []string{"/nope", "/admin/users", "/listings/abc/extra"} {
		res := do(t, http.MethodGet, srv.URL+path, "", nil)
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404", path, res.StatusCode)
			continue
		}
		if got := decode[apiError](t, res).Error.Code; got != "not_found" {
			t.Errorf("GET %s: code = %q", path, got)
		}
	}
}

func TestWrongMethodReturns405WithAllowHeader(t *testing.T) {
	srv, _ := setup(t)

	for _, tc := range []struct{ method, path, allow string }{
		{http.MethodPatch, "/listings", "GET, POST"},
		{http.MethodPut, "/listings", "GET, POST"},
		{http.MethodDelete, "/listings", "GET, POST"},
		{http.MethodPut, "/listings/00000000-0000-0000-0000-000000000000", "DELETE"},
		{http.MethodGet, "/listings/00000000-0000-0000-0000-000000000000", "DELETE"},
	} {
		res := do(t, tc.method, srv.URL+tc.path, "", nil)
		if res.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: status = %d, want 405", tc.method, tc.path, res.StatusCode)
			continue
		}
		if got := res.Header.Get("Allow"); got != tc.allow {
			t.Errorf("%s %s: Allow = %q, want %q", tc.method, tc.path, got, tc.allow)
		}
		if got := decode[apiError](t, res).Error.Code; got != "method_not_allowed" {
			t.Errorf("%s %s: code = %q", tc.method, tc.path, got)
		}
	}
}

func TestListingLifecycle(t *testing.T) {
	srv, conn := setup(t)
	title := titlePrefix + "lifecycle"

	res := create(t, srv, validBody(title))
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", res.StatusCode)
	}
	created := decode[listing](t, res)
	if created.ID == "" || created.CreatedAt == "" || created.Title != title || created.Price != 10 || created.City != "Mumbai" {
		t.Fatalf("unexpected created listing %+v", created)
	}

	inList := func() bool {
		listRes := do(t, http.MethodGet, srv.URL+"/listings", "", nil)
		if listRes.StatusCode != http.StatusOK {
			t.Fatalf("list status = %d", listRes.StatusCode)
		}
		for _, l := range decode[[]listing](t, listRes) {
			if l.ID == created.ID {
				return true
			}
		}
		return false
	}
	if !inList() {
		t.Fatal("created listing missing from GET /listings")
	}

	del := do(t, http.MethodDelete, srv.URL+"/listings/"+created.ID, "", nil)
	if del.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", del.StatusCode)
	}
	if countByTitle(t, conn, title) != 0 || inList() {
		t.Fatal("listing still present after delete")
	}

	again := do(t, http.MethodDelete, srv.URL+"/listings/"+created.ID, "", nil)
	if again.StatusCode != http.StatusNotFound {
		t.Fatalf("second delete status = %d, want 404", again.StatusCode)
	}
	if got := decode[apiError](t, again).Error.Code; got != "not_found" {
		t.Errorf("code = %q", got)
	}
}

func TestListIsNeverNull(t *testing.T) {
	srv, conn := setup(t)
	// Not asserting emptiness of the shared table, only the JSON shape: always an array.
	_ = conn
	res := do(t, http.MethodGet, srv.URL+"/listings", "", nil)
	body, _ := io.ReadAll(res.Body)
	if !strings.HasPrefix(strings.TrimSpace(string(body)), "[") {
		t.Fatalf("list must be a JSON array, got %.40s", body)
	}
}

func TestDeleteRejectsInvalidIDs(t *testing.T) {
	srv, conn := setup(t)

	var before int
	conn.QueryRow("SELECT count(*) FROM listings").Scan(&before)

	for _, id := range []string{
		"not-a-uuid",
		"123",
		"1' OR '1'='1",
		"1; DROP TABLE listings;--",
		"%27%20OR%20%271%27%3D%271",
		"..%2F..%2Fetc%2Fpasswd",
		"00000000-0000-0000-0000-00000000000g",
	} {
		res := do(t, http.MethodDelete, srv.URL+"/listings/"+url.PathEscape(id), "", nil)
		// Escaped or raw, the request must be refused and never reach the database.
		if res.StatusCode != http.StatusBadRequest && res.StatusCode != http.StatusNotFound {
			t.Errorf("DELETE %q: status = %d, want 400 or 404", id, res.StatusCode)
		}
	}

	res := do(t, http.MethodDelete, srv.URL+"/listings/not-a-uuid", "", nil)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", res.StatusCode)
	}
	if got := decode[apiError](t, res).Error.Code; got != "invalid_id" {
		t.Errorf("code = %q, want invalid_id", got)
	}

	var after int
	conn.QueryRow("SELECT count(*) FROM listings").Scan(&after)
	if after != before {
		t.Errorf("row count changed from %d to %d", before, after)
	}
}

func TestDeleteUnknownIDReturns404(t *testing.T) {
	srv, _ := setup(t)
	res := do(t, http.MethodDelete, srv.URL+"/listings/00000000-0000-0000-0000-000000000000", "", nil)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", res.StatusCode)
	}
}

func TestSQLInjectionIsStoredAsPlainText(t *testing.T) {
	srv, conn := setup(t)

	payloads := []string{
		titlePrefix + `'); DROP TABLE listings;--`,
		titlePrefix + `' OR '1'='1`,
		titlePrefix + `"; DELETE FROM listings; --`,
	}
	for _, title := range payloads {
		body, _ := json.Marshal(map[string]any{"title": title, "description": "d", "price": 1, "city": "Pune"})
		res := create(t, srv, string(body))
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("payload %q: status = %d", title, res.StatusCode)
		}
		if got := decode[listing](t, res).Title; got != title {
			t.Errorf("title altered: got %q want %q", got, title)
		}
		if countByTitle(t, conn, title) != 1 {
			t.Errorf("payload %q was not stored literally", title)
		}
	}

	var n int
	if err := conn.QueryRow("SELECT count(*) FROM listings").Scan(&n); err != nil {
		t.Fatalf("listings table is gone: %v", err)
	}
}

func TestScriptPayloadIsReturnedAsInertJSON(t *testing.T) {
	srv, _ := setup(t)
	title := titlePrefix + `<script>alert(1)</script>`

	body, _ := json.Marshal(map[string]any{"title": title, "description": "<img src=x onerror=alert(1)>", "price": 1, "city": "Pune"})
	res := create(t, srv, string(body))
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content type = %q", ct)
	}
	if res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("nosniff header missing")
	}
	raw, _ := io.ReadAll(res.Body)
	if strings.Contains(string(raw), "<script>") {
		t.Errorf("raw HTML must be escaped in JSON output: %s", raw)
	}
}

func TestCreateValidation(t *testing.T) {
	srv, conn := setup(t)

	var before int
	conn.QueryRow("SELECT count(*) FROM listings").Scan(&before)

	long := func(n int) string { return strings.Repeat("a", n) }
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantCode   string
		wantField  string
	}{
		{"empty body", ``, 400, "malformed_json", ""},
		{"broken json", `{"title":`, 400, "malformed_json", ""},
		{"plain text", `hello`, 400, "malformed_json", ""},
		{"array instead of object", `[]`, 422, "validation_failed", "body"},
		{"two objects", validBody("x") + validBody("y"), 400, "malformed_json", ""},
		{"price as string", `{"title":"e2e-a","description":"d","price":"$99","city":"c"}`, 422, "validation_failed", "price"},
		{"price as float", `{"title":"e2e-a","description":"d","price":9.5,"city":"c"}`, 422, "validation_failed", "price"},
		{"price as huge number", `{"title":"e2e-a","description":"d","price":99999999999999999999,"city":"c"}`, 422, "validation_failed", "price"},
		{"title as number", `{"title":5,"description":"d","price":1,"city":"c"}`, 422, "validation_failed", "title"},
		{"null title", `{"title":null,"description":"d","price":1,"city":"c"}`, 422, "validation_failed", "title"},
		{"missing fields", `{}`, 422, "validation_failed", "title"},
		{"zero price", `{"title":"e2e-a","description":"d","price":0,"city":"c"}`, 422, "validation_failed", "price"},
		{"negative price", `{"title":"e2e-a","description":"d","price":-1,"city":"c"}`, 422, "validation_failed", "price"},
		{"price over limit", `{"title":"e2e-a","description":"d","price":1000000000001,"city":"c"}`, 422, "validation_failed", "price"},
		{"NUL in title", `{"title":"e2e-a\u0000b","description":"d","price":1,"city":"c"}`, 422, "validation_failed", "title"},
		{"NUL in description", `{"title":"e2e-a","description":"d\u0000","price":1,"city":"c"}`, 422, "validation_failed", "description"},
		{"NUL in city", `{"title":"e2e-a","description":"d","price":1,"city":"\u0000"}`, 422, "validation_failed", "city"},
		{"whitespace title", `{"title":"   ","description":"d","price":1,"city":"c"}`, 422, "validation_failed", "title"},
		{"long title", `{"title":"` + long(101) + `","description":"d","price":1,"city":"c"}`, 422, "validation_failed", "title"},
		{"long description", `{"title":"e2e-a","description":"` + long(2001) + `","price":1,"city":"c"}`, 422, "validation_failed", "description"},
		{"long city", `{"title":"e2e-a","description":"d","price":1,"city":"` + long(61) + `"}`, 422, "validation_failed", "city"},
		{"client sets id", `{"id":"00000000-0000-0000-0000-000000000001","title":"e2e-a","description":"d","price":1,"city":"c"}`, 422, "validation_failed", "id"},
		{"client sets created_at", `{"created_at":"2001-01-01T00:00:00Z","title":"e2e-a","description":"d","price":1,"city":"c"}`, 422, "validation_failed", "created_at"},
		{"unknown field", `{"title":"e2e-a","description":"d","price":1,"city":"c","is_admin":true}`, 422, "validation_failed", "is_admin"},
		{"body over 1 MiB", `{"title":"` + long(1<<20+10) + `"}`, 413, "payload_too_large", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := create(t, srv, tc.body)
			if res.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", res.StatusCode, tc.wantStatus)
			}
			env := decode[apiError](t, res)
			if env.Error.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", env.Error.Code, tc.wantCode)
			}
			if tc.wantField != "" {
				if _, ok := env.Error.Details[tc.wantField]; !ok {
					t.Errorf("details %v missing %q", env.Error.Details, tc.wantField)
				}
			}
		})
	}

	var after int
	conn.QueryRow("SELECT count(*) FROM listings").Scan(&after)
	if after != before {
		t.Errorf("rejected requests must insert nothing: before %d, after %d", before, after)
	}
}

func TestCreateTrimsWhitespace(t *testing.T) {
	srv, _ := setup(t)
	res := create(t, srv, `{"title":"   e2e-trim  ","description":" d ","price":1,"city":"  Pune "}`)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d", res.StatusCode)
	}
	got := decode[listing](t, res)
	if got.Title != "e2e-trim" || got.Description != "d" || got.City != "Pune" {
		t.Errorf("fields not trimmed: %+v", got)
	}
}

func TestCreateAcceptsUnicode(t *testing.T) {
	srv, _ := setup(t)
	title := titlePrefix + "फ़ोन 📱"
	body, _ := json.Marshal(map[string]any{"title": title, "description": "बढ़िया", "price": 500, "city": "वाराणसी"})
	res := create(t, srv, string(body))
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if got := decode[listing](t, res); got.Title != title || got.City != "वाराणसी" {
		t.Errorf("unicode altered: %+v", got)
	}
}

func TestConcurrentCreates(t *testing.T) {
	srv, conn := setup(t)

	const workers = 30
	var wg sync.WaitGroup
	statuses := make([]int, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res, err := http.Post(srv.URL+"/listings", "application/json", strings.NewReader(validBody(titlePrefix+"concurrent")))
			if err != nil {
				return
			}
			defer res.Body.Close()
			statuses[i] = res.StatusCode
		}(i)
	}
	wg.Wait()

	for i, s := range statuses {
		if s != http.StatusCreated {
			t.Errorf("request %d: status = %d", i, s)
		}
	}
	if n := countByTitle(t, conn, titlePrefix+"concurrent"); n != workers {
		t.Errorf("rows = %d, want %d", n, workers)
	}
}
