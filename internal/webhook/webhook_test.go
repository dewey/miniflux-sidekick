package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandler(t *testing.T) {
	const body = `{"event_type":"new_entries"}`
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write([]byte(body))
	valid := hex.EncodeToString(mac.Sum(nil))

	tests := []struct {
		name      string
		signature string
		wantCode  int
		wantCalls int
	}{
		{"valid", valid, http.StatusNoContent, 1},
		{"wrong", strings.Repeat("0", 64), http.StatusUnauthorized, 0},
		{"missing", "", http.StatusUnauthorized, 0},
		{"not hex", "zz", http.StatusUnauthorized, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls int
			h := Handler("s3cret", func() { calls++ })
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/webhook", strings.NewReader(body))
			req.Header.Set("X-Miniflux-Signature", tt.signature)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.wantCode || calls != tt.wantCalls {
				t.Errorf("got code %d calls %d, want %d and %d", rec.Code, calls, tt.wantCode, tt.wantCalls)
			}
		})
	}
}
