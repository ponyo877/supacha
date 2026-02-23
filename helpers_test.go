package main

import (
	"net/http"
	"testing"
)

// roundTripFunc is a helper type for mocking HTTP transports in tests.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// setTestJPYRates はテスト用に jpyRates を一時的に差し替える。
// t.Cleanup で init() のデフォルト値に復元する。
func setTestJPYRates(t *testing.T, rates map[string]float64) {
	t.Helper()
	setJPYRates(rates)
	t.Cleanup(func() { setJPYRates(map[string]float64{"JPY": 1}) })
}
