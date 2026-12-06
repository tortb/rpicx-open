package audit

// 覆盖矩阵文档生成器（Spec 17-12 交付物之一）。
//
// docs/admin-audit-coverage.md 的全部内容都来自两处代码事实：
//   1. cmd/api/main.go 里的 mux 注册语句（管理端路由清单，含方法与行号）；
//   2. AdminRouteRules（路由 → 审计动作映射表）。
// 因此文档不可能写成「愿望清单」：路由加了没登记，矩阵立刻出现「未登记」行，
// 同时 admin_coverage_test.go 的守卫用例报错。
//
// 重新生成：
//   cd backend && go test ./internal/audit -run TestAdminAuditCoverageMatrixIsUpToDate -args -update-admin-audit-matrix

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// updateAdminAuditMatrix 打开时把生成的矩阵写回 docs/admin-audit-coverage.md。
var updateAdminAuditMatrix = flag.Bool("update-admin-audit-matrix", false,
	"重新生成 docs/admin-audit-coverage.md（覆盖矩阵的唯一写入入口）")

type matrixRow struct {
	Method     string
	Path       string
	Action     string
	Audited    string
	Changes    string
	ObjectType string
	Note       string
}

func TestAdminAuditCoverageMatrixIsUpToDate(t *testing.T) {
	regs, dynamicRegistrations, layout := loadAdminRoutes(t)
	generated := renderCoverageMatrix(regs, dynamicRegistrations, layout)

	if *updateAdminAuditMatrix {
		if err := os.MkdirAll(filepath.Dir(layout.docsFile), 0o755); err != nil {
			t.Fatalf("创建 docs 目录失败: %v", err)
		}
		if err := os.WriteFile(layout.docsFile, []byte(generated), 0o644); err != nil {
			t.Fatalf("写入矩阵失败: %v", err)
		}
		t.Logf("已生成 %s", layout.docsFile)
		return
	}

	onDisk, err := os.ReadFile(layout.docsFile)
	if err != nil {
		t.Fatalf("缺少交付物 docs/admin-audit-coverage.md：%v"+
			"（执行 go test ./internal/audit -run TestAdminAuditCoverageMatrixIsUpToDate -args -update-admin-audit-matrix 生成）", err)
	}
	if normalizeCRLF(string(onDisk)) != normalizeCRLF(generated) {
		t.Fatalf("docs/admin-audit-coverage.md 与代码盘点结果不一致（路由或映射表已改动但文档没重新生成）。\n" +
			"执行：cd backend && go test ./internal/audit -run TestAdminAuditCoverageMatrixIsUpToDate -args -update-admin-audit-matrix")
	}
}

