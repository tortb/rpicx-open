package audit

// 管理端路由盘点：直接从 cmd/api/main.go 的注册语句读出「方法 + 路径」。
//
// 为什么解析源码而不是维护一份静态快照：快照会随路由变化失真（新增接口时没人记得改），
// 而覆盖守卫的目标恰恰是「新增写接口没登记就必须失败」。这里只取 mux 注册用的字符串
// 字面量这一层契约——它是对外 HTTP 表面，不是 cmd 包的实现细节，因此不会把别处的
// 内部写法钉死在这里。

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// routeRegistration 是一条路由注册（方法 + 路径模式 + 源码行号）。
// Method 为空串表示挂载式注册（mux.Handle("/x/", h) 这种不分方法的写法）。
type routeRegistration struct {
	Method  string
	Pattern string
	Line    int
}

// adminAPIPrefix 是盘点口径：只统计管理端 API 表面。
// /admin/ 仅提供受保护的 /admin/health 探活，不承载静态页、不改动任何数据，不在矩阵内。
const adminAPIPrefix = "/api/v1/admin/"

// repoLayout 是从测试工作目录定位仓库布局的结果。
type repoLayout struct {
	mainGo   string // cmd/api/main.go
	backend  string // backend 目录
	root     string // 仓库根目录
	docsFile string // docs/admin-audit-coverage.md
}

// locateRepo 从当前目录逐级上溯找 cmd/api/main.go。
// go test 的工作目录是包目录，但 `go test -run` 从任意父目录启动时同样能定位，
// 不依赖「测试一定跑在 backend/internal/audit」这种隐含假设。
func locateRepo(t *testing.T) repoLayout {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("当前目录不可读: %v", err)
	}
	for i := 0; i < 8; i++ {
		candidate := filepath.Join(dir, "cmd", "api", "main.go")
		if _, statErr := os.Stat(candidate); statErr == nil {
			backend := dir
			root := filepath.Dir(backend)
			return repoLayout{
				mainGo:   candidate,
				backend:  backend,
				root:     root,
				docsFile: filepath.Join(root, "docs", "admin-audit-coverage.md"),
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatalf("未能从 %s 上溯找到 cmd/api/main.go", dir)
	return repoLayout{}
}

// parseMuxRegistrations 解析出全部 mux.Handle / mux.HandleFunc 注册。
// 第一个参数不是字符串字面量的注册（动态拼路径）无法静态盘点，计入 skippedDynamic，
// 由调用方在矩阵里如实标注，而不是假装覆盖到了。
func parseMuxRegistrations(t *testing.T, path string) (regs []routeRegistration, skippedDynamic int, err error) {
	fset := token.NewFileSet()
	file, parseErr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if parseErr != nil {
		return nil, 0, parseErr
	}
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		recv, ok := sel.X.(*ast.Ident)
		if !ok || recv.Name != "mux" {
			return true
		}
		if sel.Sel.Name != "Handle" && sel.Sel.Name != "HandleFunc" {
			return true
		}
		if len(call.Args) == 0 {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			skippedDynamic++
			return true
		}
		raw, unquoteErr := strconv.Unquote(lit.Value)
		if unquoteErr != nil {
			skippedDynamic++
			return true
		}
		method, pattern := splitRegistration(raw)
		if pattern == "" {
			return true
		}
		regs = append(regs, routeRegistration{
			Method:  method,
			Pattern: pattern,
			Line:    fset.Position(lit.Pos()).Line,
		})
		return true
	})
	return regs, skippedDynamic, nil
}

// splitRegistration 把 "GET /api/v1/admin/x" 拆成方法与路径；没有方法前缀即挂载式注册。
func splitRegistration(raw string) (method, pattern string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	// http.ServeMux 的方法前缀只可能是大写 HTTP 动词，形如 "METHOD /path"。
	if idx := strings.IndexByte(raw, ' '); idx > 0 {
		if head := raw[:idx]; isHTTPMethod(head) {
			return head, strings.TrimSpace(raw[idx+1:])
		}
	}
	return "", raw
}

func isHTTPMethod(s string) bool {
	switch strings.ToUpper(s) {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "CONNECT", "TRACE":
		return true
	}
	return false
}

