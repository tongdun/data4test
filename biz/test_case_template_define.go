package biz

// TestCaseTemplate 测试用例导入/导出模板（独立表 test_case_template，一行一个模板）
type TestCaseTemplate struct {
	Id         int64  `gorm:"column:id" json:"id"`
	Name       string `gorm:"column:name" json:"name"`
	Columns    string `gorm:"column:columns" json:"columns"` // 列定义 YAML：每行「Excel列名: 系统字段名」
	Remark     string `gorm:"column:remark" json:"remark"`
	CreateUser string `gorm:"column:create_user" json:"create_user"`
	UpdateUser string `gorm:"column:update_user" json:"update_user"`
}
