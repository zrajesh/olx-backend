package handlers

import (
	"strings"
	"testing"
)

func validRequest() createListingRequest {
	return createListingRequest{
		Title:       "Phone",
		Description: "A great phone",
		Price:       99,
		City:        "Mumbai",
	}
}

func TestCreateListingRequestValidate(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(r *createListingRequest)
		wantFields []string
	}{
		{"valid", func(r *createListingRequest) {}, nil},
		{"empty title", func(r *createListingRequest) { r.Title = "" }, []string{"title"}},
		{"title too long", func(r *createListingRequest) { r.Title = strings.Repeat("a", maxTitleLen+1) }, []string{"title"}},
		{"title at limit", func(r *createListingRequest) { r.Title = strings.Repeat("a", maxTitleLen) }, nil},
		{"title counts runes not bytes", func(r *createListingRequest) { r.Title = strings.Repeat("é", maxTitleLen) }, nil},
		{"NUL in title", func(r *createListingRequest) { r.Title = "a\x00b" }, []string{"title"}},
		{"NUL in description", func(r *createListingRequest) { r.Description = "a\x00b" }, []string{"description"}},
		{"NUL in city", func(r *createListingRequest) { r.City = "a\x00b" }, []string{"city"}},
		{"empty description", func(r *createListingRequest) { r.Description = "" }, []string{"description"}},
		{"description too long", func(r *createListingRequest) { r.Description = strings.Repeat("a", maxDescriptionLen+1) }, []string{"description"}},
		{"empty city", func(r *createListingRequest) { r.City = "" }, []string{"city"}},
		{"city too long", func(r *createListingRequest) { r.City = strings.Repeat("a", maxCityLen+1) }, []string{"city"}},
		{"zero price", func(r *createListingRequest) { r.Price = 0 }, []string{"price"}},
		{"negative price", func(r *createListingRequest) { r.Price = -5 }, []string{"price"}},
		{"price at limit", func(r *createListingRequest) { r.Price = maxPrice }, nil},
		{"price over limit", func(r *createListingRequest) { r.Price = maxPrice + 1 }, []string{"price"}},
		{"everything wrong", func(r *createListingRequest) { *r = createListingRequest{} }, []string{"title", "description", "city", "price"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := validRequest()
			tc.mutate(&req)
			req.normalize()
			got := req.validate()

			if len(got) != len(tc.wantFields) {
				t.Fatalf("got %d problems %v, want fields %v", len(got), got, tc.wantFields)
			}
			for _, f := range tc.wantFields {
				if _, ok := got[f]; !ok {
					t.Errorf("expected a problem for %q, got %v", f, got)
				}
			}
		})
	}
}

func TestNormalizeTrimsWhitespace(t *testing.T) {
	req := createListingRequest{Title: "  Phone ", Description: "\tgood\n", Price: 1, City: " Pune  "}
	req.normalize()

	if req.Title != "Phone" || req.Description != "good" || req.City != "Pune" {
		t.Fatalf("fields not trimmed: %+v", req)
	}

	blank := createListingRequest{Title: "   ", Description: "x", Price: 1, City: "Pune"}
	blank.normalize()
	if _, ok := blank.validate()["title"]; !ok {
		t.Fatal("a whitespace-only title must be rejected")
	}
}
