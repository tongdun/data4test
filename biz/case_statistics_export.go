package biz

import (
	"archive/zip"
	"data4test/models"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/360EntSecGroup-Skylar/excelize"
)

// ExportCaseStatistics2Excel 将选中统计定义覆盖的全量用例按模块导出：一个模块一个 xlsx，最终打包为单个 zip。
// 列结构复用现有导出模板（buildTestCaseXlsx）；数据过滤应用各定义自身的 intro_versions / product。
func ExportCaseStatistics2Excel(idStr, templateName, lang, screenshotMode, imageNameMode, excelType, dirLevel, host string) (fileName string, err error) {
	ids := parseIds(idStr)
	if len(ids) == 0 {
		return "", E("common.btn_select_first")
	}

	template, err := GetTestCaseExportTemplateByName(templateName)
	if err != nil {
		return
	}

	var css []CaseStatistics
	models.Orm.Table("case_statistics").Where("id IN (?)", ids).Find(&css)
	if len(css) == 0 {
		return "", E("case_statistics.not_found")
	}

	// module → rows：跨定义去重合并（按 case_number 去重），order 记录模块首次出现顺序（树序）
	// modulePath 记录模块归属的一级/二级菜单（跨定义取先出现者优先），供目录层级导出使用
	moduleRows := make(map[string][]TestCaseExportRow)
	moduleSeen := make(map[string]map[string]bool)
	modulePath := make(map[string]caseStatModulePath)
	var order []string

	for _, cs := range css {
		def, perr := ParseCaseStatisticsDefinition(cs.Definition)
		if perr != nil {
			Logger.Error("导出统计定义 %d 解析失败: %v", cs.Id, perr)
			continue
		}
		versions := splitTrim(cs.IntroVersions)
		products := splitTrim(cs.Product)

		// 按树序遍历叶子模块：登记归属路径（首次出现优先）+ 查询用例（同模块跨定义仍按各定义过滤并合并去重）
		handleModule := func(m, l1, l2 string) {
			m = strings.TrimSpace(m)
			if m == "" {
				return
			}
			if _, ok := moduleSeen[m]; !ok {
				moduleSeen[m] = make(map[string]bool)
				modulePath[m] = caseStatModulePath{Level1: strings.TrimSpace(l1), Level2: strings.TrimSpace(l2)}
				order = append(order, m)
			}
			q := models.Orm.Table("test_case").Where("deleted_at IS NULL AND module = ?", m)
			if len(versions) > 0 {
				q = q.Where("intro_version IN (?)", versions)
			}
			if len(products) > 0 {
				q = q.Where("product IN (?)", products)
			}
			var rows []TestCaseExportRow
			if qerr := q.Order("id asc").Find(&rows).Error; qerr != nil {
				Logger.Error("导出模块 %s 用例失败: %v", m, qerr)
				return
			}
			for _, r := range rows {
				key := strings.TrimSpace(r.CaseNumber)
				if key == "" {
					// 空编号按整行追加（无法去重），避免误丢弃
					moduleRows[m] = append(moduleRows[m], r)
					continue
				}
				if moduleSeen[m][key] {
					continue
				}
				moduleSeen[m][key] = true
				moduleRows[m] = append(moduleRows[m], r)
			}
		}

		for _, l1 := range def.Tree {
			for _, m := range l1.Modules {
				handleModule(m, l1.Name, "")
			}
			for _, l2 := range l1.Children {
				for _, m := range l2.Modules {
					handleModule(m, l1.Name, l2.Name)
				}
			}
		}
	}

	if len(order) == 0 {
		return "", E("case_statistics.no_module")
	}

	curTime := time.Now().Format("20060102150405")
	entries := make(map[string]string) // zip 条目名 → 本地绝对路径
	tempXlsx := make([]string, 0, len(order))
	moduleExec := make(map[string]int)   // 模块已执行数
	moduleUntest := make(map[string]int) // 模块未执行数
	moduleImg := make(map[string]int)    // 模块截图文件数（仅 path/embed 模式）

	for i, m := range order {
		rows := moduleRows[m]
		if len(rows) == 0 {
			continue
		}
		// 汇总口径：已执行=非未执行（pass/part/fail/deprecated/unmerged），未执行=其余（untest/空）
		exec, untest := 0, 0
		for _, r := range rows {
			if isUntestResult(r.TestResult) {
				untest++
			} else {
				exec++
			}
		}
		moduleExec[m] = exec
		moduleUntest[m] = untest
		if screenshotMode != "" {
			img := 0
			for _, r := range rows {
				img += countScreenshotFiles(r.TestProcess)
			}
			moduleImg[m] = img
		}
		displayName := m
		if lang != "" && lang != "zh-CN" {
			if v := GetCaseCountLocalized(m, lang); v != "" {
				displayName = v
			}
		}
		// 目录前缀按「目录层级」档位与模块归属的一级/二级菜单计算（xlsx 与图片共用）
		dirPrefix := computeCaseStatDirPrefix(modulePath[m], dirLevel, lang)
		entryName := dirPrefix + sanitizeDirName(displayName) + ".xlsx"
		// 不同模块清洗后重名时追加序号，避免 zip 内条目覆盖
		if _, exists := entries[entryName]; exists {
			entryName = fmt.Sprintf("%s%s_%d.xlsx", dirPrefix, sanitizeDirName(displayName), i+1)
		}

		tempBase := fmt.Sprintf("case_stat_export_%s_%d", curTime, i+1)
		xlsxPath, images, embedImgs, berr := buildTestCaseXlsx(template, rows, tempBase, lang, screenshotMode, imageNameMode, excelType, host)
		if berr != nil {
			return "", berr
		}
		if screenshotMode == "embed" && excelType == "wps" {
			if ierr := injectWpsCellImages(xlsxPath, embedImgs); ierr != nil {
				Logger.Error("inject wps cell images failed: %s", ierr)
				return "", ierr
			}
		}

		entries[entryName] = xlsxPath
		tempXlsx = append(tempXlsx, xlsxPath)

		// path 模式：把该模块重命名后的截图一并打入 zip（非 path 模式 images 为空）；
		// 图片条目名已含模块子目录，再拼目录前缀使其跟随层级
		for _, img := range images {
			img.entryName = dirPrefix + img.entryName
			if _, statErr := os.Stat(img.absPath); statErr == nil {
				entries[img.entryName] = img.absPath
			}
		}
	}

	// 生成汇总表（一级/二级/三级三张表，从上到下），失败仅降级不阻断导出
	l1Rows, l2Rows, l3Rows := buildCaseStatisticsSummaryTables(css, moduleRows, moduleExec, moduleUntest, moduleImg, lang)
	if len(l1Rows)+len(l2Rows)+len(l3Rows) > 0 {
		summaryBase := fmt.Sprintf("case_stat_summary_%s", curTime)
		if summaryPath, serr := buildCaseStatisticsSummaryXlsx(l1Rows, l2Rows, l3Rows, lang, screenshotMode != "", summaryBase); serr != nil {
			Logger.Error("生成汇总表失败: %v", serr)
		} else {
			summaryEntry := sanitizeDirName(TForLang("case_statistics.summary_sheet", lang)) + ".xlsx"
			if _, exists := entries[summaryEntry]; exists {
				summaryEntry = sanitizeDirName(TForLang("case_statistics.summary_sheet", lang)) + "_" + curTime + ".xlsx"
			}
			entries[summaryEntry] = summaryPath
			tempXlsx = append(tempXlsx, summaryPath)
		}
	}

	fileName = fmt.Sprintf("case_statistics_%s.zip", curTime)
	if err = zipMultipleFiles(fileName, entries); err != nil {
		return "", err
	}
	for _, p := range tempXlsx {
		_ = os.Remove(p)
	}
	return fileName, nil
}

