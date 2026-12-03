package tables

import (
	"data4test/biz"
	"fmt"
	template2 "html/template"

	"github.com/GoAdminGroup/go-admin/context"
	"github.com/GoAdminGroup/go-admin/modules/auth"
	"github.com/GoAdminGroup/go-admin/modules/db"
	form2 "github.com/GoAdminGroup/go-admin/plugins/admin/modules/form"
	"github.com/GoAdminGroup/go-admin/plugins/admin/modules/table"
	"github.com/GoAdminGroup/go-admin/template"
	"github.com/GoAdminGroup/go-admin/template/types"
	"github.com/GoAdminGroup/go-admin/template/types/form"
)

func GetTestCaseTemplateTable(ctx *context.Context) table.Table {

	testCaseTemplate := table.NewDefaultTable(table.DefaultConfigWithDriver("mysql"))

	info := testCaseTemplate.GetInfo().HideFilterArea()
	userName := auth.Auth(ctx).Name
	info.AddField(biz.T("common.id"), "id", db.Int).
		FieldFilterable()
	info.AddField(biz.T("common.name"), "name", db.Varchar).
		FieldFilterable(types.FilterType{Operator: types.FilterOperatorLike}).
		FieldTrimSpace()
	info.AddField(biz.T("test_case_template.columns"), "columns", db.Text).
		FieldDisplay(func(model types.FieldModel) interface{} {
			return formatLongText(model.Value)
		})
	info.AddField(biz.T("common.remark"), "remark", db.Longtext).
		FieldFilterable(types.FilterType{Operator: types.FilterOperatorLike}).
		FieldTrimSpace().
		FieldWidth(350)
	info.AddField(biz.T("common.user_name"), "create_user", db.Varchar).
		FieldTrimSpace()
	info.AddField(biz.T("test_case_template.update_user"), "update_user", db.Varchar).
		FieldTrimSpace()
	info.AddField(biz.T("common.created_at"), "created_at", db.Timestamp).
		FieldSortable().FieldWidth(110).
		FieldFilterable(types.FilterType{FormType: form.DatetimeRange})
	info.AddField(biz.T("common.updated_at"), "updated_at", db.Timestamp).
		FieldSortable().FieldWidth(110).
		FieldFilterable(types.FilterType{FormType: form.DatetimeRange})
	info.AddField(biz.T("common.deleted_at"), "deleted_at", db.Timestamp).
		FieldHide()

	info.AddActionButton(template2.HTML(biz.T("common.btn_copy")), ajaxWithReload("test_case_template_copy",
		func(ctx *context.Context) (success bool, msg string, data interface{}) {
			id := ctx.FormValue("id")
			var status string
			userNameSub := auth.Auth(ctx).Name
			if err := biz.CopyTestCaseTemplate(id, userNameSub); err == nil {
				status = biz.T("common.operate_success")
				return true, status, ""
			} else {
				status = fmt.Sprintf(biz.T("common.copy_fail"), id, err)
				return false, status, ""
			}
		}))

	info.SetTable("test_case_template").SetTitle(biz.T("test_case_template.title")).SetDescription(biz.T("test_case_template.description"))

	formList := testCaseTemplate.GetForm()

	columnsHelp := template.HTML(biz.T("test_case_template.help_columns"))

	formList.AddField(biz.T("common.id"), "id", db.Int, form.Default).
		FieldDisableWhenCreate()
	formList.AddField(biz.T("common.name"), "name", db.Varchar, form.Text).
		FieldMust()
	formList.AddField(biz.T("test_case_template.columns"), "columns", db.Text, form.TextArea).
		FieldHelpMsg(columnsHelp)
	formList.AddJS(aceEditorJS("columns", "case-template-columns"))
	formList.AddField(biz.T("common.remark"), "remark", db.Longtext, form.TextArea)
	formList.AddField(biz.T("common.user_name"), "create_user", db.Varchar, form.Text).
		FieldDefault(userName).
		FieldHideWhenCreate().
		FieldDisplayButCanNotEditWhenUpdate()
	formList.AddField(biz.T("common.created_at"), "created_at", db.Timestamp, form.Datetime).
		FieldHide().FieldNowWhenInsert().FieldDisableWhenCreate()
	formList.AddField(biz.T("common.updated_at"), "updated_at", db.Timestamp, form.Datetime).
		FieldHide().FieldNowWhenUpdate().FieldDisableWhenCreate()
	formList.AddField(biz.T("common.deleted_at"), "deleted_at", db.Timestamp, form.Datetime).
		FieldHide().FieldDisableWhenCreate().FieldDisableWhenUpdate()

	formList.SetTable("test_case_template").SetTitle(biz.T("test_case_template.title")).SetDescription(biz.T("test_case_template.description"))

	formList.SetPostHook(func(values form2.Values) (err error) {
		ids := values["id"]
		if len(ids) == 0 {
			return nil
		}
		columnsText := ""
		if cols := values["columns"]; len(cols) > 0 {
			columnsText = cols[0]
		}
		if err = biz.UpdateTestCaseTemplateColumns(ids[0], columnsText); err != nil {
			return
		}
		return biz.UpdateTestCaseTemplateUpdateUser(ids[0], userName)
	})

	return testCaseTemplate
}