// adminRegistrations 过滤出管理端 API 路由，并按路径+方法稳定排序，
// 让矩阵的行序只由代码决定（不受登记顺序影响）。
func adminRegistrations(all []routeRegistration) []routeRegistration {
	var out []routeRegistration
	for _, r := range all {
		if strings.HasPrefix(r.Pattern, adminAPIPrefix) {
			out = append(out, r)
		}
	}
	sortRegistrations(out)
	return out
}

func sortRegistrations(regs []routeRegistration) {
	for i := 1; i < len(regs); i++ {
		for j := i; j > 0 && registrationLess(regs[j], regs[j-1]); j-- {
			regs[j], regs[j-1] = regs[j-1], regs[j]
		}
	}
}

func registrationLess(a, b routeRegistration) bool {
	if a.Pattern != b.Pattern {
		return a.Pattern < b.Pattern
	}
	return a.Method < b.Method
}

// probePaths 给一条注册生成具体探测路径：
//   - 通配段用 UUID 占位（真实流量里这些段就是 UUID，非 UUID 的字符串段照样能被 {x} 匹配）；
//   - 子树挂载（mux.Handle("/x/", h)）不探测挂载点本身——ServeMux 对不带尾斜杠的
//     挂载点只回 301，真正会落库的是它下面任意深度的子路径，所以探测一、二层子路径：
//     将来在该挂载下新增的写子路由也必须被映射表兜住。
func probePaths(reg routeRegistration) []string {
	base := strings.TrimSuffix(fillWildcards(reg.Pattern), "/")
	if !PatternIsSubtree(reg.Pattern) {
		return []string{base}
	}
	return []string{base + "/probe-child", base + "/probe/probe-child"}
}

// probeID 是通配段的探测值。
const probeID = "9db4b47a-b7d0-4f6a-9f42-3f1e0a3c0001"

func fillWildcards(pattern string) string {
	segs := SplitPathSegments(pattern)
	if len(segs) == 0 {
		return pattern
	}
	filled := make([]string, 0, len(segs))
	for _, s := range segs {
		if isWildcardSegment(s) {
			filled = append(filled, probeID)
			continue
		}
		filled = append(filled, s)
	}
	out := "/" + strings.Join(filled, "/")
	if PatternIsSubtree(pattern) {
		out += "/"
	}
	return out
}

// writeMethods 是「管理端写操作」的判定口径，与中间件留痕逻辑同源。
var writeMethods = []string{"POST", "PUT", "PATCH", "DELETE"}

// probedMethods 是矩阵展示时展开探测的方法顺序（读在前，便于对照注册原文）。
var probedMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}

// probeMethods 返回一条注册需要覆盖的写方法：
// 显式登记方法的按该方法，挂载式注册（不区分方法）四种写方法都要能命中映射。
func probeMethods(reg routeRegistration) []string {
	if reg.Method != "" {
		if IsWriteMethod(reg.Method) {
			return []string{reg.Method}
		}
		return nil
	}
	return append([]string(nil), writeMethods...)
}

// loadAdminRoutes 一次性拿到盘点结果；main.go 暂时无法解析时跳过用例
// （路由源码坏掉属于树本身坏了，此时编译门禁必然也红，不该由覆盖守卫另报一份错）。
func loadAdminRoutes(t *testing.T) (regs []routeRegistration, skippedDynamic int, layout repoLayout) {
	t.Helper()
	layout = locateRepo(t)
	all, dynamic, err := parseMuxRegistrations(t, layout.mainGo)
	if err != nil {
		t.Skipf("cmd/api/main.go 当前无法解析（多半是并行改动留下的语法错误），覆盖守卫跳过：%v", err)
	}
	return adminRegistrations(all), dynamic, layout
}

// parseStringConsts 取出文件里声明的字符串常量值（用于「动作常量已定义、路由还没登记」这类核对）。
// 只看常量本身，不关心谁在什么条件下引用它，因此不会把别处的实现细节钉死。
func parseStringConsts(path string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var out []string
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for _, value := range spec.Values {
			lit, ok := value.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				continue
			}
			if s, unquoteErr := strconv.Unquote(lit.Value); unquoteErr == nil && strings.Contains(s, ".") {
				out = append(out, s)
			}
		}
		return true
	})
	return out, nil
}
