package pages

import (
	"data4test/biz"
	"data4test/models"
	"encoding/json"
	"fmt"
	"html/template"

	"github.com/GoAdminGroup/go-admin/template/chartjs"
	"github.com/GoAdminGroup/go-admin/template/types"
	"github.com/gin-gonic/gin"
)

// GetCaseStatisticsReportContent 根据用例统计定义 id 渲染最新的统计报告
func GetCaseStatisticsReportContent(ctx *gin.Context) (types.Panel, error) {
	id := ctx.Query("id")
	var report biz.CaseStatisticsReport
	models.Orm.Table("case_statistics_report").
		Where("status = ? AND related_stat_id = ?", "finished", id).
		Order("created_at desc").
		Limit(1).
		Find(&report)

	if report.Id == 0 || len(report.ReportData) == 0 {
		return noCaseStatisticsReport(), nil
	}

	var csData biz.CaseStatisticsReportData
	if err := json.Unmarshal([]byte(report.ReportData), &csData); err != nil {
		biz.Logger.Error("解析用例统计报告失败: %v", err)
		return types.Panel{}, err
	}
	return renderCaseStatisticsReport(ctx, csData, report)
}

// GetCaseStatisticsReportById 根据报告 id 渲染指定用例统计报告（供报告列表查看）
func GetCaseStatisticsReportById(ctx *gin.Context) (types.Panel, error) {
	id := ctx.Query("id")
	var report biz.CaseStatisticsReport
	models.Orm.Table("case_statistics_report").
		Where("id = ?", id).
		Find(&report)

	if report.Id == 0 || len(report.ReportData) == 0 {
		return noCaseStatisticsReport(), nil
	}

	var csData biz.CaseStatisticsReportData
	if err := json.Unmarshal([]byte(report.ReportData), &csData); err != nil {
		biz.Logger.Error("解析用例统计报告失败: %v", err)
		return types.Panel{}, err
	}
	return renderCaseStatisticsReport(ctx, csData, report)
}

// noCaseStatisticsReport 无报告时的占位面板
func noCaseStatisticsReport() types.Panel {
	return types.Panel{
		Content:     template.HTML(`<div style='padding:40px;text-align:center'><h3>` + biz.T("case_statistics.no_report") + `</h3></div>`),
		Title:       template.HTML(biz.T("case_statistics.report_type")),
		Description: template.HTML(biz.T("case_statistics.description")),
	}
}

// renderCaseStatisticsReport 渲染用例统计报告（供定义页最新报告 + 报告列表历史报告共用）
func renderCaseStatisticsReport(ctx *gin.Context, csData biz.CaseStatisticsReportData, report biz.CaseStatisticsReport) (types.Panel, error) {
	cookie, _ := ctx.Cookie("data_locale")
	dataLocale := biz.GetDataLocale(cookie, biz.GetLocale())

	// ===== 概览 KPI =====
	kpi := caseStatKpiCards(csData.Overview)

	// ===== 测试执行趋势 =====
	trend := caseStatTrendBlock(csData)

	// ===== 计划 vs 实际进度 =====
	plan := caseStatPlanBlock(csData)

	// ===== 测试结果分布饼图 =====
	resultPie := caseStatResultPie(csData.ResultDistribution)

	// ===== 测试是否执行饼图 =====
	execPie := caseStatExecPie(csData.Overview)

	// ===== 功能开发者 / 用例设计者 / 用例执行者 饼图 =====
	personPies := `<div class="row">` +
		caseStatCountPie("csFunDevPie", biz.T("case_statistics.by_fun_developer"), csData.ByFunDeveloper) +
		caseStatCountPie("csDesignerPie", biz.T("case_statistics.by_case_designer"), csData.ByCaseDesigner) +
		caseStatCountPie("csExecutorPie", biz.T("case_statistics.by_case_executor"), csData.ByCaseExecutor) +
		`</div>`

	// ===== 模块维度总表 =====
	moduleTable := caseStatModuleTable(csData.ModuleStats, dataLocale, csData.Overview.IntroVersions, csData.Overview.Product)

	// ===== 用例执行者统计列表 =====
	executorTable := caseStatExecutorTable(csData.ExecutorStats, csData.Overview.IntroVersions, csData.Overview.Product)

	// ===== 扩展信息维度 =====
	var extHTML string
	if n := len(csData.ExtInfoStats); n > 0 {
		extHTML += `<div class="row">`
		for i, ext := range csData.ExtInfoStats {
			// 每行最多 3 个字段；最后一行不足 3 个时展开铺满整行
			remaining := n - (i/3)*3
			if remaining > 3 {
				remaining = 3
			}
			colClass := "col-md-4"
			if remaining == 1 {
				colClass = "col-md-12"
			} else if remaining == 2 {
				colClass = "col-md-6"
			}
			extHTML += caseStatCountTable(biz.T("case_statistics.ext_info_dimension")+" · "+ext.Key, ext.Key, ext.Items, colClass, csData.Overview.IntroVersions, csData.Overview.Product)
		}
		extHTML += `</div>`
	}

	// ===== 失败 / 未执行用例下钻 =====
	drilldown := caseStatDrilldown(csData, dataLocale)

	pieRow := `<div class="row">` + execPie + resultPie +
		caseStatCountPie("csPriorityPie", biz.T("case_statistics.by_priority"), csData.ByPriority) +
		`</div>`

	content := kpi + pieRow + personPies + plan + trend + moduleTable + executorTable + drilldown + extHTML + string(reportStyle())

	reportName := biz.GetCaseCountLocalized(csData.Overview.Name, dataLocale)
	if reportName == "" {
		reportName = biz.T("case_statistics.description")
	}

	return types.Panel{
		Content:     template.HTML(content),
		Title:       template.HTML(biz.T("case_statistics.report_type")),
		Description: template.HTML(fmt.Sprintf(`<div style="display:flex;justify-content:space-between"><span>%s</span><span style="color:#888">%s: %s</span></div>`, template.HTMLEscapeString(reportName), biz.T("schedule_report.generated_at"), report.CreatedAt)),
	}, nil
}

