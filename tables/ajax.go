package tables

import (
	"html/template"

	"github.com/GoAdminGroup/go-admin/template/types"
	"github.com/GoAdminGroup/go-admin/template/types/action"
)

// reloadSuccessJS 操作成功后提示并自动刷新当前列表
const reloadSuccessJS = `if (data.code === 0) {
    swal(data.msg, '', 'success');
    $.pjax.reload('#pjax-container');
} else {
    swal(data.msg, '', 'error');
}`

// ajaxWithReload 构造「成功后自动刷新列表」的 Ajax action（用于复制等会新增行的操作）
func ajaxWithReload(id string, handler types.Handler) *action.AjaxAction {
	return action.Ajax(id, handler).SetSuccessJS(template.JS(reloadSuccessJS))
}