func normalizeCRLF(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// renderCoverageMatrix 把「路由清单 × 映射表」渲染成 Markdown。
func renderCoverageMatrix(regs []routeRegistration, dynamic int, layout repoLayout) string {
	var b strings.Builder
	writeCoverageHeader(&b, dynamic, layout)

	rows := buildMatrixRows(regs)
	writeCoverageStats(&b, regs)

	b.WriteString("## 一、管理端路由 → 审计动作覆盖矩阵\n\n")
	b.WriteString("方法列按 `mux` 注册原文给出：`*` 表示挂载式注册（不区分方法），" +
		"其下每个方法与命中的动作分行列出；`…` 表示该挂载下的子路由。\n\n")
	b.WriteString("| 方法 | 路径 | 审计动作 | 记日志 | 变更前后摘要 | 对象类型 | 备注 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, row := range rows {
		b.WriteString(fmt.Sprintf("| `%s` | `%s` | `%s` | %s | %s | `%s` | %s |\n",
			row.Method, row.Path, row.Action, row.Audited, row.Changes, row.ObjectType, row.Note))
	}
	b.WriteString("\n")

	writePendingSection(&b, layout)
	writeMiddlewareSection(&b)
	return b.String()
}

func writeCoverageHeader(b *strings.Builder, dynamic int, layout repoLayout) {
	relMain, err := filepath.Rel(layout.root, layout.mainGo)
	if err != nil {
		relMain = layout.mainGo
	}
	b.WriteString("# 管理员操作日志覆盖矩阵（Spec 17 §12）\n\n")
	b.WriteString("本文件由测试生成，请勿手工编辑：路由清单取自 `")
	b.WriteString(relMain)
	b.WriteString("` 的 mux 注册语句，审计动作取自 `backend/internal/audit/admin_routes.go` 的 `AdminRouteRules`。\n\n")
	b.WriteString("重新生成：\n\n```bash\ncd backend && go test ./internal/audit -run TestAdminAuditCoverageMatrixIsUpToDate -args -update-admin-audit-matrix\n```\n\n")
	b.WriteString("## 盘点口径\n\n")
	b.WriteString("- 只统计 `/api/v1/admin/` 前缀下的管理端 API。`/admin/` 仅提供受保护的 `/admin/health` 探活，" +
		"不承载静态页、不改动任何数据，不在矩阵内。\n")
	b.WriteString("- 写操作（POST/PUT/PATCH/DELETE）无论映射表是否登记都会留痕：" +
		"未登记时落兜底动作 `admin.config.<method>` 并在 metadata 标 `mapped=false`；" +
		"「忘了登记」只会让动作名变模糊，不会让日志消失，且守卫用例会因此失败。\n")
	b.WriteString("- 只读接口默认不留痕：只有登记为敏感（导出、查看明文/原件、回显转发头）的读才记，" +
		"否则审计会被列表翻页淹没，真正需要取证的配置变更反而找不到。\n")
	b.WriteString("- 变更前后摘要：中间件在请求路径上只拿得到请求体，记的是**变更后**摘要（JSON 解析后统一脱敏）；" +
		"`before` 只有 handler 自己读得到旧值。handler 已按业务动作留痕（带完整前后）的请求，" +
		"中间件按请求级审计上下文判断「本次已留痕」，不再重复落一行通用动作。\n")
	b.WriteString("- 角色（`actor_role`）由审计管道在后台按操作者补齐，请求 ID（`request_id`）由请求级上下文补齐，" +
		"因此 handler 侧沿用旧签名写出的审计行同样满足 Spec 17-12 的必填字段。\n")
	b.WriteString("- 日志表沿用统一审计体系：`audit_logs` 总账 + `admin_access_logs` 等分表镜像，" +
		"本项不新建表、不重复表（与 Spec 12 的认证/登录审计同一套模型）。\n")
	if dynamic > 0 {
		b.WriteString(fmt.Sprintf("- 注意：main.go 里有 %d 条注册的路径不是字符串字面量，无法静态盘点，未计入矩阵。\n", dynamic))
	}
	b.WriteString("\n")
}

// writeCoverageStats 的口径与守卫用例完全一致：按「写方法 × 注册条目（含挂载子树探测）」计数。
func writeCoverageStats(b *strings.Builder, regs []routeRegistration) {
	probes, mapped := 0, 0
	var unmapped []string
	sensitiveReads := 0
	for _, reg := range regs {
		methods := probeMethods(reg)
		if len(methods) == 0 {
			// 只读注册：统计其中被登记为敏感、需要留痕的条目
			if rule, _, ok := MatchAdminRoute("GET", fillWildcards(reg.Pattern)); ok && rule.Sensitive {
				sensitiveReads++
			}
			continue
		}
		for _, method := range methods {
			probes++
			covered := true
			for _, path := range probePaths(reg) {
				rule, _, found := MatchAdminRoute(method, path)
				if !found || rule == nil || strings.TrimSpace(rule.Action) == "" {
					covered = false
					break
				}
			}
			if covered {
				mapped++
				continue
			}
			unmapped = append(unmapped, fmt.Sprintf("%s %s（main.go 注册）", method, reg.Pattern))
		}
	}
	rate := 0.0
	if probes > 0 {
		rate = float64(mapped) / float64(probes) * 100
	}
	b.WriteString("## 覆盖率\n\n")
	b.WriteString(fmt.Sprintf("- 管理端路由注册条目：**%d**\n", len(regs)))
	b.WriteString(fmt.Sprintf("- 写操作探测项（写方法 × 注册条目，挂载式注册按四个写方法并含子树探测）：**%d**\n", probes))
	b.WriteString(fmt.Sprintf("- 其中在映射表登记了审计动作：**%d**（覆盖率 **%.1f%%**）\n", mapped, rate))
	b.WriteString(fmt.Sprintf("- 登记为敏感读、需要留痕的路由：**%d**\n", sensitiveReads))
	if len(unmapped) == 0 {
		b.WriteString("- 未覆盖项：**无**。所有管理端写路由都能解析出审计动作。\n\n")
		return
	}
	b.WriteString("- 未覆盖项（必须补登记，覆盖守卫会因这些条目失败）：\n")
	for _, item := range unmapped {
		b.WriteString("  - `" + item + "`\n")
	}
	b.WriteString("\n")
}

// routeProbe 是一对 (探测路径, 展示路径)。
type routeProbe struct {
	probe string // 喂给 MatchAdminRoute 的具体路径（通配段已填充）
	label string // 矩阵里展示的路径（保留注册原文，子树用 … 表示）
}

// probeTargets 返回一条注册的探测目标：挂载式注册除了挂载点本身，还要探测一层子路径。
func probeTargets(reg routeRegistration) []routeProbe {
	base := fillWildcards(reg.Pattern)
	out := []routeProbe{{probe: base, label: reg.Pattern}}
	if PatternIsSubtree(reg.Pattern) {
		out = append(out, routeProbe{
			probe: strings.TrimSuffix(base, "/") + "/probe-child",
			label: reg.Pattern + "…",
		})
	}
	return out
}

// buildMatrixRows 为每条注册生成可读的行：同一动作+口径的方法合并成 `POST/PUT` 这样的方法组。
func buildMatrixRows(regs []routeRegistration) []matrixRow {
	var rows []matrixRow
	for _, reg := range regs {
		rows = append(rows, rowsForRegistration(reg)...)
	}
	return rows
}

func rowsForRegistration(reg routeRegistration) []matrixRow {
	methods := probedMethods
	if reg.Method != "" {
		methods = []string{reg.Method}
	}
	var out []matrixRow
	for _, target := range probeTargets(reg) {
		groups := map[string]*matrixRow{}
		var order []string
		for _, method := range methods {
			row := describeRoute(reg, method, target.probe, target.label)
			key := row.Action + "|" + row.Audited + "|" + row.Changes + "|" + row.ObjectType + "|" + row.Note
			if existing, seen := groups[key]; seen {
				existing.Method = mergeMethods(existing.Method, method)
				continue
			}
			groups[key] = row
			order = append(order, key)
		}
		for _, key := range order {
			out = append(out, *groups[key])
		}
	}
	return out
}

// handlerAuditedActions 是「handler 自己写审计、中间件不再重复落行」的读动作。
// 矩阵的「记日志」列必须以 handler 的实际行为为准，否则会出现「备注说已留痕、列却写否」的自相矛盾。
var handlerAuditedActions = map[string]bool{
	ActionAdminLogExport:         true,
	ActionAdminLogExportCreate:   true,
	ActionAdminLogExportDownload: true,
}

// describeRoute 用生产代码同一套匹配函数解析「方法 + 路径 → 动作」，
// 矩阵因此不会与中间件的真实行为漂移（两者都走 MatchAdminRoute / ShouldAudit）。
func describeRoute(reg routeRegistration, method, probe, label string) *matrixRow {
	row := &matrixRow{Method: method, Path: label, Action: "未登记", Changes: "—", Audited: "否"}
	rule, params, ok := MatchAdminRoute(method, probe)
	if !ok {
		row.Note = "映射表未登记：需在 `AdminRouteRules` 补条目（中间件此时落 `admin.config." +
			strings.ToLower(method) + "` 兜底）"
		if reg.Method == "" {
			row.Note += "（挂载式注册）"
		}
		return row
	}
	row.Action = rule.Action
	row.ObjectType = rule.ObjectType
	row.Note = rule.Note
	if rule.Fallback && reg.Method == "" {
		row.Note = strings.TrimSpace("兜底动作，覆盖挂载下未逐条登记的写子路由；" + row.Note)
	}
	switch {
	case IsWriteMethod(method):
		row.Audited = "是"
		row.Changes = "变更后（请求体 JSON 脱敏）；handler 已留痕时以其前后完整摘要为准"
	case handlerAuditedActions[rule.Action]:
		row.Audited = "是（handler 留痕）"
		row.Changes = "行数/格式/时间范围/筛选摘要（handler 记录，脱敏）"
	case rule.ShouldAudit(method):
		row.Audited = "是（敏感读）"
		row.Changes = "否（记查询条件，脱敏）"
	default:
		row.Audited = "否（普通读）"
		if row.Note == "" {
			row.Note = "普通列表/详情读，按口径不记"
		}
	}
	if keys := sortedKeys(params); len(keys) > 0 && !rule.Fallback {
		row.Note = strings.TrimSpace(row.Note + " 路径参数：" + strings.Join(keys, "、"))
	}
	return row
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// mergeMethods 维护方法组的展示顺序（GET/POST/PUT/PATCH/DELETE），便于对照。
func mergeMethods(current, add string) string {
	if current == "" {
		return add
	}
	seen := map[string]bool{}
	var parts []string
	for _, m := range append(strings.Split(current, "/"), add) {
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		parts = append(parts, m)
	}
	sort.SliceStable(parts, func(i, j int) bool { return methodOrder(parts[i]) < methodOrder(parts[j]) })
	return strings.Join(parts, "/")
}

func methodOrder(m string) int {
	for i, known := range probedMethods {
		if m == known {
			return i
		}
	}
	return len(probedMethods)
}

// writePendingSection 如实列出「代码里已有动作常量、但还没有路由可登记」的接口。
// 当前状态：同步导出已接线（GET /admin/logs/export）；异步导出任务与明文查看
// （export.create / export.download / log.reveal）的常量已定义，接口尚未接线。
func writePendingSection(b *strings.Builder, layout repoLayout) {
	b.WriteString("## 二、待接线、不审计与争议项（如实登记）\n\n")
	pending := pendingExportActions(layout)
	if len(pending) == 0 {
		b.WriteString("- 日志导出与明文查看的动作已全部接线并登记。\n")
	} else {
		b.WriteString("- **日志导出与明文查看（Spec 17 §2）**：以下动作常量已在 " +
			"`backend/internal/audit/export_actions.go` 定义，但后端代码尚未引用，属于预留能力；" +
			"接线时必须同步在 `AdminRouteRules` 登记动作并重新生成本矩阵：\n")
		b.WriteString("  尚未被引用的动作：")
		for i, name := range pending {
			if i > 0 {
				b.WriteString("、")
			}
			b.WriteString("`" + name + "`")
		}
		b.WriteString("\n")
	}
	b.WriteString("- `GET /api/v1/admin/site-info/files/{id}`（未加水印原件）：登记为**不记日志**。" +
		"后台资质列表把它当缩略图内嵌渲染，逐条留痕会被页面加载淹没；" +
		"该路径受 `site_info:read` + 管理员 2FA 保护，且原件的上传/发布/删除动作均已留痕。\n")
	b.WriteString("- `GET /api/v1/admin/logs/retention`：登记为**不记日志**。保留策略本身不含个人信息，" +
		"改动策略（`PUT`）才是需要追责的动作，已登记为 `admin.log.retention.update`。\n")
	b.WriteString("- `/admin/`（仅受保护的 `/admin/health` 探活）：不审计——不改动数据，也不承载静态页。\n")
	b.WriteString("- `GET /api/v1/admin/client-ip-diag`：映射表登记为**敏感读并留痕**（回显转发头原文，" +
		"可能带 Authorization/Cookie 值，落库前后都脱敏）。\n\n")
}

// pendingExportActions 找出 export_actions.go 里定义了、但后端代码尚未引用的动作常量。
// 「已接线」的判定：映射表用了该动作值，或 export_actions.go 之外的 Go 源码引用了常量名
// （handler 自行留痕的 export_plain 属于后者）。
func pendingExportActions(layout repoLayout) []string {
	path := filepath.Join(layout.backend, "internal", "audit", "export_actions.go")
	consts, err := parseNamedStringConsts(path)
	if err != nil {
		return nil
	}
	usedValues := map[string]bool{}
	for _, rule := range AdminRouteRules {
		usedValues[rule.Action] = true
	}
	sources := collectGoSources(layout.backend, path)
	var out []string
	for _, c := range consts {
		if usedValues[c.value] || sourceReferences(sources, c.name) {
			continue
		}
		out = append(out, c.value)
	}
	sort.Strings(out)
	return out
}

type namedStringConst struct {
	name  string
	value string
}

// parseNamedStringConsts 取出文件里带名字的字符串常量（用于按常量名反查代码引用）。
func parseNamedStringConsts(path string) ([]namedStringConst, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var out []namedStringConst
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, value := range spec.Values {
			lit, ok := value.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || i >= len(spec.Names) {
				continue
			}
			s, unquoteErr := strconv.Unquote(lit.Value)
			if unquoteErr == nil {
				out = append(out, namedStringConst{name: spec.Names[i].Name, value: s})
			}
		}
		return true
	})
	return out, nil
}

