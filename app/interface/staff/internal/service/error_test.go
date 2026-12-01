package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	commonv1 "github.com/dxinli/xianke/api/common/v1"
)

// TestErrorContract 是错误码试点：锁定 API-err-01 的三件事——
// code 决定 HTTP 状态码、reason 是客户端分支依据、错误可被包装后还原。
func TestErrorContract(t *testing.T) {
	err := commonv1.ErrorStoreNotFound("门店 %s 不存在", "S001")

	if got, want := kerrors.Code(err), http.StatusNotFound; got != want {
		t.Fatalf("Code() = %d, want %d", got, want)
	}
	if got, want := kerrors.Reason(err), "STORE_NOT_FOUND"; got != want {
		t.Fatalf("Reason() = %q, want %q", got, want)
	}
	if got, want := kerrors.FromError(err).Message, "门店 S001 不存在"; got != want {
		t.Fatalf("Message = %q, want %q", got, want)
	}
	if !commonv1.IsStoreNotFound(err) {
		t.Fatal("IsStoreNotFound(err) = false, want true")
	}
	if commonv1.IsStoreNotOpen(err) {
		t.Fatal("IsStoreNotOpen(err) = true, want false")
	}

	// 上层用 %w 包装后仍要能还原，否则 repo/biz 边界没法加根因（Kratos errors 文档“分层”一节）。
	wrapped := fmt.Errorf("load store S001: %w", err)
	if !commonv1.IsStoreNotFound(wrapped) {
		t.Fatal("IsStoreNotFound(wrapped) = false, want true")
	}
}

func TestErrorEncoderWritesStatusAndReason(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/staff/stores/S001", nil)

	khttp.DefaultErrorEncoder(rec, req, commonv1.ErrorStoreNotFound("门店 %s 不存在", "S001"))

	if got, want := rec.Code, http.StatusNotFound; got != want {
		t.Fatalf("HTTP status = %d, want %d", got, want)
	}

	var body struct {
		Code    int32  `json:"code"`
		Reason  string `json:"reason"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if body.Code != http.StatusNotFound {
		t.Errorf("body.code = %d, want %d", body.Code, http.StatusNotFound)
	}
	if body.Reason != "STORE_NOT_FOUND" {
		t.Errorf("body.reason = %q, want %q", body.Reason, "STORE_NOT_FOUND")
	}
	if body.Message != "门店 S001 不存在" {
		t.Errorf("body.message = %q, want %q", body.Message, "门店 S001 不存在")
	}
}

func TestIsHelpersRejectNil(t *testing.T) {
	if commonv1.IsStoreNotFound(nil) {
		t.Fatal("IsStoreNotFound(nil) = true, want false")
	}
	if commonv1.IsStateConflict(nil) {
		t.Fatal("IsStateConflict(nil) = true, want false")
	}
}
