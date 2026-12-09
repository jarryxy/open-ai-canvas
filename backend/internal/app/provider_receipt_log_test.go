package app

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/protocol"
)

func TestProtocolReceiptLogOutcome(t *testing.T) {
	for _, tc := range []struct {
		name       string
		state      protocol.Status
		httpCode   int
		parseErr   error
		requestErr error
		want       model.ApiCallStatus
		code       string
	}{
		{"completed", protocol.StatusSucceeded, 200, nil, nil, model.ApiCallStatusSucceeded, ""},
		{"pending", protocol.StatusPending, 200, nil, nil, model.ApiCallStatusSucceeded, ""},
		{"processing", protocol.StatusProcessing, 200, nil, nil, model.ApiCallStatusSucceeded, ""},
		{"failed", protocol.StatusFailed, 200, nil, nil, model.ApiCallStatusFailed, "task_failed"},
		{"cancelled", protocol.StatusCancelled, 200, nil, nil, model.ApiCallStatusFailed, "task_cancelled"},
		{"parse error retains successful HTTP-style envelope fallback", protocol.StatusSucceeded, 200, errors.New("invalid response"), nil, model.ApiCallStatusSucceeded, ""},
		{"parse error retains business failure fallback", protocol.StatusFailed, 200, errors.New("invalid response"), nil, model.ApiCallStatusFailed, "provider_failed"},
		{"HTTP failure", protocol.StatusSucceeded, 500, nil, nil, model.ApiCallStatusFailed, ""},
		{"network failure", protocol.StatusSucceeded, 200, nil, context.DeadlineExceeded, model.ApiCallStatusFailed, "upstream_timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, db := generationLogService(t)
			ctx := context.WithValue(context.Background(), providerAnalyticsKey{}, providerAnalyticsContext{
				Service: s, UserID: "owner", Capability: "video", RequestKind: "create",
				ProtocolReceipt: &protocolHTTPReceipt{parse: func([]byte) (protocol.CreateResult, error) {
					return protocol.CreateResult{TaskID: "upstream", Status: tc.state, Message: "provider reason"}, tc.parseErr
				}},
			})
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://upstream.invalid/v1/videos/generations", nil)
			if err != nil {
				t.Fatal(err)
			}
			body := []byte(`{"code":200,"data":{"status":"completed"}}`)
			if tc.parseErr != nil && tc.state == protocol.StatusFailed {
				body = []byte(`{"code":200,"data":{"status":"failed","error":{"code":"provider_failed","message":"provider reason"}}}`)
			}
			if tc.httpCode >= 400 || tc.requestErr != nil {
				body = nil
			}
			recordProviderRequest(req, time.Now(), tc.httpCode, body, tc.requestErr)
			var log model.ApiCallLog
			if err := db.First(&log).Error; err != nil {
				t.Fatal(err)
			}
			if log.Status != tc.want || log.ErrorCode != tc.code {
				t.Fatalf("status=%s code=%q error=%q", log.Status, log.ErrorCode, log.Error)
			}
			if tc.want == model.ApiCallStatusSucceeded && log.Error != "" {
				t.Fatalf("stale error: %q", log.Error)
			}
			if (tc.state == protocol.StatusFailed || tc.state == protocol.StatusCancelled) && log.Error != "provider reason" {
				t.Fatalf("missing reason: %q", log.Error)
			}
		})
	}
}
