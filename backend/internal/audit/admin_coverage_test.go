package audit

// Spec 17-12 覆盖守卫：
//   - 每条管理端写路由都必须能在 AdminRouteRules 里解析出审计动作；
//   - 每条管理端路由（含只读）都必须出现在映射表里，让矩阵是「代码盘点」而不是愿望清单；
//   - 映射表里不许留指向不存在路由的死条目。
//
// 守卫只看对外契约（HTTP 方法 + 路径 → 有没有动作名、动作名会不会落库），
// 不检查 handler 内部怎么写日志，也不钉死 cmd/api 包的任何实现细节。

import (
	"fmt"
	"strings"
	"testing"
)

// matchedRuleFor 探测「某个方法 + 具体路径」能否解析出审计动作。
// 返回解析失败的原因（空串表示通过）。
func matchedRuleFor(method, path string) (*AdminRouteRule, string) {
	rule, _, ok := MatchAdminRoute(method, path)
	if !ok || rule == nil {
		return nil, "映射表里没有这条路由（AdminRouteRules 需补登记）：" + method + " " + path
	}
	if strings.TrimSpace(rule.Action) == "" {
		return nil, "映射条目缺少动作名：" + method + " " + path
	}
	if strings.TrimSpace(rule.ObjectType) == "" {
		return nil, "映射条目缺少对象类型（审计必填「对象类型与 ID」）：" + method + " " + path
	}
	if !rule.ShouldAudit(method) {
		return nil, "映射条目把该写方法判为不留痕（Sensitive/Fallback 配置有误）：" + method + " " + path
	}
	return rule, ""
}

// TestAdminWriteRoutesHaveAuditActionMapping 是核心守卫：
// 新增管理端写接口而没在 AdminRouteRules 登记动作时，本用例必须失败。
// 挂载式注册（mux.Handle("/api/v1/admin/x/", h)）不区分方法，因此四种写方法逐一探测，
// 并且额外探测挂载下的一层子路径——将来在该挂载下新增的写子路由也必须能解析出动作。
func TestAdminWriteRoutesHaveAuditActionMapping(t *testing.T) {
	regs, _, _ := loadAdminRoutes(t)
	var failures []string
	writeProbes, mapped := 0, 0
	for _, reg := range regs {
		methods := probeMethods(reg)
		if len(methods) == 0 {
			continue
		}
		for _, method := range methods {
			writeProbes++
			reason := ""
			for _, path := range probePaths(reg) {
				if _, why := matchedRuleFor(method, path); why != "" {
					reason = why + fmt.Sprintf("（来源 main.go:%d）", reg.Line)
					break
				}
			}
			if reason != "" {
				failures = append(failures, reason)
				continue
			}
			mapped++
		}
	}
	if len(failures) > 0 {
		t.Fatalf("管理端写路由存在未登记审计动作的缺口（%d 处）：\n  - %s\n"+
			"补登记方式：在 backend/internal/audit/admin_routes.go 的 AdminRouteRules 里加一条 {Method, Pattern, Action, ObjectType}，"+
			"动作常量加在 admin_actions.go，随后重新生成 docs/admin-audit-coverage.md",
			len(failures), strings.Join(failures, "\n  - "))
	}
	if writeProbes == 0 {
		t.Fatalf("盘点到 0 条管理端写路由，说明路由清单解析失效")
	}
	if mapped != writeProbes {
		t.Fatalf("写路由登记数不完整：%d/%d", mapped, writeProbes)
	}
	t.Logf("管理端写探测项 %d/%d 全部有审计动作映射", mapped, writeProbes)
}

// TestAdminRoutesAreFullyInventoried 要求每条管理端路由（含只读）都在映射表里有条目：
// 只读接口也要「登记 + 说明为什么不记」，否则矩阵无法回答「这条路由为什么不在审计里」。
// 挂载式注册不区分方法，因此 GET 与四种写方法都要能命中条目。
func TestAdminRoutesAreFullyInventoried(t *testing.T) {
	regs, _, _ := loadAdminRoutes(t)
	var failures []string
	for _, reg := range regs {
		methods := []string{"GET"}
		if w := probeMethods(reg); len(w) > 0 {
			methods = w
		}
		for _, method := range methods {
			matched := false
			for _, path := range probePaths(reg) {
				if _, _, ok := MatchAdminRoute(method, path); ok {
					matched = true
					break
				}
			}
			if !matched {
				failures = append(failures, fmt.Sprintf("%s %s (main.go:%d) 用方法 %s 探测不到条目",
					reg.Method, reg.Pattern, reg.Line, method))
			}
		}
	}
	if len(failures) > 0 {
		t.Fatalf("以下管理端路由既不在映射表、也没有「不审计 + 原因」的登记：\n  - %s\n"+
			"只读路由也要登记（Sensitive=false + Note 写明为什么不记），矩阵才答得出「这条路由为什么不在审计里」",
			strings.Join(failures, "\n  - "))
	}
}

