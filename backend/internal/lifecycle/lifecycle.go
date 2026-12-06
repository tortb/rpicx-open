// Package lifecycle 提供进程内后台任务的 panic 兜底。
//
// asynq 处理器自带 recover，但 `go func(){...}()` 起的裸协程没有：一次 panic 会直接
// 杀死整个 API/worker 进程（S-50 / H6）。这里的两个包装只解决这一件事——记录堆栈并让
// 循环或任务继续活着，不改变任何业务语义。
package lifecycle

import (
	"context"
	"log"
	"runtime/debug"
	"time"
)

// Recover 执行一轮任务并兜住 panic，供 ticker 循环在每一轮外层调用。
func Recover(name string, run func()) {
	if run == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("ERROR: 后台任务 %s panic 已恢复：%v\n%s", name, recovered, debug.Stack())
		}
	}()
	run()
}

// Supervise 持续运行一个阻塞式后台任务：任务返回或 panic 后按 backoff 重启，直到 ctx 结束。
// 用于跨进程转发这类「一停就静默失效」的长连接任务——进程不能死，但也不能悄悄不干活。
func Supervise(name string, ctx context.Context, backoff time.Duration, run func()) {
	if run == nil {
		return
	}
	if backoff <= 0 {
		backoff = 5 * time.Second
	}
	go func() {
		for ctx.Err() == nil {
			Recover(name, run)
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()
}
