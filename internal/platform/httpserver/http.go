// Package httpserver provides shared bounded HTTP listener defaults.
package httpserver

import (
	"net/http"
	"time"
)

func New(handler http.Handler) *http.Server {
	return &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
}