// TestNoDanglingAuditRules 防止映射表攒死条目：路由被删掉或登记时拼错路径时，
// 该条目永远不会被命中，矩阵却会显示「已覆盖」，反而掩盖真实缺口。
func TestNoDanglingAuditRules(t *testing.T) {
	regs, _, _ := loadAdminRoutes(t)
	routes := regs
	var dangling []string
	for _, rule := range AdminRouteRules {
		if !ruleMatchesAnyRegistration(rule, routes) {
			dangling = append(dangling, rule.Method+" "+rule.Pattern+" -> "+rule.Action)
		}
	}
	if len(dangling) > 0 {
		t.Fatalf("映射表存在对不上任何管理端路由的条目（路由已删除或路径拼错）：\n  - %s",
			strings.Join(dangling, "\n  - "))
	}
}

// ruleMatchesAnyRegistration 用「静态前缀互为父子」判断登记条目与真实路由是否相关，
// 通配段不参与比较（挂载注册与其子路由登记之间的差异本来就只在通配段之后）。
func ruleMatchesAnyRegistration(rule AdminRouteRule, routes []routeRegistration) bool {
	ruleSegs := staticSegments(rule.Pattern)
	if len(ruleSegs) == 0 {
		return false
	}
	for _, reg := range routes {
		regSegs := staticSegments(reg.Pattern)
		if segmentsRelated(ruleSegs, regSegs) {
			return true
		}
	}
	return false
}

// staticSegments 取路径里直到第一个通配段为止的字面段。
func staticSegments(pattern string) []string {
	segs := SplitPathSegments(pattern)
	var out []string
	for _, s := range segs {
		if isWildcardSegment(s) {
			break
		}
		out = append(out, s)
	}
	return out
}

func segmentsRelated(a, b []string) bool {
	shorter, longer := a, b
	if len(longer) < len(shorter) {
		shorter, longer = b, a
	}
	if len(shorter) == 0 {
		return false
	}
	for i := range shorter {
		if shorter[i] != longer[i] {
			return false
		}
	}
	return true
}

// TestAdminRouteRulesAreWellFormed 检查映射表自身的可维护性：
// 同一个 (方法, 路径) 不允许登记两次（否则命中哪条取决于声明顺序），
// 动作名必须是 <域>.<对象>.<动作> 三段式或历史口径 admin.config.<method>。
func TestAdminRouteRulesAreWellFormed(t *testing.T) {
	type key struct{ method, pattern string }
	seen := map[key]string{}
	for _, rule := range AdminRouteRules {
		k := key{rule.Method, rule.Pattern}
		if prev, dup := seen[k]; dup {
			t.Fatalf("映射表重复登记 %s %s：%q 与 %q", rule.Method, rule.Pattern, prev, rule.Action)
		}
		seen[k] = rule.Action
		if strings.TrimSpace(rule.Pattern) == "" || !strings.HasPrefix(rule.Pattern, "/") {
			t.Fatalf("登记条目路径不合法：%q", rule.Pattern)
		}
		if rule.Method != "" && !isHTTPMethod(rule.Method) {
			t.Fatalf("登记条目方法不合法：%q %s", rule.Method, rule.Pattern)
		}
		if !strings.Contains(rule.Action, ".") {
			t.Fatalf("动作名不合规范（应为 a.b.c 形式）：%q -> %q", rule.Pattern, rule.Action)
		}
		if rule.Sensitive && IsWriteMethod(rule.Method) {
			t.Fatalf("Sensitive 只用于标记需要留痕的只读接口：%q", rule.Pattern)
		}
	}
}

// TestFallbackRulePerMountedModule 检查每个挂载式注册模块都有不区分方法的兜底条目：
// 中间件对未登记路由会落 admin.config.<method>，但模块级兜底能把动作名收敛到
// admin.<对象>.write 这种可检索的口径上。
func TestFallbackRulePerMountedModule(t *testing.T) {
	regs, _, _ := loadAdminRoutes(t)
	var missing []string
	for _, reg := range regs {
		if reg.Method != "" || !PatternIsSubtree(reg.Pattern) {
			continue // 只关心子树挂载
		}
		found := false
		for _, rule := range AdminRouteRules {
			if rule.Method != "" || !rule.Fallback {
				continue
			}
			if segmentsRelated(staticSegments(rule.Pattern), staticSegments(reg.Pattern)) {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, reg.Pattern)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("挂载式注册缺少不区分方法的兜底登记（新增写子路由时容易漏审计）：%s",
			strings.Join(missing, ", "))
	}
}
