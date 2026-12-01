package handler

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"yingce/backend/internal/auth"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
	"yingce/backend/internal/service"
)

func TestExternalAuthHTTPRequiresCSRFAndIsolatesBearer(t *testing.T) {
	router, db, cookie := profileHandlerFixture(t)
	svc := service.New(repository.New(db), t.TempDir())
	t.Cleanup(func() { _ = svc.Close() })
	RegisterExternalAuthRoutes(router.Group("/api"), svc)
	send := func(method, path, body, csrf, bearer string, withCookie bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if csrf != "" {
			req.Header.Set("X-Canvas-CSRF", csrf)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if withCookie {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: cookie})
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	decode := func(rec *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		if rec.Code != 200 {
			t.Fatalf("HTTP %d: %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data
	}
	challenge := decode(send("POST", "/api/external/auth/challenges", `{"clientId":"yingce-cli","deviceLabel":"test","space":{"type":"personal"},"scopes":["canvas.read"],"resourceSelector":{"mode":"all_in_space"}}`, "", "", false))
	path := "/api/auth/device-challenges/" + challenge["userCode"].(string)
	if rec := send("POST", path+"/decision", `{"approve":true,"scopes":["canvas.read"]}`, "", "", true); rec.Code != 403 {
		t.Fatalf("missing CSRF accepted: %d", rec.Code)
	}
	view := decode(send("GET", path, "", "", "", true))
	decode(send("POST", path+"/decision", `{"approve":true,"scopes":["canvas.read"]}`, view["csrfToken"].(string), "", true))
	exchange, _ := json.Marshal(map[string]any{"deviceCode": challenge["deviceCode"], "exchangeId": "http-exchange-1"})
	token := decode(send("POST", "/api/external/auth/exchange", string(exchange), "", "", false))["accessToken"].(string)
	decode(send("GET", "/api/external/me", "", "", token, false))
	if rec := send("GET", "/api/auth/profile", "", "", token, false); rec.Code != 401 {
		t.Fatalf("external token entered cookie API: %d", rec.Code)
	}
	if rec := send("GET", "/api/external/me", "", "", "", true); rec.Code != 401 {
		t.Fatalf("cookie entered bearer API: %d", rec.Code)
	}
	if rec := send("DELETE", "/api/external/auth/grants/other-grant", "", "", token, false); rec.Code != 403 {
		t.Fatalf("foreign grant revoke accepted: %d", rec.Code)
	}
	// Only a database fixture is oversized; no large physical file is written.
	if err := db.Create(&model.Resource{ID: "oversized", UserID: "profile-user", Size: 1 << 40, Status: model.ResourceStatusReady, ObjectKey: "oversized"}).Error; err != nil {
		t.Fatal(err)
	}
	since := time.Now().Add(-8 * 24 * time.Hour)
	if err := db.Create(&model.UserStorageState{UserID: "profile-user", OverLimitSince: &since}).Error; err != nil {
		t.Fatal(err)
	}
	called := false
	router.POST("/api/external/storage-test", func(c *gin.Context) {
		if _, good := RequireExternalPrincipal(c, svc); good {
			called = true
			ok(c, gin.H{"saved": true})
		}
	})
	if rec := send("POST", "/api/external/storage-test", `{}`, "", token, false); rec.Code != 403 || !strings.Contains(rec.Body.String(), "storage_read_only") {
		t.Fatalf("external storage guard status=%d body=%s", rec.Code, rec.Body.String())
	}
	if called {
		t.Fatal("read-only mutation reached handler")
	}
	decode(send("POST", "/api/external/auth/revoke", `{}`, "", token, false))
}
