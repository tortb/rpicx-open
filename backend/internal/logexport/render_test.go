package logexport

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// 公式注入是导出功能里最实在的安全边界：日志内容（user_agent / query_string / detail）
// 全部是用户可控自由文本，任何一个入口忘记转义都会把导出文件变成投毒文件。
func TestEscapeFormula(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"=cmd|' /C calc'!A0", "'=cmd|' /C calc'!A0"},
		{"+1+1", "'+1+1"},
		{"-2+3", "'-2+3"},
		{"@SUM(A1)", "'@SUM(A1)"},
		{"  =trimmed", "'  =trimmed"}, // 前导空白不应绕过判定
		{"\t=tabbed", "'\t=tabbed"},
		{"normal text", "normal text"},
		{"", ""},
		{"a=b", "a=b"}, // 只在开头才触发
	}
	for _, c := range cases {
		if got := EscapeFormula(c.in); got != c.want {
			t.Fatalf("EscapeFormula(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestWriteTXTEscapesFormulaAndFlattensCells(t *testing.T) {
	table := Table{
		Headers: []string{"时间", "备注"},
		Rows: [][]string{
			{"2026-01-01 00:00:00", "=HYPERLINK(\"http://evil\")"},
			{"2026-01-01 00:00:01", "第一行\n第二行\t带制表"},
		},
	}
	var buf bytes.Buffer
	if err := table.Write(&buf, FormatTXT); err != nil {
		t.Fatalf("写 TXT 失败: %v", err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "\uFEFF") {
		t.Fatalf("TXT 应带 BOM（否则 Excel 双击打开中文乱码）")
	}
	if !strings.Contains(out, "\t'=HYPERLINK(\"http://evil\")") {
		t.Fatalf("TXT 里的公式值未被转义：%q", out)
	}
	if strings.Contains(out, "第一行\n第二行") || strings.Contains(out, "第二行\t带制表") {
		t.Fatalf("TXT 单元格内的换行/制表应压成空格，避免串列串行：%q", out)
	}
	if !strings.Contains(out, "第一行 第二行 带制表") {
		t.Fatalf("压平后的文本丢失：%q", out)
	}
}

func TestWriteXLSXKeepsFormulaAsText(t *testing.T) {
	table := Table{
		Sheet:   "violation-logs",
		Headers: []string{"时间", "详情"},
		Rows: [][]string{
			{"2026-01-01 00:00:00", "=1+1"},
			{"2026-01-01 00:00:01", "普通详情"},
		},
	}
	var buf bytes.Buffer
	if err := table.Write(&buf, FormatXLSX); err != nil {
		t.Fatalf("写 XLSX 失败: %v", err)
	}

	f, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("生成的 xlsx 打不开: %v", err)
	}
	defer func() { _ = f.Close() }()

	rows, err := f.GetRows("violation-logs")
	if err != nil {
		t.Fatalf("读取工作表失败: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("行数不对：%d", len(rows))
	}
	if rows[0][0] != "时间" || rows[0][1] != "详情" {
		t.Fatalf("表头不对：%v", rows[0])
	}
	// 转义后的单引号前缀在 xlsx 里保留：再次导入时不会求值
	if got := rows[1][1]; !strings.HasPrefix(got, "'=") {
		t.Fatalf("xlsx 里的公式值未被转义为文本：%q", got)
	}
	if formula, err := f.GetCellFormula("violation-logs", "B2"); err == nil && formula != "" {
		t.Fatalf("公式单元格不应被写成真公式：%q", formula)
	}
}

// 导出文件名必须只由查询结果元数据组成，绝不允许把用户可控字符串（表名/筛选值）拼进路径。
func TestFilenameIgnoresUnsafeID(t *testing.T) {
	table := Table{}
	name := table.Filename("audit-logs", FormatTXT, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), "../../etc/passwd")
	if strings.Contains(name, "..") || strings.Contains(name, "/") {
		t.Fatalf("文件名包含路径穿越片段：%q", name)
	}
	if !strings.HasPrefix(name, "audit-logs-20260102-030405-") || !strings.HasSuffix(name, ".txt") {
		t.Fatalf("文件名格式不对：%q", name)
	}
}
