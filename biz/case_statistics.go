package biz

import (
	"data4test/models"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v2"
)

// caseStatRow 统计所需的用例字段
type caseStatRow struct {
	Module       string `gorm:"column:module"`
	CaseNumber   string `gorm:"column:case_number"`
	CaseName     string `gorm:"column:case_name"`
	TestResult   string `gorm:"column:test_result"`
	TestTime     string `gorm:"column:test_time"`
	FunDeveloper string `gorm:"column:fun_developer"`
	CaseDesigner string `gorm:"column:case_designer"`
	Priority     string `gorm:"column:priority"`
	CaseExecutor string `gorm:"column:case_executor"`
	ExtInfo      string `gorm:"column:ext_info"`
	Remark       string `gorm:"column:remark"`
}

// ExtEmptyPlaceholder 统计维度中空值的占位显示（扩展字段/优先级/执行者等）
const ExtEmptyPlaceholder = "-"

// GetIntroVersions 获取 test_case 中所有非空引入版（用于统计定义表单多选）
func GetIntroVersions() (versions []string) {
	models.Orm.Table("test_case").
		Where("intro_version IS NOT NULL AND intro_version <> ''").
		Group("intro_version").
		Order("intro_version").
		Pluck("intro_version", &versions)
	return
}

// GetCaseStatisticsName 根据统计定义 id 获取名称（报告列表展示关联统计定义用）
func GetCaseStatisticsName(id int) string {
	var names []string
	models.Orm.Table("case_statistics").Where("id = ?", id).Pluck("name", &names)
	if len(names) > 0 {
		return names[0]
	}
	return ""
}

// CopyCaseStatistics 复制用例统计定义：复制名称/统计定义/计划/引入版/产品线/备注，
// 状态重置为未统计，创建人改为当前用户，时间戳由数据库默认值填充
func CopyCaseStatistics(id, userName string) (err error) {
	var cs CaseStatistics
	models.Orm.Table("case_statistics").Where("id = ?", id).Find(&cs)
	if cs.Id == 0 {
		err = fmt.Errorf(T("case_statistics.not_found"))
		Logger.Error("%s", err)
		return
	}

	newCS := CaseStatistics4Copy{
		Name:          fmt.Sprintf(T("common.copy_suffix"), cs.Name),
		Definition:    cs.Definition,
		Plan:          cs.Plan,
		IntroVersions: cs.IntroVersions,
		Product:       cs.Product,
		Status:        "none",
		Creator:       userName,
		Remark:        cs.Remark,
	}

	err = models.Orm.Table("case_statistics").Create(&newCS).Error
	if err != nil {
		Logger.Error("%s", err)
	}
	return
}

// ParseCaseStatisticsDefinition 解析统计定义 YAML
// 支持格式（ext_info 为保留键，可选；其余顶层键 = 一级菜单名）：
//
//	ext_info:              # 可选：扩展信息中要统计的字段 key
//	  - priority
//	一级菜单A:
//	  二级菜单A1:
//	    - 模块名1
//	    - 模块名2
//	一级菜单B:             # 允许跳过二级，一级直接挂模块
//	  - 模块名3
func ParseCaseStatisticsDefinition(definition string) (CaseStatisticsDefinition, error) {
	var raw yaml.MapSlice
	if err := yaml.Unmarshal([]byte(definition), &raw); err != nil {
		return CaseStatisticsDefinition{}, err
	}
	var def CaseStatisticsDefinition
	for _, item := range raw {
		key := strings.TrimSpace(fmt.Sprintf("%v", item.Key))
		if key == "" {
			continue
		}
		if key == "ext_info" {
			def.ExtInfo = yamlStringList(item.Value)
			continue
		}
		node := CaseStatTreeNode{Name: key}
		switch v := item.Value.(type) {
		case yaml.MapSlice:
			for _, l2 := range v {
				l2Name := strings.TrimSpace(fmt.Sprintf("%v", l2.Key))
				if l2Name == "" {
					continue
				}
				node.Children = append(node.Children, CaseStatTreeNode{
					Name:    l2Name,
					Modules: yamlStringList(l2.Value),
				})
			}
		case []interface{}:
			node.Modules = yamlStringList(v)
		}
		def.Tree = append(def.Tree, node)
	}
	return def, nil
}

