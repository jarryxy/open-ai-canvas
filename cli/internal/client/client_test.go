package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOrigins(t *testing.T) {
	for _, v := range []string{"http://studio.example.com", "https://user:pass@example.com", "https://example.com/api", "https://example.com?token=x", "file:///tmp/x"} {
		if _, e := NormalizeOrigin(v, true); e == nil {
			t.Errorf("accepted %s", v)
		}
	}
	if _, e := NormalizeOrigin("http://127.0.0.1:8080", false); e == nil {
		t.Fatal("HTTP development must be explicit")
	}
	if s, e := NormalizeOrigin("http://127.0.0.1:8080/", true); e != nil || s != "http://127.0.0.1:8080" {
		t.Fatal(s, e)
	}
}
func TestNoRedirectCredentials(t *testing.T) {
	hits := 0
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer destination.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	c := New(origin.URL)
	c.Token = func(context.Context) (string, error) { return "secret", nil }
	if _, e := c.Do(context.Background(), "GET", "/api/external/me", nil, true); e == nil {
		t.Fatal("redirect accepted")
	}
	if hits != 0 {
		t.Fatal("redirect followed")
	}
}
func TestBusinessErrorOnHTTP200(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"code":12,"reason":"cost_limit_exceeded","msg":"limit","data":null}`))
	}))
	defer s.Close()
	_, e := New(s.URL).Do(context.Background(), "POST", "/api/external/generations", nil, false)
	if e == nil || AsError(e).ExitCode() != 6 {
		t.Fatal(e)
	}
}