// caseStatKpiCards 概览 KPI 卡片（两行布局，info-box 风格，与定时任务报告一致）
func caseStatKpiCards(ov biz.CaseStatOverview) string {
	box := func(icon, color, num, label string) string {
		return reportInfoBox(num, label, icon, color)
	}
	row1 := fmt.Sprintf(`<div class="row">%s%s%s%s</div>`,
		box("fa-folder", "blue", fmt.Sprintf("%d", ov.ModuleCount), biz.T("case_statistics.module_count")),
		box("fa-list", "aqua", fmt.Sprintf("%d", ov.TotalCases), biz.T("case_statistics.total_cases")),
		box("fa-minus-circle", "yellow", fmt.Sprintf("%d", ov.Untest), biz.T("test_case.result_untest")),
		box("fa-percent", "teal", fmt.Sprintf("%.1f%%", ov.ExecRate), biz.T("case_statistics.exec_rate")))
	row2 := fmt.Sprintf(`<div class="row">%s%s%s%s</div>`,
		box("fa-check-circle", "green", fmt.Sprintf("%d", ov.Pass), biz.T("common.pass")),
		box("fa-times-circle", "red", fmt.Sprintf("%d", ov.Fail), biz.T("common.fail")),
		box("fa-code-fork", "purple", fmt.Sprintf("%d", ov.Unmerged), biz.T("test_case.result_unmerged")),
		box("fa-percent", "green", fmt.Sprintf("%.1f%%", ov.PassRate), biz.T("case_statistics.pass_rate")))
	return row1 + row2
}

// caseStatResultPie 测试结果分布饼图
func caseStatResultPie(distribution []biz.CountItem) string {
	labels := make([]string, 0, len(distribution))
	counts := make([]float64, 0, len(distribution))
	colors := make([]chartjs.Color, 0, len(distribution))
	legendLabels := make([]map[string]string, 0, len(distribution))
	for _, item := range distribution {
		name := caseStatResultLabel(item.Name)
		labels = append(labels, name)
		counts = append(counts, float64(item.Count))
		colors = append(colors, caseStatResultColor(item.Name))
		legendLabels = append(legendLabels, map[string]string{
			"label": fmt.Sprintf(" %s - %d", name, item.Count),
			"color": caseStatResultLegendColor(item.Name),
		})
	}
	if len(labels) == 0 {
		return `<div class="col-md-4">` + reportCard(biz.T("case_statistics.result_distribution"), "", "") + `</div>`
	}
	return reportPie("csResultPie", biz.T("case_statistics.result_distribution"), "", labels, counts, colors, legendLabels)
}

// caseStatExecPie 测试是否执行饼图（已执行 vs 未执行）
func caseStatExecPie(ov biz.CaseStatOverview) string {
	executed := ov.TotalCases - ov.Untest
	labels := []string{biz.T("case_statistics.executed"), biz.T("case_statistics.not_executed")}
	counts := []float64{float64(executed), float64(ov.Untest)}
	colors := []chartjs.Color{colorPass, colorUntest}
	legendLabels := []map[string]string{
		{"label": fmt.Sprintf(" %s - %d", biz.T("case_statistics.executed"), executed), "color": "green"},
		{"label": fmt.Sprintf(" %s - %d", biz.T("case_statistics.not_executed"), ov.Untest), "color": "black"},
	}
	return reportPie("csExecPie", biz.T("case_statistics.exec_or_not"), "", labels, counts, colors, legendLabels)
}

