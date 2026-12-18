package scheduler

import (
	"context"
	"os"
	"testing"

	"github.com/cba/monitor/internal/config"
	"github.com/cba/monitor/internal/monitor"
)

func TestMain(m *testing.M) {
	alertRetryDelay = 0
	os.Exit(m.Run())
}

type sequenceMonitor struct {
	statuses []string
	calls    int
}

func (m *sequenceMonitor) Name() string { return "test-alert-sequence" }

func (m *sequenceMonitor) Check(ctx context.Context, cfg *config.MonitorConfig) (*monitor.Result, error) {
	status := m.statuses[len(m.statuses)-1]
	if m.calls < len(m.statuses) {
		status = m.statuses[m.calls]
	}
	m.calls++
	return &monitor.Result{Status: status, Message: "test"}, nil
}

func registerSequence(t *testing.T, statuses ...string) *sequenceMonitor {
	t.Helper()
	m := &sequenceMonitor{statuses: statuses}
	monitor.Register(m)
	return m
}

// 单次失败（重试仍失败）不立即报警，下一个周期再次失败才报警。
func TestFirstFailureDoesNotAlert(t *testing.T) {
	registerSequence(t, "down", "down", "down")
	s := New(nil)
	ctx := context.Background()
	cfg := &config.MonitorConfig{Name: "first-fail", Type: "test-alert-sequence", AlertInterval: 3600}

	s.checkAndAlert(ctx, cfg)
	if s.wasDown(cfg.Name) {
		t.Fatal("first failed cycle should not alert")
	}

	s.checkAndAlert(ctx, cfg)
	if !s.wasDown(cfg.Name) {
		t.Fatal("second consecutive failed cycle should alert")
	}
}

// 失败后重试一次，重试成功则视为本次正常，不报警也不累计失败。
func TestRetrySucceedsNoAlert(t *testing.T) {
	m := registerSequence(t, "down", "up")
	s := New(nil)
	ctx := context.Background()
	cfg := &config.MonitorConfig{Name: "retry-ok", Type: "test-alert-sequence", AlertInterval: 3600}

	s.checkAndAlert(ctx, cfg)
	if m.calls != 2 {
		t.Fatalf("Check calls = %d, want 2 (initial + retry)", m.calls)
	}
	if s.wasDown(cfg.Name) {
		t.Fatal("successful retry should not alert")
	}
}

// 未报警前恢复，应清除待报警的失败状态，下次失败重新计数。
func TestPendingFailureResetByUp(t *testing.T) {
	registerSequence(t, "down", "down", "up", "down", "down", "down")
	s := New(nil)
	ctx := context.Background()
	cfg := &config.MonitorConfig{Name: "reset-pending", Type: "test-alert-sequence", AlertInterval: 3600}

	s.checkAndAlert(ctx, cfg) // down, retry down -> pending 1
	if s.wasDown(cfg.Name) {
		t.Fatal("first failure should not alert")
	}
	s.checkAndAlert(ctx, cfg) // down, retry up -> clear pending
	if s.wasDown(cfg.Name) {
		t.Fatal("recovery before alert should not send alert")
	}
	s.checkAndAlert(ctx, cfg) // down, retry down -> pending 1 again
	if s.wasDown(cfg.Name) {
		t.Fatal("pending failure should be reset by up")
	}
	s.checkAndAlert(ctx, cfg) // down, retry down -> pending 2 -> alert
	if !s.wasDown(cfg.Name) {
		t.Fatal("second consecutive failure after reset should alert")
	}
}
