package audit

import (
	"context"
	"sync"
)

// scopeKey 是请求级审计上下文的键：中间件在进入路由前装好，鉴权与业务 handler 都能补齐字段，
// 最终由 Logger 写入时统一取用。放在 audit 包而不是 middleware 包，是为了让 Logger
// 在不反向依赖 middleware 的前提下把 request id / 角色补进审计行。
type scopeKey struct{}

// RequestScope 承载一次请求的审计关联信息。
// 用指针装进 context：鉴权在内侧发生，外层中间件只能靠同一个对象回填字段。
type RequestScope struct {
	RequestID string
	ActorRole string

	// mu 保护 logged：入队是异步的，写入方（handler）与读取方（AdminAudit）
	// 不一定在同一个 goroutine 里完成这次标记。
	mu     sync.Mutex
	logged []string
}

// MarkLogged 记录「本次请求已经写过一条审计」。
// Logger 每成功产出一行就调用它，AdminAudit 据此决定是否补写兜底行：
// 一次管理端操作在统一日志里只应有一行，handler 已经留痕的就不再重复落一条通用动作，
// 否则同一次封禁会在审计里出现两条同名记录，检索与追责都要先去重。
func (s *RequestScope) MarkLogged(action string) {
	if s == nil || action == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logged = append(s.logged, action)
}

// LoggedActions 返回本次请求已写入的审计动作（副本，调用方不可改写）。
func (s *RequestScope) LoggedActions() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.logged) == 0 {
		return nil
	}
	out := make([]string, len(s.logged))
	copy(out, s.logged)
	return out
}

// HasLogged 判断本次请求是否已有审计留痕（比 LoggedActions 更省一次拷贝，供热路径使用）。
func (s *RequestScope) HasLogged() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.logged) > 0
}

// WithRequestScope 安装请求级审计上下文。
func WithRequestScope(ctx context.Context, scope *RequestScope) context.Context {
	if scope == nil || ctx == nil {
		return ctx
	}
	return context.WithValue(ctx, scopeKey{}, scope)
}

// RequestScopeFrom 取回请求级审计上下文；不存在时返回 nil（调用方按缺字段处理）。
func RequestScopeFrom(ctx context.Context) *RequestScope {
	if ctx == nil {
		return nil
	}
	scope, _ := ctx.Value(scopeKey{}).(*RequestScope)
	return scope
}