// caseStatModulePath 模块在统计定义树中的归属路径（一级/二级菜单名）
type caseStatModulePath struct {
	Level1 string
	Level2 string
}

// computeCaseStatDirPrefix 根据「目录层级」档位与模块归属路径计算 zip 内目录前缀（含结尾 /）。
// flat=平铺无前缀；level1=一级/；level2=二级/；level12=一级/二级/（缺级则只保留存在的层级）。
func computeCaseStatDirPrefix(p caseStatModulePath, dirLevel, lang string) string {
	l1 := GetCaseCountLocalized(p.Level1, lang)
	l2 := GetCaseCountLocalized(p.Level2, lang)
	switch dirLevel {
	case "level1":
		if l1 == "" {
			return ""
		}
		return sanitizeDirName(l1) + "/"
	case "level2":
		if l2 == "" {
			return ""
		}
		return sanitizeDirName(l2) + "/"
	case "level12":
		prefix := ""
		if l1 != "" {
			prefix += sanitizeDirName(l1) + "/"
		}
		if l2 != "" {
			prefix += sanitizeDirName(l2) + "/"
		}
		return prefix
	default: // flat
		return ""
	}
}

// zipMultipleFiles 将多文件按指定条目名打包为 zip，存到 CaseFilePath/<fileName>。
// entries: zip 条目名(相对路径) → 本地绝对路径；同名条目取先出现者，条目名排序保证输出确定性。
func zipMultipleFiles(fileName string, entries map[string]string) (err error) {
	filePath := fmt.Sprintf("%s/%s", CaseFilePath, fileName)
	fz, err := os.Create(filePath)
	if err != nil {
		Logger.Error("%s", err)
		return
	}
	defer fz.Close()
	zw := zip.NewWriter(fz)

	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		src := entries[name]
		fr, e := os.Open(src)
		if e != nil {
			Logger.Error("open %s failed: %v", src, e)
			continue
		}
		w, e := zw.Create(name)
		if e != nil {
			fr.Close()
			return e
		}
		_, e = io.Copy(w, fr)
		fr.Close()
		if e != nil {
			return e
		}
	}

	if err = zw.Close(); err != nil {
		Logger.Error("%s", err)
		return
	}
	if err = fz.Close(); err != nil {
		Logger.Error("%s", err)
		return
	}
	return
}

