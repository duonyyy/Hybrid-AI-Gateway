package main

import (
	"io"
	"net/http"
	"os"
	"time"
)

func main() {
	endpoint := os.Getenv("GATEWAY_HEALTHCHECK_URL")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:8081/readyz"
	}
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get(endpoint)
	if err != nil {
		os.Exit(1)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		os.Exit(1)
	}
}