// caseStatCountPie 通用计数饼图（用于人员/扩展等维度）
func caseStatCountPie(id, title string, items []biz.CountItem) string {
	labels := make([]string, 0, len(items))
	counts := make([]float64, 0, len(items))
	colors := make([]chartjs.Color, 0, len(items))
	legendLabels := make([]map[string]string, 0, len(items))
	for i, item := range items {
		name := caseStatCountLabel(item.Name)
		labels = append(labels, name)
		counts = append(counts, float64(item.Count))
		pieColor := identityColor(i)
		legendColor := identityLegendColor(i)
		if item.Name == biz.ExtEmptyPlaceholder {
			// 空值统一灰色配色
			pieColor = colorUntest
			legendColor = "black"
		}
		colors = append(colors, pieColor)
		legendLabels = append(legendLabels, map[string]string{
			"label": fmt.Sprintf(" %s - %d", name, item.Count),
			"color": legendColor,
		})
	}
	if len(labels) == 0 {
		return `<div class="col-md-4">` + reportCard(title, "", "") + `</div>`
	}
	return reportPie(id, title, "", labels, counts, colors, legendLabels)
}

// caseStatCountLabel 计数饼图切片名：空值占位符翻译为「空值」
func caseStatCountLabel(name string) string {
	if name == biz.ExtEmptyPlaceholder {
		return biz.T("case_statistics.empty_value")
	}
	return name
}

// caseStatModuleTable 按模块统计用例执行表
func caseStatModuleTable(items []biz.CaseStatModuleItem, dataLocale, introVersions, product string) string {
	headers := []string{
		biz.T("case_statistics.level1"),
		biz.T("case_statistics.level2"),
		biz.T("common.case_module"),
		biz.T("case_statistics.total"),
		biz.T("case_statistics.executed"),
		biz.T("common.pass"),
		biz.T("common.fail"),
		biz.T("common.status_discarded"),
		biz.T("test_case.result_unmerged"),
		biz.T("case_statistics.not_executed"),
		biz.T("case_statistics.pass_rate"),
		biz.T("case_statistics.exec_rate"),
	}

	var rows []string
	for _, item := range items {
		level1 := item.Level1
		if level1 == "" {
			level1 = biz.T("case_statistics.ungrouped")
		} else {
			level1 = biz.GetCaseCountLocalized(level1, dataLocale)
		}
		level2 := biz.GetCaseCountLocalized(item.Level2, dataLocale)
		module := biz.GetCaseCountLocalized(item.Module, dataLocale)

		failCell := fmt.Sprintf("%d", item.Fail)
		if item.Fail > 0 {
			failCell = fmt.Sprintf(`<a href="%s" target="_blank" style="color:red">%d</a>`, caseStatDrillURL("fail", item.Module, introVersions, product), item.Fail)
		}
		untestCell := fmt.Sprintf("%d", item.Untest)
		if item.Untest > 0 {
			untestCell = fmt.Sprintf(`<a href="%s" target="_blank">%d</a>`, caseStatDrillURL("untest", item.Module, introVersions, product), item.Untest)
		}

		rows = append(rows, fmt.Sprintf(`<tr><td>%s</td><td>%s</td><td>%s</td><td>%d</td><td>%d</td><td>%d</td><td>%s</td><td>%d</td><td>%d</td><td>%s</td><td>%.1f%%</td><td>%.1f%%</td></tr>`,
			template.HTMLEscapeString(level1),
			template.HTMLEscapeString(level2),
			template.HTMLEscapeString(module),
			item.Total, item.Total-item.Untest, item.Pass, failCell, item.Deprecated, item.Unmerged, untestCell, item.PassRate, item.ExecRate))
	}
	return reportCard(biz.T("case_statistics.module_dimension"), "", reportTable(headers, rows))
}