// caseStatSummaryRow 汇总表一行（一级/二级/三级统计通用）
type caseStatSummaryRow struct {
	Level1     string // 一级菜单名
	Level2     string // 二级菜单名（二/三级表使用）
	Module     string // 三级模块名（仅三级表使用）
	CaseCount  int
	Executed   int
	Untested   int
	ImageCount int
}

// caseStatAgg 按菜单层级聚合的计数
type caseStatAgg struct {
	caseCount  int
	executed   int
	untested   int
	imageCount int
}

// buildCaseStatisticsSummaryTables 按统计定义树形顺序聚合出三张表：
// 一级菜单统计、二级菜单统计、三级菜单（模块）统计；跨勾选定义按勾选顺序，模块按首次出现去重。
func buildCaseStatisticsSummaryTables(css []CaseStatistics, moduleRows map[string][]TestCaseExportRow, moduleExec, moduleUntest, moduleImg map[string]int, lang string) (l1Rows, l2Rows, l3Rows []caseStatSummaryRow) {
	seen := make(map[string]bool) // 模块级去重（首次出现）
	l1Agg := make(map[string]*caseStatAgg)
	l2Agg := make(map[string]*caseStatAgg)
	var l1Order, l2Order []string // l2Order 存 "l1\x00l2"

	addAgg := func(agg map[string]*caseStatAgg, order *[]string, key string, cc, exec, untest, img int) {
		if _, ok := agg[key]; !ok {
			agg[key] = &caseStatAgg{}
			*order = append(*order, key)
		}
		a := agg[key]
		a.caseCount += cc
		a.executed += exec
		a.untested += untest
		a.imageCount += img
	}

	for _, cs := range css {
		def, err := ParseCaseStatisticsDefinition(cs.Definition)
		if err != nil {
			continue
		}
		for _, l1 := range def.Tree {
			l1Name := GetCaseCountLocalized(strings.TrimSpace(l1.Name), lang)
			// 直接挂在一级下的模块（无二级）
			for _, m := range l1.Modules {
				m = strings.TrimSpace(m)
				if m == "" || seen[m] {
					continue
				}
				rs := moduleRows[m]
				if len(rs) == 0 {
					continue
				}
				seen[m] = true
				cc, exec, untest, img := len(rs), moduleExec[m], moduleUntest[m], moduleImg[m]
				l3Rows = append(l3Rows, caseStatSummaryRow{Level1: l1Name, Module: GetCaseCountLocalized(m, lang), CaseCount: cc, Executed: exec, Untested: untest, ImageCount: img})
				addAgg(l1Agg, &l1Order, l1Name, cc, exec, untest, img)
			}
			// 二级菜单及其下模块
			for _, l2 := range l1.Children {
				l2Name := GetCaseCountLocalized(strings.TrimSpace(l2.Name), lang)
				for _, m := range l2.Modules {
					m = strings.TrimSpace(m)
					if m == "" || seen[m] {
						continue
					}
					rs := moduleRows[m]
					if len(rs) == 0 {
						continue
					}
					seen[m] = true
					cc, exec, untest, img := len(rs), moduleExec[m], moduleUntest[m], moduleImg[m]
					l3Rows = append(l3Rows, caseStatSummaryRow{Level1: l1Name, Level2: l2Name, Module: GetCaseCountLocalized(m, lang), CaseCount: cc, Executed: exec, Untested: untest, ImageCount: img})
					addAgg(l2Agg, &l2Order, l1Name+"\x00"+l2Name, cc, exec, untest, img)
					addAgg(l1Agg, &l1Order, l1Name, cc, exec, untest, img)
				}
			}
		}
	}

	for _, name := range l1Order {
		a := l1Agg[name]
		l1Rows = append(l1Rows, caseStatSummaryRow{Level1: name, CaseCount: a.caseCount, Executed: a.executed, Untested: a.untested, ImageCount: a.imageCount})
	}
	for _, key := range l2Order {
		parts := strings.SplitN(key, "\x00", 2)
		a := l2Agg[key]
		l2Rows = append(l2Rows, caseStatSummaryRow{Level1: parts[0], Level2: parts[1], CaseCount: a.caseCount, Executed: a.executed, Untested: a.untested, ImageCount: a.imageCount})
	}
	return
}

