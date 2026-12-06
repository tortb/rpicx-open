// Package logexport 承载 Spec 17-2 的日志导出：文件渲染（TXT / XLSX）与异步任务台账。
//
// 单独成包的原因：渲染与转义是「安全边界」，必须只有一份实现——同步导出、异步任务
// 都调用同一组函数，任何一个入口忘记转义都会被这里的测试挡住。
package logexport

import (
	"bufio"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/xuri/excelize/v2"
)

// maxCellRunes 是单个单元格的长度上限。Excel 硬限制 32767 字符，超了整份工作簿会损坏；
// 日志里的 user_agent / query_string 都是自由文本，必须在写出前裁掉。
const maxCellRunes = 32000

// 支持的导出格式白名单，同时用于校验请求参数与生成文件名后缀。
const (
	FormatTXT  = "txt"
	FormatXLSX = "xlsx"
)

// Table 一份待渲染的表格数据：表头 + 行。所有取值按字符串处理，
// 数字/时间在渲染前由调用方格式化成展示口径，导出文件里不出现裸结构体。
type Table struct {
	Sheet   string
	Headers []string
	Rows    [][]string
}

// ValidFormat 判断请求的导出格式是否受支持。
func ValidFormat(format string) bool { return format == FormatTXT || format == FormatXLSX }

// ContentType 返回格式对应的 MIME，供下载头使用。
func ContentType(format string) string {
	if format == FormatXLSX {
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	return "text/plain; charset=utf-8"
}

// Filename 生成稳定的导出文件名：<prefix>-<UTC 时间>-<任务 ID 前 8 位>.<format>。
// 产物文件名只由这个函数产生，调用方永远不能把用户输入拼进路径；
// 这里再对 prefix/id 做一次白名单清洗——防护必须内建在唯一的文件名生成入口，
// 不能依赖「调用方一定传 UUID」这种口头约定。
func (t Table) Filename(prefix, format string, at time.Time, id string) string {
	stem := sanitizeFilenamePart(prefix) + "-" + at.UTC().Format("20060102-150405")
	if suffix := sanitizeFilenamePart(id); suffix != "" {
		if len(suffix) >= 8 {
			suffix = suffix[:8]
		}
		stem += "-" + suffix
	}
	return stem + "." + format
}

// sanitizeFilenamePart 只保留 [A-Za-z0-9._-]，其余字符替换为 '-'，并去掉首尾与重复的 '.'
// （折叠后仍可能出现的 ".." 由去空段逻辑消除），确保任何输入都产生不出 "/"、".." 这类路径片段。
func sanitizeFilenamePart(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	parts := strings.Split(b.String(), ".")
	kept := parts[:0]
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, ".")
}

// Write 按格式把表格写到 w。
func (t Table) Write(w io.Writer, format string) error {
	if format == FormatXLSX {
		return t.writeXLSX(w)
	}
	return t.writeTXT(w)
}

