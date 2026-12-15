// Command sign prints a signed URL for the edge cache demo.
//
//	go run ./cmd/sign --url 'http://localhost:8080/asset' --secret "$EDGE_SIGNING_SECRET"
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"go.zerohttp.dev/zerohttp/v2/middleware/signedurl"
)

func main() {
	rawURL := flag.String("url", "", "URL to sign (required)")
	secret := flag.String("secret", os.Getenv("EDGE_SIGNING_SECRET"), "HMAC secret (default: EDGE_SIGNING_SECRET)")
	ttl := flag.Duration("ttl", 5*time.Minute, "signature lifetime")
	flag.Parse()

	signed, err := sign(*rawURL, *secret, *ttl)
	if err != nil {
		flag.Usage()
		log.Fatal(err)
	}
	fmt.Println(signed)
}

// sign validates the inputs and returns the signed URL.
func sign(rawURL, secret string, ttl time.Duration) (string, error) {
	if rawURL == "" || secret == "" {
		return "", errors.New("--url and --secret (or EDGE_SIGNING_SECRET) are required")
	}
	if len(secret) < 32 {
		return "", errors.New("--secret must be at least 32 bytes")
	}

	signer := signedurl.NewSigner(signedurl.Config{Secret: []byte(secret)})
	return signer.Sign(rawURL, http.MethodGet, time.Now().Add(ttl))
}