// buildCaseStatisticsSummaryXlsx 生成「汇总」xlsx：从上到下依次为
// 按一级菜单统计、按二级菜单统计、按三级菜单统计三张表，每张表末尾一行合计。
// includeImages 为 true（导出截图 path/embed）时各表追加「图片数」列。
func buildCaseStatisticsSummaryXlsx(l1Rows, l2Rows, l3Rows []caseStatSummaryRow, lang string, includeImages bool, baseName string) (xlsxPath string, err error) {
	xlsxFile := excelize.NewFile()
	sheet := "Sheet1"

	titleStyle, _ := xlsxFile.NewStyle(`{"font":{"bold":true,"size":12}}`)
	headerStyle, _ := xlsxFile.NewStyle(`{"fill":{"type":"pattern","color":["#4472C4"],"pattern":1},"font":{"bold":true,"color":"#FFFFFF"},"alignment":{"horizontal":"center","vertical":"center"}}`)
	boldStyle, _ := xlsxFile.NewStyle(`{"font":{"bold":true}}`)

	totalLabel := TForLang("case_statistics.summary_total", lang)

	// 计数列头
	countHeaders := []string{
		TForLang("case_statistics.summary_case_count", lang),
		TForLang("case_statistics.executed", lang),
		TForLang("case_statistics.not_executed", lang),
	}
	if includeImages {
		countHeaders = append(countHeaders, TForLang("case_statistics.summary_image_count", lang))
	}

	// rowValues 把一行按菜单层级数（1/2/3）展开为单元格值
	rowValues := func(r caseStatSummaryRow, levels int) []interface{} {
		var vals []interface{}
		switch levels {
		case 1:
			vals = []interface{}{r.Level1}
		case 2:
			vals = []interface{}{r.Level1, r.Level2}
		default:
			vals = []interface{}{r.Level1, r.Level2, r.Module}
		}
		vals = append(vals, r.CaseCount, r.Executed, r.Untested)
		if includeImages {
			vals = append(vals, r.ImageCount)
		}
		return vals
	}

	// totalValues 计算一张表的合计行（首列填「合计」，其余菜单列留空）
	totalValues := func(rows []caseStatSummaryRow, levels int) []interface{} {
		var tc, te, tu, ti int
		for _, r := range rows {
			tc += r.CaseCount
			te += r.Executed
			tu += r.Untested
			ti += r.ImageCount
		}
		vals := []interface{}{totalLabel}
		for i := 1; i < levels; i++ {
			vals = append(vals, "")
		}
		vals = append(vals, tc, te, tu)
		if includeImages {
			vals = append(vals, ti)
		}
		return vals
	}

	curRow := 1
	// writeTable 写一张表：标题行 + 表头行 + 数据行 + 合计行；curRow 记录当前空闲行号
	writeTable := func(title string, headers []string, rows []caseStatSummaryRow, levels int) {
		if curRow > 1 {
			curRow++ // 与上一张表之间空一行
		}
		// 标题（跨表宽合并）
		xlsxFile.SetCellValue(sheet, "A"+fmt.Sprintf("%d", curRow), title)
		if n := len(headers); n > 1 {
			xlsxFile.MergeCell(sheet, "A"+fmt.Sprintf("%d", curRow), columnName(n-1)+fmt.Sprintf("%d", curRow))
		}
		xlsxFile.SetCellStyle(sheet, "A"+fmt.Sprintf("%d", curRow), columnName(len(headers)-1)+fmt.Sprintf("%d", curRow), titleStyle)
		curRow++
		// 表头
		for c, h := range headers {
			xlsxFile.SetCellValue(sheet, columnName(c)+fmt.Sprintf("%d", curRow), h)
		}
		xlsxFile.SetCellStyle(sheet, "A"+fmt.Sprintf("%d", curRow), columnName(len(headers)-1)+fmt.Sprintf("%d", curRow), headerStyle)
		curRow++
		// 数据行
		for _, r := range rows {
			for c, v := range rowValues(r, levels) {
				xlsxFile.SetCellValue(sheet, columnName(c)+fmt.Sprintf("%d", curRow), v)
			}
			curRow++
		}
		// 合计行
		if len(rows) > 0 {
			for c, v := range totalValues(rows, levels) {
				xlsxFile.SetCellValue(sheet, columnName(c)+fmt.Sprintf("%d", curRow), v)
			}
			xlsxFile.SetCellStyle(sheet, "A"+fmt.Sprintf("%d", curRow), columnName(len(headers)-1)+fmt.Sprintf("%d", curRow), boldStyle)
			curRow++
		}
	}

	// 表1：按一级菜单统计
	h1 := append([]string{TForLang("case_statistics.level1", lang)}, countHeaders...)
	writeTable(TForLang("case_statistics.summary_by_level1", lang), h1, l1Rows, 1)
	// 表2：按二级菜单统计
	h2 := append([]string{TForLang("case_statistics.level1", lang), TForLang("case_statistics.level2", lang)}, countHeaders...)
	writeTable(TForLang("case_statistics.summary_by_level2", lang), h2, l2Rows, 2)
	// 表3：按三级菜单统计
	h3 := append([]string{TForLang("case_statistics.level1", lang), TForLang("case_statistics.level2", lang), TForLang("case_statistics.summary_module", lang)}, countHeaders...)
	writeTable(TForLang("case_statistics.summary_by_level3", lang), h3, l3Rows, 3)

	xlsxPath = fmt.Sprintf("%s/%s.xlsx", CaseFilePath, baseName)
	if err = xlsxFile.SaveAs(xlsxPath); err != nil {
		Logger.Error("%s", err)
		return
	}
	return
}
