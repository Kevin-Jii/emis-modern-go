// Package integration（集成）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：integration_test.go
// 功能说明：验证集成的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package integration

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

// TestDisabledAdaptersReturnStructuredUnavailableError 验证禁用状态适配器不可用状态错误的预期行为、异常边界和回归约束。
func TestDisabledAdaptersReturnStructuredUnavailableError(t *testing.T) {
	adapters := NewDisabledAdapters()
	_, err := adapters.MPI.GetPatientByCard(context.Background(), "CARD-1")
	if err == nil {
		t.Fatal("disabled MPI adapter must not return fake patient data")
	}
	if HTTPStatus(err) != http.StatusServiceUnavailable || PublicErrorCode(err) != string(ErrorUnavailable) {
		t.Fatalf("unexpected disabled adapter mapping: %v", err)
	}
}

// TestDisabledHISInfusionLabelOperationsNeverReturnSyntheticData 验证禁用状态院内系统输液标签操作数据的预期行为、异常边界和回归约束。
func TestDisabledHISInfusionLabelOperationsNeverReturnSyntheticData(t *testing.T) {
	his := NewDisabledAdapters().HIS
	page, err := his.ListInfusionLabels(context.Background(), InfusionLabelQuery{ProjectID: 12, PageNumber: 1, PageSize: 15})
	if err == nil || len(page.Rows) != 0 || HTTPStatus(err) != http.StatusServiceUnavailable {
		t.Fatalf("disabled HIS label query must fail without synthetic rows: page=%#v err=%v", page, err)
	}
	if err := his.UpdateInfusionLabelSort(context.Background(), InfusionLabelSortRequest{ProjectID: 12, PrescriptionNumber: "RX-1"}); err == nil {
		t.Fatal("disabled HIS sort mutation must fail explicitly")
	}
	if err := his.MarkInfusionLabelsPrinted(context.Background(), InfusionLabelsPrintedRequest{ProjectID: 12, PrescriptionNumbers: []string{"RX-1"}}); err == nil {
		t.Fatal("disabled HIS print-state mutation must fail explicitly")
	}
}

// TestDoRetriesOnlyIdempotentOperations 验证重试操作的预期行为、异常边界和回归约束。
func TestDoRetriesOnlyIdempotentOperations(t *testing.T) {
	attempts := 0
	err := Do(context.Background(), RetryPolicy{MaxRetries: 2}, true, func(context.Context) error {
		attempts++
		return errors.New("upstream failed")
	})
	if err == nil || attempts != 3 {
		t.Fatalf("idempotent operation should make three attempts: attempts=%d err=%v", attempts, err)
	}

	attempts = 0
	err = Do(context.Background(), RetryPolicy{MaxRetries: 5}, false, func(context.Context) error {
		attempts++
		return errors.New("mutation failed")
	})
	if err == nil || attempts != 1 {
		t.Fatalf("mutating operation must not retry: attempts=%d err=%v", attempts, err)
	}
}

// TestDoStopsWhenContextIsCancelled 验证上下文的预期行为、异常边界和回归约束。
func TestDoStopsWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Do(ctx, RetryPolicy{MaxRetries: 2, Delay: time.Second}, true, func(context.Context) error {
		return errors.New("upstream failed")
	})
	if err == nil || HTTPStatus(err) != http.StatusGatewayTimeout {
		t.Fatalf("cancelled retry should return a timeout error: %v", err)
	}
}