// caseStatExecutorTable 按人员统计用例执行列表（总用例数/已执行/通过/失败/废弃/暂未合入/未执行/执行率）
// 六类结果数字可下钻到用例列表，按执行者 + 结果状态过滤，并携带报告统计口径（引入版本/产品线）
func caseStatExecutorTable(items []biz.CaseStatExecutorItem, introVersions, product string) string {
	headers := []string{
		biz.T("case_statistics.by_case_executor"),
		biz.T("case_statistics.executor_total"),
		biz.T("case_statistics.executor_executed"),
		biz.T("case_statistics.executor_pass"),
		biz.T("case_statistics.executor_fail"),
		biz.T("case_statistics.executor_deprecated"),
		biz.T("case_statistics.executor_unmerged"),
		biz.T("case_statistics.executor_untest"),
		biz.T("case_statistics.exec_rate"),
	}
	var rows []string
	for _, it := range items {
		rows = append(rows, fmt.Sprintf(`<tr><td>%s</td><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%.1f%%</td></tr>`,
			template.HTMLEscapeString(caseStatCountLabel(it.Name)),
			it.Total,
			caseStatExecutorCell(it.Executed, it.Name, "executed", introVersions, product),
			caseStatExecutorCell(it.Pass, it.Name, "pass", introVersions, product),
			caseStatExecutorCell(it.Fail, it.Name, "fail", introVersions, product),
			caseStatExecutorCell(it.Deprecated, it.Name, "deprecated", introVersions, product),
			caseStatExecutorCell(it.Unmerged, it.Name, "unmerged", introVersions, product),
			caseStatExecutorCell(it.Untest, it.Name, "untest", introVersions, product),
			it.ExecRate))
	}
	return reportCard(biz.T("case_statistics.executor_stat_title"), "", reportTable(headers, rows))
}

// caseStatExecutorCell 按人员统计的数字单元格：count>0 时渲染为下钻链接，跳转用例列表按执行者+结果状态过滤。
// 空执行者占位符（-）转为空串，查询时匹配 case_executor 为空/NULL。
func caseStatExecutorCell(count int, name, result, introVersions, product string) string {
	if count <= 0 {
		return fmt.Sprintf("%d", count)
	}
	executorName := name
	if executorName == biz.ExtEmptyPlaceholder {
		executorName = ""
	}
	href := "/admin/info/test_case?executor_result=" + template.URLQueryEscaper(result) +
		"&executor_name=" + template.URLQueryEscaper(executorName)
	if introVersions != "" {
		href += "&executor_intro_versions=" + template.URLQueryEscaper(introVersions)
	}
	if product != "" {
		href += "&executor_product=" + template.URLQueryEscaper(product)
	}
	return fmt.Sprintf(`<a href="%s" target="_blank">%d</a>`, href, count)
}

// caseStatCountTable 通用计数表（功能开发者/用例设计者/用例执行者/扩展字段）
// extKey 非空时，计数数字渲染为超链，跳转到用例列表并按扩展字段子键值过滤（携带报告统计口径的引入版本/产品线）
func caseStatCountTable(title, extKey string, items []biz.CountItem, colClass, introVersions, product string) string {
	headers := []string{biz.T("case_statistics.dim_name"), biz.T("case_statistics.dim_count")}
	var rows []string
	for _, it := range items {
		countCell := fmt.Sprintf("%d", it.Count)
		if extKey != "" {
			// 空值占位符（-）回退为空串，过滤时匹配扩展字段缺失/为空的用例
			extValue := it.Name
			if extValue == biz.ExtEmptyPlaceholder {
				extValue = ""
			}
			href := "/admin/info/test_case?ext_key=" + template.URLQueryEscaper(extKey) + "&ext_value=" + template.URLQueryEscaper(extValue)
			if introVersions != "" {
				href += "&ext_intro_versions=" + template.URLQueryEscaper(introVersions)
			}
			if product != "" {
				href += "&ext_product=" + template.URLQueryEscaper(product)
			}
			countCell = fmt.Sprintf(`<a href="%s" target="_blank">%d</a>`, href, it.Count)
		}
		rows = append(rows, fmt.Sprintf(`<tr><td>%s</td><td>%s</td></tr>`, template.HTMLEscapeString(it.Name), countCell))
	}
	return `<div class="` + colClass + `">` + reportCard(title, "", reportTable(headers, rows)) + `</div>`
}

// caseStatDrillURL 构造用例统计报告下钻链接，携带报告统计口径（引入版本/产品线）。
// result 为 fail 或 untest：fail 用真实字段 test_result 以便筛选框回显「失败」，
// untest 是补集（含空值），用虚拟标记 untest_broad=1 表达。module 用真实字段回显模块筛选。
// introVersions/product 为多值口径，单选框无法回显，仍走虚拟参数 stat_intro_versions/stat_product。
func caseStatDrillURL(result, module, introVersions, product string) string {
	var href string
	if result == "untest" {
		href = "/admin/info/test_case?untest_broad=1"
	} else {
		href = "/admin/info/test_case?test_result=" + template.URLQueryEscaper(result)
	}
	if module != "" {
		href += "&module=" + template.URLQueryEscaper(module)
	}
	if introVersions != "" {
		href += "&stat_intro_versions=" + template.URLQueryEscaper(introVersions)
	}
	if product != "" {
		href += "&stat_product=" + template.URLQueryEscaper(product)
	}
	return href
}