// collectGoSources 读取 backend 下全部 Go 源码（排除指定文件），用于常量引用核对。
func collectGoSources(root, exclude string) []string {
	var out []string
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if info.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || path == exclude {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr == nil {
			out = append(out, string(data))
		}
		return nil
	})
	return out
}

func sourceReferences(sources []string, identifier string) bool {
	for _, src := range sources {
		if strings.Contains(src, identifier) {
			return true
		}
	}
	return false
}

func writeMiddlewareSection(b *strings.Builder) {
	b.WriteString("## 三、装配与字段落点\n\n")
	b.WriteString("- 装配点：`middleware.AdminAudit(auditLogger, security.ClientIP, mux)` 包在路由外侧（`cmd/api/main.go`），" +
		"新增管理端接口天然在覆盖范围内，不需要逐个 handler 接线。\n")
	b.WriteString("- 字段落点（`audit_logs` 总账，按动作镜像到 `admin_access_logs`）：" +
		"操作者 = `actor_id`，角色 = `actor_role`，动作 = `action`，对象类型 = `resource`，" +
		"对象 ID = `resource_id`（UUID）或 `metadata.object_key`（非 UUID 主键），" +
		"变更前后 = `before`/`after`（统一脱敏），IP = `ip_address`，时间 = `created_at`，" +
		"结果 = `result` + `status_code`，请求 ID = `request_id`。\n")
	b.WriteString("- 去重规则：handler 若已按业务动作写审计（带变更前后完整摘要），" +
		"中间件依据同一请求上下文里的留痕标记跳过，一次管理端操作在总账里只留一行。\n")
	b.WriteString("- 校验入口：`go test ./internal/audit ./internal/middleware`，" +
		"其中 `admin_coverage_test.go` 是「新增写接口没登记就必须失败」的守卫，" +
		"`coverage_matrix_test.go` 保证本文件与代码盘点一致。\n")
}
