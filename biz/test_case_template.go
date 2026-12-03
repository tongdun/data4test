package biz

import (
	"data4test/models"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/GoAdminGroup/go-admin/template/types"
)

// GetTestCaseExportTemplates 返回模板名列表（下拉选项）
func GetTestCaseExportTemplates() (templates []types.FieldOption) {
	var list []TestCaseTemplate
	models.Orm.Table("test_case_template").Order("created_at desc, id desc").Find(&list)
	for _, t := range list {
		if name := strings.TrimSpace(t.Name); name != "" {
			templates = append(templates, types.FieldOption{Value: name, Text: name})
		}
	}
	if len(templates) == 0 {
		templates = GetNoSelectOption(T("test_case.define_export_template"))
	}
	return
}

// GetTestCaseExportTemplateByName 按名取单个模板
func GetTestCaseExportTemplateByName(name string) (template TestCaseExportTemplate, err error) {
	var row TestCaseTemplate
	models.Orm.Table("test_case_template").Where("name = ?", name).Find(&row)
	if strings.TrimSpace(row.Name) == "" {
		err = fmt.Errorf(T("error.template_not_found"), name)
		return
	}
	template.Columns = parseColumns(row.Columns)
	if len(template.Columns) == 0 {
		err = fmt.Errorf(T("test_case.template_no_columns"), name)
	}
	return
}

// UpdateTestCaseTemplateColumns 回写模板列定义（YAML 文本）
func UpdateTestCaseTemplateColumns(id, columns string) (err error) {
	err = models.Orm.Table("test_case_template").Where("id = ?", id).Update("columns", columns).Error
	if err != nil {
		Logger.Error("%s", err)
	}
	return
}

// UpdateTestCaseTemplateUpdateUser 回写更新人
func UpdateTestCaseTemplateUpdateUser(id, userName string) (err error) {
	err = models.Orm.Table("test_case_template").Where("id = ?", id).Update("update_user", userName).Error
	if err != nil {
		Logger.Error("%s", err)
	}
	return
}

// CopyTestCaseTemplate 复制用例模板：名称追加「_复制」，同名时递增序号，列定义与备注原样复制，创建人/更新人记为当前用户
func CopyTestCaseTemplate(id, userName string) (err error) {
	var src TestCaseTemplate
	models.Orm.Table("test_case_template").Where("id = ?", id).Find(&src)
	if strings.TrimSpace(src.Name) == "" {
		err = fmt.Errorf(T("error.template_not_found"), id)
		Logger.Error("%s", err)
		return
	}

	base := fmt.Sprintf(T("template.copy_suffix"), src.Name)
	name := base
	for i := 2; ; i++ {
		var exist TestCaseTemplate
		models.Orm.Table("test_case_template").Where("name = ?", name).Find(&exist)
		if strings.TrimSpace(exist.Name) == "" {
			break
		}
		name = fmt.Sprintf("%s_%d", base, i)
	}

	row := TestCaseTemplate{
		Name:       name,
		Columns:    src.Columns,
		Remark:     src.Remark,
		CreateUser: userName,
		UpdateUser: userName,
	}
	err = models.Orm.Table("test_case_template").Create(&row).Error
	if err != nil {
		Logger.Error("%s", err)
	}
	return
}

// ColumnsToYamlText 列切片 → YAML 文本（每行「Excel列名: 系统字段名」，从上到下）
func ColumnsToYamlText(cols []ExportColumn) string {
	lines := make([]string, 0, len(cols))
	for _, c := range cols {
		if strings.TrimSpace(c.Field) == "" {
			continue
		}
		lines = append(lines, c.Title+": "+c.Field)
	}
	return strings.Join(lines, "\n")
}

// parseColumns 解析列定义文本：兼容旧 JSON 数组，否则按 YAML 行（「Excel列名: 系统字段名」）解析
func parseColumns(text string) []ExportColumn {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if strings.HasPrefix(text, "[") {
		var cols []ExportColumn
		if err := json.Unmarshal([]byte(text), &cols); err == nil {
			return cols
		}
	}
	return yamlLinesToColumns(text)
}

// yamlLinesToColumns YAML 行文本（每行「Excel列名: 系统字段名」）→ 列切片
func yamlLinesToColumns(text string) []ExportColumn {
	cols := make([]ExportColumn, 0)
	for _, line := range strings.Split(text, "\n") {
		title, field := splitColumnLine(line)
		if field == "" {
			continue
		}
		cols = append(cols, ExportColumn{Title: title, Field: field})
	}
	return cols
}

// splitColumnLine 将「Excel列名: 系统字段名」按第一个 : 切分；空行/注释行或缺失字段时 field 置空
func splitColumnLine(line string) (title, field string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", ""
	}
	if idx := strings.Index(line, ":"); idx >= 0 {
		return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:])
	}
	return line, ""
}
