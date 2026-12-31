package service

import (
	"testing"
	"time"
)

func scoreAccount(u5, u7 float64) *Account {
	return &Account{Extra: map[string]any{
		"codex_5h_used_percent":  u5,
		"codex_7d_used_percent":  u7,
		"codex_usage_updated_at": time.Now().Format(time.RFC3339),
	}}
}

func TestOpenAISelectionScoreWindowPressure(t *testing.T) {
	now := time.Now()
	low := openAISelectionScore(scoreAccount(10, 10), 0, now)
	mid := openAISelectionScore(scoreAccount(50, 50), 0, now)
	high := openAISelectionScore(scoreAccount(90, 90), 0, now)
	if !(low > mid && mid > high) {
		t.Fatalf("expected low>mid>high, got %v %v %v", low, mid, high)
	}
	// 任一窗口 ≥90% 封顶：5h 高位不能被 7d 宽松掩盖
	capped := openAISelectionScore(scoreAccount(95, 10), 0, now)
	if capped > 34 {
		t.Fatalf("expected capped score <=34, got %v", capped)
	}
}

func TestOpenAISelectionScoreLoadAndNeutral(t *testing.T) {
	now := time.Now()
	idle := openAISelectionScore(&Account{}, 0, now)
	half := openAISelectionScore(&Account{}, 50, now)
	if idle != 40 || half != 25 {
		t.Fatalf("neutral window: idle=%v half=%v, want 40/25", idle, half)
	}
	// 空闲但窗口高位 vs 半载窗口低位：后者应胜出，避免集中耗尽
	busyFresh := openAISelectionScore(scoreAccount(10, 10), 50, now)
	idleExhausted := openAISelectionScore(scoreAccount(90, 90), 0, now)
	if busyFresh <= idleExhausted {
		t.Fatalf("busyFresh %v should beat idleExhausted %v", busyFresh, idleExhausted)
	}
}
