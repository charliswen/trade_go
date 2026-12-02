// Package csvx 提供财务对账单与订单明细报表导出专用的安全 CSV 写入工具，
// 内置 UTF-8 BOM（防止 Excel 打开中文表头乱码）以及防 CSV 公式注入（CSV Injection）自动转义。
package csvx

import (
	"bytes"
	"encoding/csv"
	"io"
	"regexp"
	"strings"
)

// utf8BOM 为 UTF-8 字节序标记，确保 Windows/macOS Excel 直接双击打开中文 CSV 不乱码。
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// rePureSignedDecimal 匹配纯带符号金额/数值（如 "-100.50"、"+25"），避免误伤正常负数财务金额。
var rePureSignedDecimal = regexp.MustCompile(`^[+-]\d+(?:\.\d+)?$`)

// EscapeCell 对单个单元格执行防 CSV 公式注入转义：
// 凡以 '='、'@'、'\t'、'\r' 开头，或以 '+'/'-' 开头但非纯数值的内容，统一前置单引号 "'" 禁用表格公式执行。
func EscapeCell(cell string) string {
	if cell == "" {
		return ""
	}
	trimmed := strings.TrimLeft(cell, " ")
	if trimmed == "" {
		return cell
	}
	switch trimmed[0] {
	case '=', '@', '\t', '\r':
		return "'" + cell
	case '+', '-':
		if rePureSignedDecimal.MatchString(strings.TrimSpace(cell)) {
			return cell
		}
		return "'" + cell
	default:
		return cell
	}
}

// WriteAll 将表头与多行明细安全写入目标 io.Writer；withUTF8BOM=true 时自动写入 UTF-8 BOM 头。
func WriteAll(w io.Writer, headers []string, rows [][]string, withUTF8BOM bool) error {
	if withUTF8BOM {
		if _, err := w.Write(utf8BOM); err != nil {
			return err
		}
	}
	cw := csv.NewWriter(w)
	if len(headers) > 0 {
		safeHeaders := make([]string, len(headers))
		for i, h := range headers {
			safeHeaders[i] = EscapeCell(h)
		}
		if err := cw.Write(safeHeaders); err != nil {
			return err
		}
	}
	for _, row := range rows {
		safeRow := make([]string, len(row))
		for i, cell := range row {
			safeRow[i] = EscapeCell(cell)
		}
		if err := cw.Write(safeRow); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// EncodeBytes 将表头与多行明细编码为带安全防注入转义的 CSV 字节切片。
func EncodeBytes(headers []string, rows [][]string, withUTF8BOM bool) ([]byte, error) {
	var buf bytes.Buffer
	if err := WriteAll(&buf, headers, rows, withUTF8BOM); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
