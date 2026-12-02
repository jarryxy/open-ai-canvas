package app

import (
	"errors"
	"fmt"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func TestNormalizeTaskAdmissionError(t *testing.T) {
	pool := &repository.InsufficientPoolCreditsError{Capability: "video", ImageAvailable: 100}
	for _, tc := range []struct {
		name    string
		err     error
		message string
	}{
		{"pool", pool, pool.Error()},
		{"balance", repository.ErrInsufficientCredits, "积分不足，请先使用兑换码充值"},
		{"limit", repository.ErrActiveTaskLimit, "同时排队或运行的任务最多 7 个，请等待已有任务完成"},
		{"model", repository.ErrLogicalModelUnavailable, "所选模型已停用、归档或配置已更新，请重新选择"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, input := range []error{tc.err, fmt.Errorf("transaction: %w", tc.err)} {
				got := normalizeTaskAdmissionError(input, 7)
				var appErr *AppError
				if !errors.As(got, &appErr) || appErr.Status != 400 || appErr.Message != tc.message {
					t.Fatalf("unexpected admission error: %#v", got)
				}
			}
		})
	}
	for _, input := range []error{nil, errors.New("积分不足 internal database failure"), BadAuthRequest("existing business error")} {
		if got := normalizeTaskAdmissionError(input, 7); got != input {
			t.Fatalf("unclassified error changed: %v -> %v", input, got)
		}
	}
}

func TestCreateTaskInsufficientCreditsRemainsBusinessError(t *testing.T) {
	s, db, _, _ := creationTestService(t)
	if err := db.Model(&model.CreditAccount{}).Where("user_id = ?", "user").Update("available_microcredits", 0).Error; err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTask("user", creationTextRequest())
	var appErr *AppError
	if task != nil || !errors.As(err, &appErr) || appErr.Status != 400 || appErr.Message != "积分不足，请先使用兑换码充值" {
		t.Fatalf("task=%v error=%v", task, err)
	}
}
