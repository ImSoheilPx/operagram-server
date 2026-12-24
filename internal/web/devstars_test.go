package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDevStarsPageHandsOffCredentials(t *testing.T) {
	h, err := NewHandler(Config{
		StickerSets:   fakeResolver{},
		PublicBaseURL: "https://links.example.test",
		WebBaseURL:    "https://web.example.test",
		AppName:       "Example",
	})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/payments/dev-stars?form_id=4242", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"telesrv_dev", "payment_form_submit", `data-form-id="4242"`, "TelegramWebviewProxy", "postMessage"} {
		if !strings.Contains(body, want) {
			t.Fatalf("page body missing %q:\n%s", want, body)
		}
	}
	if xfo := rec.Header().Get("X-Frame-Options"); xfo != "" {
		t.Fatalf("X-Frame-Options = %q, the web client frames this page", xfo)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "frame-ancestors 'self' https://links.example.test https://web.example.test") {
		t.Fatalf("CSP = %q", csp)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	for _, path := range []string{"/payments/dev-stars", "/payments/dev-stars?form_id=abc", "/payments/dev-stars?form_id=-1", "/payments/dev-stars?form_id=0"} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400", path, rec.Code)
		}
	}

	// Other /payments/ paths stay 404 (not the landing page, not the username route).
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/payments/other", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/payments/other: status = %d, want 404", rec.Code)
	}
}