// yamlStringList 将 YAML 值转为 []string（非列表/空值返回 nil）
func yamlStringList(v interface{}) []string {
	list, ok := v.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, e := range list {
		if s := strings.TrimSpace(fmt.Sprintf("%v", e)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// ParseCaseStatisticsPlan 解析计划排期配置（case_statistics.plan YAML）
func ParseCaseStatisticsPlan(plan string) (CaseStatisticsPlan, error) {
	var p CaseStatisticsPlan
	if err := yaml.Unmarshal([]byte(plan), &p); err != nil {
		return p, err
	}
	return p, nil
}

// GenerateCaseStatisticsReport 生成用例统计报告（异步调用）
func GenerateCaseStatisticsReport(caseStatId int, userName string) {
	var cs CaseStatistics
	models.Orm.Table("case_statistics").Where("id = ?", caseStatId).Find(&cs)
	if cs.Id == 0 {
		Logger.Error("用例统计定义不存在: %d", caseStatId)
		return
	}

	models.Orm.Table("case_statistics").Where("id = ?", caseStatId).
		UpdateColumn("status", "generating")

	def, err := ParseCaseStatisticsDefinition(cs.Definition)
	if err != nil {
		Logger.Error("解析用例统计定义失败: %s", err)
		models.Orm.Table("case_statistics").Where("id = ?", caseStatId).
			UpdateColumn("status", "failed")
		return
	}

	// 查询用例数据（按引入版/产品线过滤，逗号分隔多选）
	query := models.Orm.Table("test_case").Where("deleted_at IS NULL")
	if versions := splitTrim(cs.IntroVersions); len(versions) > 0 {
		query = query.Where("intro_version IN (?)", versions)
	}
	if products := splitTrim(cs.Product); len(products) > 0 {
		query = query.Where("product IN (?)", products)
	}
	var rows []caseStatRow
	if err := query.Select("module, case_number, case_name, test_result, test_time, fun_developer, case_designer, priority, case_executor, ext_info, remark").
		Find(&rows).Error; err != nil {
		Logger.Error("查询测试用例失败: %s", err)
		models.Orm.Table("case_statistics").Where("id = ?", caseStatId).
			UpdateColumn("status", "failed")
		return
	}

	plan, err := ParseCaseStatisticsPlan(cs.Plan)
	if err != nil {
		Logger.Warning("用例统计计划排期YAML解析失败: %v", err)
	}
	reportData := buildCaseStatisticsReport(def, cs.IntroVersions, rows, plan)
	reportData.Overview.Name = cs.Name
	reportData.Overview.Product = cs.Product

	// 统计时间范围：所选范围内测试用例中最早/最晚的测试时间
	minTestTime, maxTestTime := "", ""
	for _, r := range rows {
		t := strings.TrimSpace(r.TestTime)
		if t == "" {
			continue
		}
		if minTestTime == "" || t < minTestTime {
			minTestTime = t
		}
		if maxTestTime == "" || t > maxTestTime {
			maxTestTime = t
		}
	}

	jsonBytes, err := json.Marshal(reportData)
	if err != nil {
		Logger.Error("序列化用例统计报告失败: %s", err)
		models.Orm.Table("case_statistics").Where("id = ?", caseStatId).
			UpdateColumn("status", "failed")
		return
	}

	// 写入用例统计报告表
	now := time.Now().Format(baseFormat)
	nowStr := time.Now().Format("20060102150405")
	report := CaseStatisticsReport{
		Name:          fmt.Sprintf("%s_%s", cs.Name, nowStr),
		RelatedStatId: cs.Id,
		IntroVersions: cs.IntroVersions,
		Product:       cs.Product,
		StatStartTime: minTestTime,
		StatEndTime:   maxTestTime,
		Status:        "finished",
		Creator:       userName,
		ReportData:    string(jsonBytes),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := models.Orm.Table("case_statistics_report").Create(&report).Error; err != nil {
		Logger.Error("保存用例统计报告失败: %s", err)
		models.Orm.Table("case_statistics").Where("id = ?", caseStatId).
			UpdateColumn("status", "failed")
		return
	}

	models.Orm.Table("case_statistics").Where("id = ?", caseStatId).
		UpdateColumn("status", "finished")
	Logger.Info("用例统计报告生成完成: %s", cs.Name)
}

// buildCaseStatisticsReport 聚合生成统计报告数据
func buildCaseStatisticsReport(def CaseStatisticsDefinition, introVersions string, rows []caseStatRow, plan CaseStatisticsPlan) CaseStatisticsReportData {
	var report CaseStatisticsReportData
	report.Overview.IntroVersions = introVersions

	// 建立 模块名 -> (一级, 二级) 路径映射（树内先出现者优先）
	type path struct{ Level1, Level2 string }
	modulePath := make(map[string]path)
	for _, l1 := range def.Tree {
		for _, m := range l1.Modules {
			if m = strings.TrimSpace(m); m == "" {
				continue
			}
			if _, exists := modulePath[m]; !exists {
				modulePath[m] = path{Level1: l1.Name, Level2: ""}
			}
		}
		for _, l2 := range l1.Children {
			for _, m := range l2.Modules {
				if m = strings.TrimSpace(m); m == "" {
					continue
				}
				if _, exists := modulePath[m]; !exists {
					modulePath[m] = path{Level1: l1.Name, Level2: l2.Name}
				}
			}
		}
	}

	moduleMap := make(map[string]*CaseStatModuleItem)
	resultCount := map[string]int{}
	devCount := map[string]int{}
	designerCount := map[string]int{}
	priorityCount := map[string]int{}
	executorTotal := map[string]int{}
	executorPass := map[string]int{}
	executorFail := map[string]int{}
	executorDeprecated := map[string]int{}
	executorUnmerged := map[string]int{}
	executorUntest := map[string]int{}
	extCount := map[string]map[string]int{}
	var failCases, untestCases []CaseStatCaseDetail
	var matchedRows []caseStatRow
	var totalCases int

	for _, r := range rows {
		module := strings.TrimSpace(r.Module)
		p, ok := modulePath[module]
		if !ok {
			continue // 未关联到统计定义的模块不纳入统计
		}
		matchedRows = append(matchedRows, r)
		key := p.Level1 + "\x00" + p.Level2 + "\x00" + module
		item := moduleMap[key]
		if item == nil {
			item = &CaseStatModuleItem{Level1: p.Level1, Level2: p.Level2, Module: module}
			moduleMap[key] = item
		}

		item.Total++
		totalCases++
		switch r.TestResult {
		case "pass":
			item.Pass++
			resultCount["pass"]++
		case "part":
			item.Part++
			resultCount["part"]++
		case "fail":
			item.Fail++
			resultCount["fail"]++
		case "deprecated":
			item.Deprecated++
			resultCount["deprecated"]++
		case "unmerged":
			item.Unmerged++
			resultCount["unmerged"]++
		default:
			item.Untest++
			resultCount["untest"]++
		}

		dev := strings.TrimSpace(r.FunDeveloper)
		if dev == "" {
			dev = ExtEmptyPlaceholder
		}
		devCount[dev]++

		des := strings.TrimSpace(r.CaseDesigner)
		if des == "" {
			des = ExtEmptyPlaceholder
		}
		designerCount[des]++

		// 优先级计数（空值归入占位符）
		prio := strings.TrimSpace(r.Priority)
		if prio == "" {
			prio = ExtEmptyPlaceholder
		}
		priorityCount[prio]++

		// 用例执行者计数（空值归入占位符，同时用于饼图与人员统计表）
		exec := strings.TrimSpace(r.CaseExecutor)
		if exec == "" {
			exec = ExtEmptyPlaceholder
		}
		executorTotal[exec]++
		switch r.TestResult {
		case "pass":
			executorPass[exec]++
		case "fail":
			executorFail[exec]++
		case "deprecated":
			executorDeprecated[exec]++
		case "unmerged":
			executorUnmerged[exec]++
		}
		if isUntestResult(r.TestResult) {
			executorUntest[exec]++
		}

		for _, k := range def.ExtInfo {
			if k = strings.TrimSpace(k); k == "" {
				continue
			}
			v := GetExtInfoValue(r.ExtInfo, k, "zh-CN")
			if v == "" {
				v = ExtEmptyPlaceholder
			}
			if extCount[k] == nil {
				extCount[k] = map[string]int{}
			}
			extCount[k][v]++
		}

		if r.TestResult == "fail" {
			failCases = append(failCases, CaseStatCaseDetail{
				CaseNumber: r.CaseNumber, CaseName: r.CaseName, Module: module, Remark: r.Remark,
			})
		} else if r.TestResult == "untest" {
			untestCases = append(untestCases, CaseStatCaseDetail{
				CaseNumber: r.CaseNumber, CaseName: r.CaseName, Module: module, Remark: r.Remark,
			})
		}
	}

	// 按 YAML 配置顺序（一级 → 二级 → 模块，从上到下）生成模块统计输出顺序，
	// 不再依赖 rows 在数据库中的返回顺序，保证报告展示与统计定义一致。
	var order []string
	seen := make(map[string]bool)
	appendOrder := func(m string) {
		m = strings.TrimSpace(m)
		if m == "" {
			return
		}
		p := modulePath[m] // 已按“树内先出现者优先”绑定路径，key 与 moduleMap 保持一致
		key := p.Level1 + "\x00" + p.Level2 + "\x00" + m
		if seen[key] {
			return
		}
		seen[key] = true
		if moduleMap[key] != nil { // 仅输出有匹配用例的模块
			order = append(order, key)
		}
	}
	for _, l1 := range def.Tree {
		for _, m := range l1.Modules {
			appendOrder(m)
		}
		for _, l2 := range l1.Children {
			for _, m := range l2.Modules {
				appendOrder(m)
			}
		}
	}

	for _, key := range order {
		if item := moduleMap[key]; item != nil {
			if item.Total > 0 {
				item.PassRate = float64(item.Pass) / float64(item.Total) * 100
				item.ExecRate = float64(item.Total-item.Untest) / float64(item.Total) * 100
			}
			report.ModuleStats = append(report.ModuleStats, *item)
		}
	}

	report.Overview.ModuleCount = len(report.ModuleStats)
	report.Overview.TotalCases = totalCases
	report.Overview.Pass = resultCount["pass"]
	report.Overview.Fail = resultCount["fail"]
	report.Overview.Untest = resultCount["untest"]
	report.Overview.Part = resultCount["part"]
	report.Overview.Deprecated = resultCount["deprecated"]
	report.Overview.Unmerged = resultCount["unmerged"]
	if report.Overview.TotalCases > 0 {
		report.Overview.PassRate = float64(report.Overview.Pass) / float64(report.Overview.TotalCases) * 100
		report.Overview.ExecRate = float64(report.Overview.TotalCases-report.Overview.Untest) / float64(report.Overview.TotalCases) * 100
	}

	for _, r := range []string{"pass", "fail", "deprecated", "unmerged"} {
		report.ResultDistribution = append(report.ResultDistribution, CountItem{Name: r, Count: resultCount[r]})
	}
	report.ByFunDeveloper = sortCountMap(devCount)
	report.ByCaseDesigner = sortCountMap(designerCount)
	report.ByPriority = sortCountMap(priorityCount)
	report.ByCaseExecutor = sortCountMap(executorTotal)

	// 用例执行者统计（含已执行/未执行/执行率），按总用例数降序
	executorNames := make([]string, 0, len(executorTotal))
	for name := range executorTotal {
		executorNames = append(executorNames, name)
	}
	sort.Slice(executorNames, func(i, j int) bool {
		// 空值占位符始终排在最后
		if executorNames[i] == ExtEmptyPlaceholder {
			return false
		}
		if executorNames[j] == ExtEmptyPlaceholder {
			return true
		}
		if executorTotal[executorNames[i]] != executorTotal[executorNames[j]] {
			return executorTotal[executorNames[i]] > executorTotal[executorNames[j]]
		}
		return executorNames[i] < executorNames[j]
	})
	for _, name := range executorNames {
		total := executorTotal[name]
		untest := executorUntest[name]
		item := CaseStatExecutorItem{
			Name:       name,
			Total:      total,
			Executed:   total - untest,
			Pass:       executorPass[name],
			Fail:       executorFail[name],
			Deprecated: executorDeprecated[name],
			Unmerged:   executorUnmerged[name],
			Untest:     untest,
		}
		if total > 0 {
			item.ExecRate = float64(total-untest) / float64(total) * 100
		}
		report.ExecutorStats = append(report.ExecutorStats, item)
	}

	// 按定义中 ext_info 的顺序输出扩展信息（保序），跳过无数据的字段
	for _, k := range def.ExtInfo {
		if k = strings.TrimSpace(k); k == "" {
			continue
		}
		m, ok := extCount[k]
		if !ok {
			continue
		}
		report.ExtInfoStats = append(report.ExtInfoStats, CaseStatExtInfoItem{
			Key:   k,
			Items: sortCountMap(m),
		})
	}

	report.FailCases = failCases
	report.UntestCases = untestCases
	report.TrendDaily, report.TrendWeekly = buildCaseStatisticsTrend(matchedRows)
	report.PlanProgress = buildCaseStatPlanProgress(plan, matchedRows, totalCases)
	return report
}

// caseStatTrendClass 趋势归类：pass/fail/other；空或 untest（未执行）返回空串。
func caseStatTrendClass(result string) string {
	switch result {
	case "pass":
		return "pass"
	case "fail":
		return "fail"
	case "part", "deprecated", "unmerged":
		return "other"
	}
	return ""
}

// trendBucket 单个时间桶的新增计数
type trendBucket struct {
	pass, fail, other int
}

// buildCaseStatisticsTrend 构建测试执行趋势（按日/按周两套桶）。
// 纯快照口径：每个用例只取最新 test_result + test_time；未执行（空或 untest）不参与。
// 空 test_time 或无法解析的时间直接跳过。
func buildCaseStatisticsTrend(rows []caseStatRow) (daily, weekly []CaseStatTrendPoint) {
	dayMap := map[string]*trendBucket{}
	weekMap := map[string]*trendBucket{}
	for _, r := range rows {
		cls := caseStatTrendClass(r.TestResult)
		if cls == "" {
			continue
		}
		t := strings.TrimSpace(r.TestTime)
		if len(t) < len("2006-01-02") {
			continue
		}
		tt, err := time.Parse(baseFormat, t)
		if err != nil {
			continue
		}
		day := t[:10]
		week := tt.AddDate(0, 0, -((int(tt.Weekday())+6)%7)).Format("2006-01-02")

		db := dayMap[day]
		if db == nil {
			db = &trendBucket{}
			dayMap[day] = db
		}
		wb := weekMap[week]
		if wb == nil {
			wb = &trendBucket{}
			weekMap[week] = wb
		}
		switch cls {
		case "pass":
			db.pass++
			wb.pass++
		case "fail":
			db.fail++
			wb.fail++
		case "other":
			db.other++
			wb.other++
		}
	}
	daily = trendCumulate(dayMap)
	weekly = trendCumulate(weekMap)
	return
}

// trendCumulate 将分桶计数按桶名（YYYY-MM-DD）升序做前缀累计
func trendCumulate(m map[string]*trendBucket) []CaseStatTrendPoint {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var passCum, failCum, otherCum int
	out := make([]CaseStatTrendPoint, 0, len(keys))
	for _, k := range keys {
		b := m[k]
		passCum += b.pass
		failCum += b.fail
		otherCum += b.other
		out = append(out, CaseStatTrendPoint{
			Label:    k,
			ExecCum:  passCum + failCum + otherCum,
			PassCum:  passCum,
			FailCum:  failCum,
			OtherCum: otherCum,
			PassNew:  b.pass,
			FailNew:  b.fail,
			OtherNew: b.other,
		})
	}
	return out
}

// isUntestResult 判断结果是否属于未执行（非 pass/part/fail/deprecated/unmerged 均视为未执行）
func isUntestResult(result string) bool {
	switch result {
	case "pass", "part", "fail", "deprecated", "unmerged":
		return false
	}
	return true
}

// sortCountMap 将计数 map 转为按数量降序的 CountItem 列表
func sortCountMap(m map[string]int) []CountItem {
	items := make([]CountItem, 0, len(m))
	for k, v := range m {
		items = append(items, CountItem{Name: k, Count: v})
	}
	sort.Slice(items, func(i, j int) bool {
		// 空值占位符始终排在最后
		if items[i].Name == ExtEmptyPlaceholder {
			return false
		}
		if items[j].Name == ExtEmptyPlaceholder {
			return true
		}
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		return items[i].Name < items[j].Name
	})
	return items
}

// splitTrim 拆分逗号分隔字符串并去空
func splitTrim(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// stringSet 将 []string 转为 map 用于 O(1) 命中判断
func stringSet(list []string) map[string]bool {
	set := make(map[string]bool, len(list))
	for _, s := range list {
		if s = strings.TrimSpace(s); s != "" {
			set[s] = true
		}
	}
	return set
}

// caseStatPlanIsWorkDay 判定某日期是否工作日（优先级：workdays > holidays > rest_mode）
func caseStatPlanIsWorkDay(d time.Time, restMode string, holidays, workdays map[string]bool) bool {
	dateStr := d.Format("2006-01-02")
	if workdays[dateStr] {
		return true // 补班/加班日
	}
	if holidays[dateStr] {
		return false // 节假日
	}
	switch restMode {
	case "none":
		return true
	case "sun": // 单休，休周日
		return d.Weekday() != time.Sunday
	case "sat": // 单休，休周六
		return d.Weekday() != time.Saturday
	default: // weekend / 未识别：双休，去周六日
		return d.Weekday() != time.Saturday && d.Weekday() != time.Sunday
	}
}

// normalizeCaseStatDate 将日期归一化为 YYYY-MM-DD，兼容未补零的月/日写法（如 2027-1-5）。
// 空串或无法解析的日期返回 error。
func normalizeCaseStatDate(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("日期为空")
	}
	for _, layout := range []string{"2006-01-02", "2006-1-2"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("无法按 YYYY-MM-DD 解析")
}

// normalizeCaseStatDates 将日期列表归一化为 YYYY-MM-DD，非法项记录告警后跳过。
func normalizeCaseStatDates(dates []string) []string {
	out := make([]string, 0, len(dates))
	for _, d := range dates {
		n, err := normalizeCaseStatDate(d)
		if err != nil {
			Logger.Warning("用例统计计划排期节假日/补班日非法: %q(%v)，已忽略", d, err)
			continue
		}
		out = append(out, n)
	}
	return out
}

// buildCaseStatPlanProgress 构建计划 vs 实际进度（plan 为空/非法 → Enabled=false）
func buildCaseStatPlanProgress(plan CaseStatisticsPlan, rows []caseStatRow, totalCases int) CaseStatPlanProgress {
	progress := CaseStatPlanProgress{
		StartDate:  plan.StartDate,
		EndDate:    plan.EndDate,
		DailyCount: plan.DailyCount,
		RestMode:   plan.RestMode,
		Total:      totalCases,
	}

	// 未填写任何排期日期 → 静默不启用（非错误）
	if strings.TrimSpace(plan.StartDate) == "" && strings.TrimSpace(plan.EndDate) == "" {
		return progress
	}

	startStr, err1 := normalizeCaseStatDate(plan.StartDate)
	endStr, err2 := normalizeCaseStatDate(plan.EndDate)
	if err1 != nil || err2 != nil {
		Logger.Warning("用例统计计划排期日期非法: start_date=%q(%v), end_date=%q(%v)，应为 YYYY-MM-DD",
			plan.StartDate, err1, plan.EndDate, err2)
		return progress
	}
	progress.StartDate = startStr
	progress.EndDate = endStr

	start, _ := time.Parse("2006-01-02", startStr)
	end, _ := time.Parse("2006-01-02", endStr)
	if start.After(end) {
		Logger.Warning("用例统计计划排期开始日期晚于结束日期: start_date=%s, end_date=%s", startStr, endStr)
		return progress
	}
	if totalCases == 0 {
		return progress // 无用例 → 未启用
	}

	holidays := stringSet(normalizeCaseStatDates(plan.Holidays))
	workdays := stringSet(normalizeCaseStatDates(plan.Workdays))

	// 工作日数与每日步长
	workDays := 0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if caseStatPlanIsWorkDay(d, plan.RestMode, holidays, workdays) {
			workDays++
		}
	}
	if workDays == 0 {
		return progress // 无工作日 → 未启用
	}
	daily := plan.DailyCount
	if daily <= 0 {
		daily = (totalCases + workDays - 1) / workDays // ceil(总量/工作日)
	}

	// 实际每日执行量 + 已完成(已执行)用例数
	// 早于计划开始日已执行的用例单独累计为 preStart，稍后并入首个工作日，
	// 避免其 test_time 日期落在 [start,end] 窗口之外而被漏计。
	actualDaily := map[string]int{}
	executed := 0
	preStart := 0
	for _, r := range rows {
		if isUntestResult(r.TestResult) {
			continue
		}
		executed++
		t := strings.TrimSpace(r.TestTime)
		if len(t) < len("2006-01-02") {
			continue
		}
		date := t[:10]
		if date < startStr {
			preStart++
		} else {
			actualDaily[date]++
		}
	}

	// 逐日累计
	progress.Enabled = true
	progress.WorkDays = workDays
	var planCum, actCum int
	preStartAdded := false
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		dateStr := d.Format("2006-01-02")
		work := caseStatPlanIsWorkDay(d, plan.RestMode, holidays, workdays)
		pd, ad := 0, 0
		if work {
			pd = daily
			planCum += pd
			if planCum > totalCases {
				planCum = totalCases
			}
			if progress.PlannedFinishDate == "" && planCum >= totalCases {
				progress.PlannedFinishDate = dateStr
			}
		}
		// 实际：每天（含休息日）累计当天执行量；提前执行量并入首个工作日
		ad = actualDaily[dateStr]
		if work && !preStartAdded {
			ad += preStart
			preStartAdded = true
		}
		actCum += ad
		if actCum > totalCases {
			actCum = totalCases
		}
		progress.Points = append(progress.Points, CaseStatPlanPoint{
			Date:         dateStr,
			IsWorkDay:    work,
			PlannedDaily: pd,
			ActualDaily:  ad,
			PlannedCum:   planCum,
			ActualCum:    actCum,
		})
	}
	if totalCases > 0 {
		progress.Progress = float64(executed) / float64(totalCases) * 100
	}
	return progress
}
