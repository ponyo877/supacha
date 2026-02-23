package main

import (
	"net/http"
)

// roundTripFunc is a helper type for mocking HTTP transports in tests.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