// writeTXT 输出带 BOM 的 UTF-8：不带 BOM 时 Excel 双击打开会把中文按本地代码页解析成乱码。
// 分隔符用制表符，因此单元格内的制表与换行先压成空格，避免串列串行。
func (t Table) writeTXT(w io.Writer) error {
	bw := bufio.NewWriter(w)
	if _, err := bw.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	writeLine := func(cells []string) error {
		parts := make([]string, 0, len(cells))
		for _, c := range escapeRow(cells) {
			parts = append(parts, strings.Map(func(r rune) rune {
				if r == '\t' || r == '\n' || r == '\r' {
					return ' '
				}
				return r
			}, c))
		}
		if _, err := bw.WriteString(strings.Join(parts, "\t")); err != nil {
			return err
		}
		_, err := bw.WriteString("\r\n")
		return err
	}
	if err := writeLine(t.Headers); err != nil {
		return err
	}
	for _, row := range t.Rows {
		if err := writeLine(row); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// writeXLSX 用仓库已有的 excelize 依赖生成最小工作簿（不新增第三方库，
// 且 [Content_Types].xml / workbook / worksheet 等结构由库负责，避免手写 XML 出错）。
func (t Table) writeXLSX(w io.Writer) error {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := t.Sheet
	if sheet == "" {
		sheet = "Sheet1"
	}
	if sheet != "Sheet1" {
		index, err := f.NewSheet(sheet)
		if err != nil {
			return err
		}
		f.SetActiveSheet(index)
		_ = f.DeleteSheet("Sheet1")
	}
	for i, h := range escapeRow(t.Headers) {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return err
		}
		// SetCellStr：以文本单元格写入，值不会被当作公式求值
		if err := f.SetCellStr(sheet, cell, h); err != nil {
			return err
		}
	}
	for rowIdx, raw := range t.Rows {
		for i, value := range escapeRow(raw) {
			cell, err := excelize.CoordinatesToCellName(i+1, rowIdx+2)
			if err != nil {
				return err
			}
			if err := f.SetCellStr(sheet, cell, value); err != nil {
				return err
			}
		}
	}
	for i := range t.Headers {
		col, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return err
		}
		if err := f.SetColWidth(sheet, col, col, 24); err != nil {
			return err
		}
	}
	return f.Write(w)
}

// EscapeFormula 做 CSV/公式注入转义：去掉前导空白（含制表）后以 = + - @ 开头的值，
// 会被 Excel / LibreOffice 当作公式求值（`=cmd|' /C calc'!A0` 是已知的可利用载荷），
// 因此在最前面补一个单引号，强制它按文本处理。
//
// 双重保险：xlsx 侧本身也用文本单元格写入，这里的单引号保证「文件被再次按 CSV/TSV 导入」
// 或「TXT 直接双击打开」时同样不会被求值。
func EscapeFormula(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n\v\f\u00a0")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		return "'" + value
	default:
		return value
	}
}

// escapeRow 对整行做清洗 + 公式转义，供 TXT/XLSX 两条渲染路径共用。
func escapeRow(row []string) []string {
	out := make([]string, 0, len(row))
	for _, cell := range row {
		out = append(out, EscapeFormula(cleanCell(cell)))
	}
	return out
}

// cleanCell 丢弃不可见控制字符并裁到 Excel 单元格长度上限，避免导出文件损坏；
// 制表/换行原样保留，由 TXT 路径自行压平（XLSX 里换行是合法的单元格内换行）。
//
// 判定口径：unicode.IsControl 覆盖 C0（NUL..ESC、含 0x7F）与 C1（0x80..0x9F）——
// 这些码位都不是 XML 1.0 合法字符，留在 xlsx 的 sharedStrings 里会让工作簿打不开；
// U+FFFE / U+FFFF 是非字符（noncharacter），同样裁掉。
// 非法 UTF-8 字节在 range 阶段已被转成 U+FFFD，属于可见的「替换符」，保留。
func cleanCell(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		switch {
		case r == '\t', r == '\n', r == '\r':
			b.WriteRune(r)
		case utf16Surrogate(r):
			// 落单的 UTF-16 代理半区无法编码成合法 UTF-8/XML，替换成 '?' 而不是丢弃，
			// 保留「这里原本有字符」的信息，避免导出内容与库内数据对不上。
			b.WriteRune('?')
		case unicode.IsControl(r) || r == 0xFFFE || r == 0xFFFF:
			// 其余控制字符（ESC/NUL 等）直接丢弃：日志自由文本里它们没有展示价值
		default:
			b.WriteRune(r)
		}
	}
	return truncateRunes(strings.TrimRight(b.String(), " "), maxCellRunes)
}

// utf16Surrogate 判断码位是否落在 UTF-16 代理区（D800..DFFF）。
// 标准库 utf16.IsSurrogate 是唯一口径，不再自己比数值，避免与 EncodeRune 的语义漂移。
func utf16Surrogate(r rune) bool { return utf16.IsSurrogate(r) }

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}
