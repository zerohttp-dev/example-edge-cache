package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.zerohttp.dev/zerohttp/v2/middleware/signedurl"
	"go.zerohttp.dev/zerohttp/v2/zhtest"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestSign(t *testing.T) {
	const rawURL = "https://edge.example/asset?x=1"

	signed, err := sign(rawURL, testSecret, 5*time.Minute)
	zhtest.AssertNoError(t, err)
	zhtest.AssertTrue(t, strings.HasPrefix(signed, "https://edge.example/asset?"))

	signer := signedurl.NewSigner(signedurl.Config{Secret: []byte(testSecret)})
	zhtest.AssertNoError(t, signer.Verify(signed, http.MethodGet, time.Now()))

	tampered := strings.Replace(signed, "x=1", "x=2", 1)
	if err := signer.Verify(tampered, http.MethodGet, time.Now()); err == nil {
		t.Fatal("expected verification to fail for a tampered URL")
	}
}

func TestSignErrors(t *testing.T) {
	tests := []struct {
		name   string
		rawURL string
		secret string
	}{
		{"missing url", "", testSecret},
		{"missing secret", "https://edge.example/asset", ""},
		{"short secret", "https://edge.example/asset", "short"},
		{"invalid url", "://bad", testSecret},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := sign(tt.rawURL, tt.secret, time.Minute); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
