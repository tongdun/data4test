package tables

import (
	"fmt"
	"html/template"
)

// formatLongText 将（可能多行的）长文本单元格格式化展示：HTML 转义 + 保留换行（pre-wrap），超长折叠。
// 交互与系统参数 value_list 的列表展示保持一致。
func formatLongText(v string) interface{} {
	if len(v) == 0 {
		return ""
	}
	escaped := template.HTMLEscapeString(v)
	const threshold = 200
	if len(v) <= threshold {
		return template.HTML(fmt.Sprintf(`<div style="white-space:pre-wrap;word-break:break-all">%s</div>`, escaped))
	}
	runes := []rune(v)
	maxLen := threshold
	if maxLen > len(runes) {
		maxLen = len(runes)
	}
	short := template.HTMLEscapeString(string(runes[:maxLen]))
	remain := template.HTMLEscapeString(string(runes[maxLen:]))
	return template.HTML(fmt.Sprintf(
		`<details style="max-width:960px;max-height:300px;overflow-y:auto"><summary style="cursor:pointer;overflow:hidden;text-overflow:ellipsis;white-space:pre-wrap;word-break:break-all">%s...</summary><div style="margin-top:4px;padding:4px;background:#f5f5f5;border-radius:2px;white-space:pre-wrap;word-break:break-all">%s</div></details>`,
		short, remain))
}
