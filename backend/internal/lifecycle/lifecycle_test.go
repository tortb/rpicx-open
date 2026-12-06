package lifecycle

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// S-50：后台任务的 panic 不能逃出 goroutine 杀死进程，也不能让循环静默停摆。
func TestRecoverContainsPanicAndKeepsCallerAlive(t *testing.T) {
	recovered := false
	for i := 0; i < 3; i++ {
		Recover("test-loop", func() {
			if i == 1 {
				panic("boom")
			}
			recovered = true
		})
	}
	if !recovered {
		t.Fatal("panic 之后循环应继续执行后续轮次")
	}
}

func TestRecoverNilRunIsNoop(t *testing.T) {
	Recover("nil", nil)
}

func TestSuperviseRestartsAfterPanicAndStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var runs atomic.Int32
	done := make(chan struct{})
	Supervise("flaky", ctx, 10*time.Millisecond, func() {
		n := runs.Add(1)
		if n >= 3 {
			close(done)
			return
		}
		panic("restart me")
	})
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("任务未被重启，runs=%d", runs.Load())
	}

	cancel()
	// ctx 结束后不得再拉起新一轮（此前的裸协程会一直跑下去直到 panic 杀死进程）。
	deadline := time.Now().Add(300 * time.Millisecond)
	last := runs.Load()
	for time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if now := runs.Load(); now != last {
		t.Fatalf("ctx 取消后仍在重启：last=%d now=%d", last, now)
	}
}
