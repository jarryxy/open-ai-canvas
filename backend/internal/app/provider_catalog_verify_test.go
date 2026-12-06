package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompShareCatalogKeyVerification(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		wantError string
	}{
		{"balance", 200, `{"total_points":100.5,"reserved_points":1,"available_points":99.5}`, ""},
		{"zero balance", 200, `{"total_points":0,"reserved_points":0,"available_points":0}`, ""},
		{"bad key", 401, `{"error":"invalid api key"}`, "鉴权失败"},
		{"forbidden", 403, `{}`, "鉴权失败"},
		{"business error", 200, `{"RetCode":8039,"Message":"failed"}`, "余额验证失败"},
		{"error with balance", 200, `{"error":{"message":"failed"},"total_points":0,"reserved_points":0,"available_points":0}`, "余额验证失败"},
		{"empty", 200, `{}`, "余额验证失败"},
		{"invalid JSON", 200, `<html>login</html>`, "余额验证失败"},
		{"wrong type", 200, `{"total_points":"0","reserved_points":0,"available_points":0}`, "余额验证失败"},
		{"server failure", 500, `{}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodGet || r.URL.Path != "/minimax/v2/query/point_usage_summary" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer sk-ml-fixture" {
					t.Errorf("unexpected verification request: method=%s path=%s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			got, err := verifyCompShareCatalogKey(context.Background(), server.URL+"/", "sk-ml-fixture")
			if calls != 1 {
				t.Fatalf("calls=%d", calls)
			}
			if tc.wantError != "" || tc.status >= 400 {
				if err == nil || got != nil || (tc.wantError != "" && !strings.Contains(err.Error(), tc.wantError)) {
					t.Fatalf("result=%+v err=%v", got, err)
				}
				return
			}
			if err != nil || got.VerificationMethod != "balance" || got.UpstreamModelCount != 0 || len(got.AvailableModels) != 0 || len(got.MissingModels) != 0 {
				t.Fatalf("result=%+v err=%v", got, err)
			}
		})
	}
}

func TestCompShareCatalogKeyVerificationRejectsPrivateHost(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "")
	if _, err := verifyCompShareCatalogKey(context.Background(), "http://127.0.0.1:12345", "fixture"); err == nil {
		t.Fatal("private upstream accepted")
	}
}
