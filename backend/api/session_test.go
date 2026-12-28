package api

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestIsHTTPS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name      string
		tls       bool
		forwarded string
		want      bool
	}{
		{name: "plain HTTP", want: false},
		{name: "direct TLS", tls: true, want: true},
		{name: "reverse proxy TLS", forwarded: "https", want: true},
		{name: "first forwarded protocol", forwarded: "https, http", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://example.com/", nil)
			if tt.tls {
				req.TLS = &tls.ConnectionState{}
			}
			if tt.forwarded != "" {
				req.Header.Set("X-Forwarded-Proto", tt.forwarded)
			}
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = req
			if got := requestIsHTTPS(ctx); got != tt.want {
				t.Fatalf("requestIsHTTPS() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCrossSiteSessionCookieIsExplicitlySecure(t *testing.T) {
	t.Setenv("SUI_SESSION_SAME_SITE", "none")
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://api.example/api/login", nil)
	options := sessionCookieOptions(ctx)
	if options.SameSite != http.SameSiteNoneMode || !options.Secure || !options.HttpOnly {
		t.Fatalf("cross-site cookie options = %#v", options)
	}
}

func TestTsubasaPairingOrigin(t *testing.T) {
	for _, tc := range []struct {
		peer, origin, forwarded string
		allowed                 bool
	}{
		{"127.0.0.1:1234", "http://localhost:8080/", "", true},
		{"[::1]:1234", "http://[::1]:8080/", "", true},
		{"127.0.0.1:1234", "http://example.org/", "https", true},
		{"127.0.0.1:1234", "http://example.org/", "", false},
		{"192.0.2.1:1234", "http://localhost/", "https", false},
		{"192.0.2.1:1234", "https://example.org/", "", true},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, tc.origin, nil)
		c.Request.RemoteAddr = tc.peer
		c.Request.Header.Set("X-Forwarded-Proto", tc.forwarded)
		if canPairLocally(c) != tc.allowed {
			t.Fatalf("pairing origin %s from %s", tc.origin, tc.peer)
		}
	}
}