// caseStatDrilldown 失败用例下钻（含备注）
func caseStatDrilldown(csData biz.CaseStatisticsReportData, dataLocale string) string {
	url := caseStatDrillURL("fail", "", csData.Overview.IntroVersions, csData.Overview.Product)
	return caseStatDetailBox(biz.T("case_statistics.fail_cases"), url, dataLocale, csData.FailCases)
}

// caseStatDetailBox 单个用例明细列表（失败/未执行），含备注列
func caseStatDetailBox(title, filterURL, dataLocale string, cases []biz.CaseStatCaseDetail) string {
	link := fmt.Sprintf(`<a href="%s" target="_blank">%s (%d) &raquo;</a>`, filterURL, title, len(cases))

	headers := []string{
		biz.T("common.case_number"),
		biz.T("common.case_title"),
		biz.T("common.case_module"),
		biz.T("common.remark"),
	}
	var rows []string
	for _, c := range cases {
		caseName := biz.GetCaseLocalized(c.CaseNumber, c.Module, dataLocale, biz.FieldCaseName)
		if caseName == "" {
			caseName = c.CaseName
		}
		module := biz.GetCaseLocalized(c.CaseNumber, c.Module, dataLocale, biz.FieldCaseModule)
		if module == "" {
			module = c.Module
		}
		rows = append(rows, fmt.Sprintf(`<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
			template.HTMLEscapeString(c.CaseNumber),
			template.HTMLEscapeString(caseName),
			template.HTMLEscapeString(module),
			template.HTMLEscapeString(c.Remark)))
	}
	return reportCard(title, link, reportTable(headers, rows))
}

func caseStatResultLabel(name string) string {
	switch name {
	case "pass":
		return biz.T("common.pass")
	case "fail":
		return biz.T("common.fail")
	case "untest":
		return biz.T("test_case.result_untest")
	case "part":
		return biz.T("test_case.result_part")
	case "deprecated":
		return biz.T("common.status_discarded")
	case "unmerged":
		return biz.T("test_case.result_unmerged")
	}
	return name
}

func caseStatResultColor(name string) chartjs.Color {
	switch name {
	case "pass":
		return colorPass
	case "fail":
		return colorFail
	case "untest":
		return colorUntest
	case "part":
		return colorPart
	case "deprecated":
		return colorDeprecated
	case "unmerged":
		return colorUnmerged
	}
	return "rgba(120,120,120,1)"
}

func caseStatResultLegendColor(name string) string {
	switch name {
	case "pass":
		return "green"
	case "fail":
		return "red"
	case "part":
		return "yellow"
	case "unmerged":
		return "blue"
	default:
		return "black"
	}
}

// trendChartData 趋势图前端数据（日/周一套），序列化后注入页面 JS
type trendChartData struct {
	Labels   []string `json:"labels"`
	ExecCum  []int    `json:"exec_cum"`
	PassCum  []int    `json:"pass_cum"`
	FailCum  []int    `json:"fail_cum"`
	OtherCum []int    `json:"other_cum"`
	PassNew  []int    `json:"pass_new"`
	FailNew  []int    `json:"fail_new"`
	OtherNew []int    `json:"other_new"`
}

// trendChartDataFrom 将趋势点序列转为前端图表数据
func trendChartDataFrom(points []biz.CaseStatTrendPoint) trendChartData {
	d := trendChartData{
		Labels:   make([]string, 0, len(points)),
		ExecCum:  make([]int, 0, len(points)),
		PassCum:  make([]int, 0, len(points)),
		FailCum:  make([]int, 0, len(points)),
		OtherCum: make([]int, 0, len(points)),
		PassNew:  make([]int, 0, len(points)),
		FailNew:  make([]int, 0, len(points)),
		OtherNew: make([]int, 0, len(points)),
	}
	for _, p := range points {
		d.Labels = append(d.Labels, p.Label)
		d.ExecCum = append(d.ExecCum, p.ExecCum)
		d.PassCum = append(d.PassCum, p.PassCum)
		d.FailCum = append(d.FailCum, p.FailCum)
		d.OtherCum = append(d.OtherCum, p.OtherCum)
		d.PassNew = append(d.PassNew, p.PassNew)
		d.FailNew = append(d.FailNew, p.FailNew)
		d.OtherNew = append(d.OtherNew, p.OtherNew)
	}
	return d
}

// caseStatTrendBlock 测试执行趋势区块：单实例折线 + 柱状，日/周数据切换。
// 不用隐藏容器预渲染两套图（会因 Chart.js responsive 导致高度跳变），只在切换时更新数据。
// 无趋势数据（历史报告）时返回空，不渲染。
func caseStatTrendBlock(csData biz.CaseStatisticsReportData) string {
	if len(csData.TrendDaily) == 0 {
		return ""
	}
	dailyJSON, _ := json.Marshal(trendChartDataFrom(csData.TrendDaily))
	weeklyJSON, _ := json.Marshal(trendChartDataFrom(csData.TrendWeekly))

	switchHTML := fmt.Sprintf(`<span style="display:inline-flex;border:1px solid #d2d6de;border-radius:4px;overflow:hidden">
<button id="csTrendBtnDaily" onclick="switchCaseStatTrend('daily')" style="border:none;background:#3c8dbc;color:#fff;font-size:13px;padding:6px 14px;cursor:pointer">%s</button>
<button id="csTrendBtnWeekly" onclick="switchCaseStatTrend('weekly')" style="border:none;background:#fff;color:#444;font-size:13px;padding:6px 14px;cursor:pointer;border-left:1px solid #d2d6de">%s</button>
</span>`, biz.T("case_statistics.trend_daily"), biz.T("case_statistics.trend_weekly"))

	body := fmt.Sprintf(`<div class="row">
<div class="col-md-6">%s</div>
<div class="col-md-6">%s</div>
</div>
<script>%s</script>`,
		reportCard(biz.T("case_statistics.cumulative_progress"), "", `<div style="position:relative;height:320px"><canvas id="csTrendCum"></canvas></div>`),
		reportCard(biz.T("case_statistics.daily_increment"), "", `<div style="position:relative;height:320px"><canvas id="csTrendInc"></canvas></div>`),
		caseStatTrendScript(string(dailyJSON), string(weeklyJSON)))

	return reportCard(biz.T("case_statistics.trend_title"), switchHTML, body)
}

// caseStatTrendScript 生成趋势图前端脚本：两套数据 + 两个单实例图表 + 切换函数（仅更新数据，不重排布局）。
// maintainAspectRatio:false + 固定高度容器，保证日/周切换时高度恒定。
func caseStatTrendScript(dailyJSON, weeklyJSON string) string {
	execLabel, _ := json.Marshal(biz.T("case_statistics.trend_exec_cum"))
	passCumLabel, _ := json.Marshal(biz.T("case_statistics.trend_pass_cum"))
	failCumLabel, _ := json.Marshal(biz.T("case_statistics.trend_fail_cum"))
	otherCumLabel, _ := json.Marshal(biz.T("case_statistics.trend_other_cum"))
	passNewLabel, _ := json.Marshal(biz.T("case_statistics.trend_pass_new"))
	failNewLabel, _ := json.Marshal(biz.T("case_statistics.trend_fail_new"))
	otherNewLabel, _ := json.Marshal(biz.T("case_statistics.trend_other_new"))

	return fmt.Sprintf(`
var csTrendDaily = %s;
var csTrendWeekly = %s;
var csTrendCumChart = new Chart(document.getElementById('csTrendCum'), {
  type: 'line',
  data: {
    labels: csTrendDaily.labels,
    datasets: [
      {label: %s, data: csTrendDaily.exec_cum, borderColor: '#3c8dbc', backgroundColor: '#3c8dbc', fill: false, lineTension: 0.1},
      {label: %s, data: csTrendDaily.pass_cum, borderColor: '#00a65a', backgroundColor: '#00a65a', fill: false, lineTension: 0.1},
      {label: %s, data: csTrendDaily.fail_cum, borderColor: '#dd4b39', backgroundColor: '#dd4b39', fill: false, lineTension: 0.1},
      {label: %s, data: csTrendDaily.other_cum, borderColor: '#a0a0a0', backgroundColor: '#a0a0a0', fill: false, lineTension: 0.1}
    ]
  },
  options: { responsive: true, maintainAspectRatio: false, plugins: { legend: { display: true, position: 'bottom' } }, scales: { y: { beginAtZero: true } } }
});
var csTrendIncChart = new Chart(document.getElementById('csTrendInc'), {
  type: 'bar',
  data: {
    labels: csTrendDaily.labels,
    datasets: [
      {label: %s, data: csTrendDaily.pass_new, backgroundColor: '#00a65a'},
      {label: %s, data: csTrendDaily.fail_new, backgroundColor: '#dd4b39'},
      {label: %s, data: csTrendDaily.other_new, backgroundColor: '#a0a0a0'}
    ]
  },
  options: { responsive: true, maintainAspectRatio: false, plugins: { legend: { display: true, position: 'bottom' } }, scales: { y: { beginAtZero: true } } }
});
function switchCaseStatTrend(g) {
  var d = (g === 'daily') ? csTrendDaily : csTrendWeekly;
  csTrendCumChart.data.labels = d.labels;
  csTrendCumChart.data.datasets[0].data = d.exec_cum;
  csTrendCumChart.data.datasets[1].data = d.pass_cum;
  csTrendCumChart.data.datasets[2].data = d.fail_cum;
  csTrendCumChart.data.datasets[3].data = d.other_cum;
  csTrendCumChart.update();
  csTrendIncChart.data.labels = d.labels;
  csTrendIncChart.data.datasets[0].data = d.pass_new;
  csTrendIncChart.data.datasets[1].data = d.fail_new;
  csTrendIncChart.data.datasets[2].data = d.other_new;
  csTrendIncChart.update();
  var daily = (g === 'daily');
  document.getElementById('csTrendBtnDaily').style.background = daily ? '#3c8dbc' : '#fff';
  document.getElementById('csTrendBtnDaily').style.color = daily ? '#fff' : '#444';
  document.getElementById('csTrendBtnWeekly').style.background = daily ? '#fff' : '#3c8dbc';
  document.getElementById('csTrendBtnWeekly').style.color = daily ? '#444' : '#fff';
}
`, dailyJSON, weeklyJSON,
		execLabel, passCumLabel, failCumLabel, otherCumLabel,
		passNewLabel, failNewLabel, otherNewLabel)
}

// planChartData 计划 vs 实际进度前端数据，序列化后注入页面 JS
type planChartData struct {
	Labels       []string `json:"labels"`
	IsWorkDay    []bool   `json:"is_work_day"`
	PlannedDaily []int    `json:"planned_daily"`
	ActualDaily  []int    `json:"actual_daily"`
	PlannedCum   []int    `json:"planned_cum"`
	ActualCum    []int    `json:"actual_cum"`
}

// planChartDataFrom 将计划进度点序列转为前端图表数据
func planChartDataFrom(pp biz.CaseStatPlanProgress) planChartData {
	d := planChartData{
		Labels:       make([]string, 0, len(pp.Points)),
		IsWorkDay:    make([]bool, 0, len(pp.Points)),
		PlannedDaily: make([]int, 0, len(pp.Points)),
		ActualDaily:  make([]int, 0, len(pp.Points)),
		PlannedCum:   make([]int, 0, len(pp.Points)),
		ActualCum:    make([]int, 0, len(pp.Points)),
	}
	for _, p := range pp.Points {
		label := p.Date
		if len(label) >= 6 { // 只展示 MM-DD，避免整段日期过长导致 x 轴标签重叠
			label = label[5:]
		}
		d.Labels = append(d.Labels, label)
		d.IsWorkDay = append(d.IsWorkDay, p.IsWorkDay)
		d.PlannedDaily = append(d.PlannedDaily, p.PlannedDaily)
		d.ActualDaily = append(d.ActualDaily, p.ActualDaily)
		d.PlannedCum = append(d.PlannedCum, p.PlannedCum)
		d.ActualCum = append(d.ActualCum, p.ActualCum)
	}
	return d
}

// caseStatPlanBlock 计划 vs 实际进度区块。未启用计划排期（plan 为空）时返回空串，整块不渲染。
func caseStatPlanBlock(csData biz.CaseStatisticsReportData) string {
	pp := csData.PlanProgress
	if !pp.Enabled {
		return ""
	}
	dataJSON, _ := json.Marshal(planChartDataFrom(pp))

	finishDate := pp.PlannedFinishDate
	if finishDate == "" {
		finishDate = biz.T("case_statistics.plan_not_filled")
	}

	// 排期信息条（对齐下方 KPI 四列：计划开始→计划总量、计划结束→预计完成日、计划执行→工作日数）
	dailyText := biz.T("case_statistics.plan_daily_auto")
	if pp.DailyCount > 0 {
		dailyText = fmt.Sprintf("%d %s", pp.DailyCount, biz.T("case_statistics.plan_daily_unit"))
	}
	info := fmt.Sprintf(`<div class="row report-plan-info">
<div class="col-md-3 col-sm-6 col-xs-12"><b>%s：</b>%s</div>
<div class="col-md-3 col-sm-6 col-xs-12"><b>%s：</b>%s</div>
<div class="col-md-3 col-sm-6 col-xs-12"><b>%s：</b>%s</div>
</div>`,
		biz.T("case_statistics.plan_start_date"), pp.StartDate,
		biz.T("case_statistics.plan_end_date"), pp.EndDate,
		biz.T("case_statistics.plan_daily_count"), dailyText)

	kpi := fmt.Sprintf(`<div class="row">%s%s%s%s</div>`,
		reportInfoBox(fmt.Sprintf("%d", pp.Total), biz.T("case_statistics.plan_total"), "fa-clipboard", "aqua"),
		reportInfoBox(finishDate, biz.T("case_statistics.plan_finish_date"), "fa-flag-checkered", "purple"),
		reportInfoBox(fmt.Sprintf("%d", pp.WorkDays), biz.T("case_statistics.plan_work_days"), "fa-calendar", "yellow"),
		reportInfoBox(fmt.Sprintf("%.1f%%", pp.Progress), biz.T("case_statistics.plan_progress"), "fa-tasks", "green"))

	charts := fmt.Sprintf(`<div class="row">
<div class="col-md-6">%s</div>
<div class="col-md-6">%s</div>
</div>
<script>%s</script>`,
		reportCard(biz.T("case_statistics.plan_daily"), "", `<div style="position:relative;height:320px"><canvas id="csPlanDaily"></canvas></div>`),
		reportCard(biz.T("case_statistics.plan_cumulative"), "", `<div style="position:relative;height:320px"><canvas id="csPlanCum"></canvas></div>`),
		caseStatPlanScript(string(dataJSON)))

	return reportCard(biz.T("case_statistics.plan_progress_title"), "", info+kpi+charts)
}

// caseStatPlanScript 生成计划 vs 实际进度前端脚本（Chart.js v3 API）。
// 非工作日：计划量=0、灰色竖带 + 灰色 x 轴标签。计划橙 #f39c12，实际蓝 #3c8dbc。
func caseStatPlanScript(dataJSON string) string {
	dailyPlanLabel, _ := json.Marshal(biz.T("case_statistics.plan_daily_plan"))
	dailyActualLabel, _ := json.Marshal(biz.T("case_statistics.plan_daily_actual"))
	cumPlanLabel, _ := json.Marshal(biz.T("case_statistics.plan_cum_plan"))
	cumActualLabel, _ := json.Marshal(biz.T("case_statistics.plan_cum_actual"))

	return fmt.Sprintf(`
var csPlanData = %s;
var csPlanRest = [];
for (var i = 0; i < csPlanData.is_work_day.length; i++) { if (!csPlanData.is_work_day[i]) csPlanRest.push(i); }
if (!Chart.registry.plugins.get('csPlanRestBand')) {
  Chart.register({
    id: 'csPlanRestBand',
    beforeDatasetsDraw: function(chart) {
      if (!csPlanRest.length) return;
      var x = chart.scales.x, a = chart.chartArea, ctx = chart.ctx;
      if (!x || !a) return;
      var w = x.getPixelForValue(1) - x.getPixelForValue(0);
      ctx.save();
      ctx.fillStyle = 'rgba(0,0,0,0.05)';
      for (var j = 0; j < csPlanRest.length; j++) {
        var px = x.getPixelForValue(csPlanRest[j]);
        ctx.fillRect(px - w / 2, a.top, w, a.bottom - a.top);
      }
      ctx.restore();
    }
  });
}
function csPlanTickColor(c) { return csPlanRest.indexOf(c.index) >= 0 ? '#c2c2c2' : '#555'; }
var csPlanDailyChart = new Chart(document.getElementById('csPlanDaily'), {
  type: 'bar',
  data: {
    labels: csPlanData.labels,
    datasets: [
      {label: %s, data: csPlanData.planned_daily, backgroundColor: '#f39c12', barPercentage: 0.85, categoryPercentage: 0.7},
      {label: %s, data: csPlanData.actual_daily, backgroundColor: '#3c8dbc', barPercentage: 0.85, categoryPercentage: 0.7}
    ]
  },
  options: {
    responsive: true, maintainAspectRatio: false,
    plugins: { legend: { position: 'bottom' } },
    scales: {
      y: { beginAtZero: true, grid: { color: '#f0f0f0' } },
      x: { grid: { display: false }, ticks: { color: csPlanTickColor, maxRotation: 0, maxTicksLimit: 14 } }
    }
  }
});
var csPlanCumChart = new Chart(document.getElementById('csPlanCum'), {
  type: 'line',
  data: {
    labels: csPlanData.labels,
    datasets: [
      {label: %s, data: csPlanData.planned_cum, borderColor: '#f39c12', backgroundColor: '#f39c12', borderWidth: 2, borderDash: [6, 4], pointRadius: 0, tension: 0, fill: false},
      {label: %s, data: csPlanData.actual_cum, borderColor: '#3c8dbc', backgroundColor: '#3c8dbc', borderWidth: 2, pointRadius: 2, pointBackgroundColor: '#3c8dbc', tension: 0.1, fill: false}
    ]
  },
  options: {
    responsive: true, maintainAspectRatio: false,
    interaction: { mode: 'index', intersect: false },
    plugins: { legend: { position: 'bottom' } },
    scales: {
      y: { beginAtZero: true, grid: { color: '#f0f0f0' } },
      x: { grid: { display: false }, ticks: { color: csPlanTickColor, maxRotation: 0, maxTicksLimit: 14 } }
    }
  }
});
`, dataJSON, dailyPlanLabel, dailyActualLabel, cumPlanLabel, cumActualLabel)
}
