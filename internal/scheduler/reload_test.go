package scheduler

import (
	"context"
	"testing"

	"github.com/cba/monitor/internal/config"
)

// 阈值等配置变更必须触发监控重启并生效；配置未变则不应重启。
// 每次 Reload 都传入新解析的配置对象，与 watcher 的行为一致。
func TestReloadAppliesThresholdChange(t *testing.T) {
	s := New(nil)
	s.ctx = context.Background()

	load := func(warn float64) *config.Config {
		return &config.Config{Monitors: []config.MonitorConfig{
			{Name: "mem", Type: "memory", Warn: warn, Crit: 95, Interval: 60, AlertInterval: 60},
		}}
	}

	s.Reload(load(85))
	if got := s.monitors["mem"].config.Warn; got != 85 {
		t.Fatalf("warn = %v, want 85", got)
	}

	s.Reload(load(90))
	if got := s.monitors["mem"].config.Warn; got != 90 {
		t.Fatalf("warn = %v, want 90 after reload", got)
	}

	runner := s.monitors["mem"]
	s.Reload(load(90))
	if s.monitors["mem"] != runner {
		t.Fatal("unchanged config should not restart monitor")
	}
}
