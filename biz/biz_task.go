package biz

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"data4test/models"
	"encoding/json"
	"fmt"
	"html"
	"github.com/pkg/errors"
	"github.com/robfig/cron/v3"
	uuid "github.com/satori/go.uuid"
	"gopkg.in/yaml.v2"
	yamlv3 "gopkg.in/yaml.v3"
	"io"
	"io/ioutil"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"
)

var CronHandle = NewCrontab()

// LastImportId 最近一次导入检查的 ID，供确认导入弹窗预填
var LastImportId string

func Init() {
	InitMenuI18n()
	ServiceRestart()
	ResetRunningOrchestrations()
	ReloadCaseI18n()
}

func ServiceRestart() {
	ids := GetRunningTask()
	_ = RunTask(ids, "init", "系统")
}

// NewCrontab new crontab
func NewCrontab() *Crontab {
	return &Crontab{
		inner: cron.New(),
		ids:   make(map[string]cron.EntryID),
	}
}

func (r *RunSchecdule) Run() {
	OneTask(r.Id, r.UserName)
	CronHandle.UpdateTime(r.Id)
}

func (c *Crontab) UpdateTime(id string) (err error) {
	var dbSchedule DbSchedule
	if value, ok := c.ids[id]; ok {
		lastTime, nextTime := c.GetRunTime(value)
		models.Orm.Table("schedule").Where("id = ?", id).Find(&dbSchedule)
		if len(dbSchedule.TaskName) == 0 {
			err = fmt.Errorf(T("error.scene_not_found"), id)
			Logger.Error("%s", err)
			return
		}

		if !lastTime.IsZero() {
			dbSchedule.LastAt = lastTime.Format("2006-01-02 15:04:05")
		}

		if !nextTime.IsZero() {
			dbSchedule.NextAt = nextTime.Format("2006-01-02 15:04:05")
		}

		err = models.Orm.Table("schedule").Where("id = ?", id).Update(&dbSchedule).Error
		if err != nil {
			Logger.Error("%s", err)
		}
	}
	return
}

func (c *Crontab) GetRunTime(id cron.EntryID) (lastTime, nextTime time.Time) {
	lastTime = c.inner.Entry(id).Prev
	nextTime = c.inner.Entry(id).Next
	return
}

// IDs ...
func (c *Crontab) IDs() map[string]cron.EntryID {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	validIDs := make([]string, 0, len(c.ids))
	invalidIDs := make([]string, 0)
	for sid, eid := range c.ids {
		if e := c.inner.Entry(eid); e.ID != eid {
			invalidIDs = append(invalidIDs, sid)
			continue
		}
		validIDs = append(validIDs, sid)
	}
	for _, id := range invalidIDs {
		delete(c.ids, id)
	}

	return c.ids
}

// Start start the crontab engine
func (c *Crontab) Start() {
	c.inner.Start()
}

// Stop stop the crontab engine
func (c *Crontab) Stop() {
	c.inner.Stop()
}

// DelByID remove one crontab task
func (c *Crontab) DelByID(id string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	eid, ok := c.ids[id]
	if !ok {
		return
	}
	c.inner.Remove(eid)
	delete(c.ids, id)
}

// AddByID add one crontab task
// id is unique
// spec is the crontab expression
func (c *Crontab) AddByID(id string, spec string, cmd cron.Job) (err error) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if _, ok := c.ids[id]; ok {
		err = errors.Errorf("crontab id exists")
		return
	}
	eid, err := c.inner.AddJob(spec, cmd)
	if err != nil {
		return
	}
	c.ids[id] = eid
	return
}

// AddByFunc add function as crontab task
func (c *Crontab) AddByFunc(id string, spec string, f func()) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if _, ok := c.ids[id]; ok {
		return errors.Errorf("crontab id exists")
	}
	eid, err := c.inner.AddFunc(spec, f)
	if err != nil {
		return err
	}
	c.ids[id] = eid
	return nil
}

// IsExists check the crontab task whether existed with job id
func (c *Crontab) IsExists(jid string) bool {
	_, exist := c.ids[jid]
	return exist
}

func OneTask(id, userName string) (err error) {
	var dbSchedule DbSchedule
	models.Orm.Table("schedule").Where("id = ?", id).Find(&dbSchedule)
	if len(dbSchedule.TaskName) == 0 {
		return
	}

	var productTaskInfo DbProduct
	if len(dbSchedule.ProductList) > 0 {
		productTaskList, errTmp := GetProductInfo(dbSchedule.ProductList)
		if errTmp != nil {
			Logger.Error("%s", errTmp)
			return
		}
		productTaskInfo = productTaskList[0]
	}

	var err1 error
	dataList, _ := dbSchedule.GetDataIds()
	sceneList, _, _ := dbSchedule.GetSceneIds()
	if dbSchedule.TaskType == "data" {
		for _, dataId := range dataList {
			err1 = RunSceneDataOnce(userName, dataId, dbSchedule.ProductList, "task", "")
			if err1 != nil {
				err = err1
				Logger.Error("%s", err)
				return
			}
		}
	} else if dbSchedule.TaskType == "scene" {
		for _, sceneId := range sceneList {
			playbookInfo, productList, errTmp := GetPlRunInfo("task", sceneId)
			if errTmp != nil {
				err = errTmp
				Logger.Error("%s", errTmp)
				break
			}
			playbook := playbookInfo.GetPlaybook("task")
			productSceneInfo := productList[0]
			if len(dbSchedule.ProductList) == 0 {
				_, _, err1 = playbook.RunPlaybook(userName, playbookInfo.Id, "start", "task", productSceneInfo, "")
			} else {
				_, _, err1 = playbook.RunPlaybook(userName, playbookInfo.Id, "start", "task", productTaskInfo, "")
			}

			if err1 != nil {
				err = err1
				Logger.Error("%s", err)
				break
			}
		}
	}

	return
}

func GetRunningTask() (ids string) {
	var idList []string
	status := "running"
	models.Orm.Table("schedule").Where("task_status = ?", status).Pluck("id", &idList)
	if len(idList) == 0 {
		return
	} else {
		for _, item := range idList {
			if len(ids) == 0 {
				ids = item
			} else {
				ids = ids + "," + item
			}
		}
	}
	return
}

func GetTaskCron(id, mode string) (cronStr string, dbSchedule DbSchedule, err error) {
	curTime := fmt.Sprintf(time.Unix(time.Now().Unix(), 0).Format("2006-01-02 15:04:05"))
	idInt, _ := strconv.Atoi(id)
	models.Orm.Table("schedule").Where("id = ?", idInt).Find(&dbSchedule)
	if len(dbSchedule.TaskName) == 0 {
		err = errors.Errorf(T("error.task_info_not_found"), dbSchedule.TaskName)
		return
	}

	if mode != "init" {
		if dbSchedule.TaskStatus == "running" {
			err = fmt.Errorf(T("error.task_already_running"))
			return
		}
	}

	switch dbSchedule.TaskMode {
	case "cron":
		cronStr = dbSchedule.Crontab
	case "once":
		cronStr = "once"
		dbSchedule.LastAt = curTime
	case "day":
		cronStr = fmt.Sprintf("0 %s * * *", dbSchedule.Time4day)
	case "week":
		cronStr = fmt.Sprintf("0 %s * * %s", dbSchedule.Time4week, dbSchedule.Week)
	}
	dbSchedule.TaskStatus = "running"
	return
}

func (s DbSchedule) GetDataIds() (ids []string, err error) {
	//dataList := GetListFromHtml(s.DataList)
	dataList := strings.Split(s.DataList, ",")

	for _, dataItem := range dataList {
		var dbSceneData DbSceneData
		if len(dataItem) == 0 {
			continue
		}
		models.Orm.Table("scene_data").Where("file_name = ?", dataItem).Find(&dbSceneData)

		if len(dbSceneData.Name) == 0 {
			err1 := errors.Errorf(T("error.data_name_not_found"), dataItem)
			err = err1
			Logger.Error("%s", err)
			return
		}
		ids = append(ids, dbSceneData.Id)
	}
	return
}

func (s DbSchedule) GetSceneIds() (ids []string, sceneTypes []int, err error) {
	sceneList := strings.Split(s.SceneList, ",")
	for _, pName := range sceneList {
		var dbP DbScene
		models.Orm.Table("playbook").Where("name = ?", pName).Find(&dbP)
		if len(dbP.Name) > 0 {
			ids = append(ids, dbP.Id)
			sceneTypes = append(sceneTypes, dbP.SceneType)
		}
	}

	return
}

func (s DbSchedule) UpdateTaskStatus(status string) (err error) {
	s.TaskStatus = status
	if status == "running" {
		curTime := time.Now().Format("2006-01-02 15:04:05")
		s.LastAt = curTime
	}

	err = models.Orm.Table("schedule").Where("id = ?", s.Id).Update(&s).Error
	if err != nil {
		Logger.Error("%s", err)
	}

	return
}

func StopTask(ids string) (err error) {
	idList := strings.Split(ids, ",")
	for _, id := range idList {
		if len(id) == 0 {
			continue
		}
		var dbSchedule DbSchedule
		models.Orm.Table("schedule").Where("id = ?", id).Find(&dbSchedule)
		if dbSchedule.TaskMode != "once" {
			CronHandle.DelByID(id)
		}
		dbSchedule.UpdateTaskStatus("stopped")
		Logger.Info(T("info.task_paused"), dbSchedule.TaskName)
	}
	return
}

var authFailurePattern = regexp.MustCompile(`(?i)(返回码|status code)\s*[:：]?\s*401`)

// isAuthFailureError 判断执行错误是否为 401 鉴权失败，不依赖当前请求语种
func isAuthFailureError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	if strings.Contains(msg, T("error.auth_fail_prefix")) {
		return true
	}
	return authFailurePattern.MatchString(msg)
}

// firstProduct 取产品列表中的第一个产品（data 链路按单产品执行）
func firstProduct(productList string) string {
	for _, p := range strings.Split(productList, ",") {
		p = strings.TrimSpace(p)
		if len(p) > 0 {
			return p
		}
	}
	return ""
}

// RunOnceTask 立即执行任务（兼容包装）
func RunOnceTask(id, userName string) (err error) {
	_, err = RunTaskOnce(id, userName, TaskRunOptions{UpdateTaskStatus: true})
	return
}

// RunTaskOnce 立即执行任务，支持外部指定 runTag、产品覆盖、是否改写任务状态
func RunTaskOnce(id, userName string, opts TaskRunOptions) (result TaskRunResult, err error) {
	var taskDb DbSchedule
	models.Orm.Table("schedule").Where("id = ?", id).Find(&taskDb)
	if len(taskDb.TaskName) == 0 {
		err = errors.Errorf(T("error.task_info_not_found"), taskDb.TaskName)
		return
	}

	// 编排级产品覆盖任务自身产品（data 链路只支持单产品，取第一个）
	effectiveProduct := taskDb.ProductList
	if len(strings.TrimSpace(opts.ProductOverride)) > 0 {
		effectiveProduct = opts.ProductOverride
	}
	execProduct := effectiveProduct
	if opts.StrictExecution && taskDb.TaskType == "data" {
		execProduct = firstProduct(effectiveProduct)
	}
	// 执行与报告使用有效产品；不直接改 taskDb.ProductList，避免 UpdateTaskStatus 时把覆盖值写回任务配置
	reportTask := taskDb
	reportTask.ProductList = execProduct

	var itemIDs []string
	var totalExpected int
	var dependencyErr error
	if opts.StrictExecution {
		itemIDs, totalExpected, dependencyErr = resolveTaskRunItems(taskDb)
	} else {
		// 存量行为：缺失依赖只截断执行项，空列表视为空跑
		switch taskDb.TaskType {
		case "data":
			itemIDs, _ = taskDb.GetDataIds()
			totalExpected = len(itemIDs)
		case "scene":
			itemIDs, _, _ = taskDb.GetSceneIds()
			totalExpected = len(itemIDs)
		}
	}
	startTime, parseErr := time.Parse("2006-01-02 15:04:05", taskDb.LastAt)
	if parseErr != nil || len(opts.RunTag) > 0 {
		// 编排调用时以当前时间为本轮起点，避免沿用任务上次执行时间导致耗时异常
		startTime = time.Now()
	}

	taskTag := opts.RunTag
	if len(taskTag) == 0 {
		taskTag = fmt.Sprintf("%s_%s", id, startTime.Format("20060102150405"))
	}
	// 创建执行历史

	historyId, reportErr := CreateDashboardRecord(taskTag, userName, reportTask)
	if reportErr != nil {
		Logger.Error("创建执行历史失败: %s", reportErr)
		if opts.StrictExecution {
			err = reportErr
			return
		}
	}
	err = nil

	successCount := 0
	failCount := 0
	executedCount := 0

	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("task execution panic: %v", recovered)
			failCount++
		}
		if opts.UpdateTaskStatus {
			taskDb.TaskStatus = "finished"
			if updateErr := models.Orm.Table("schedule").Where("id = ?", taskDb.Id).Update(&taskDb).Error; updateErr != nil {
				Logger.Error("%s", updateErr)
			}
		}
		result = TaskRunResult{
			TaskTag:         taskTag,
			DashboardId:     historyId,
			Total:           totalExpected,
			SuccessCount:    successCount,
			FailCount:       failCount,
			StartAt:         startTime.Format(baseFormat),
			EndAt:           time.Now().Format(baseFormat),
			DurationSeconds: int(time.Since(startTime).Seconds()),
			Err:             err,
		}
		if err == nil {
			result.Status = "success"
		} else {
			result.Status = "fail"
			result.AuthFailed = isAuthFailureError(err)
		}
		endTime := time.Now()
		durationSeconds := int(endTime.Sub(startTime).Seconds())
		if opts.SyncReport {
			GenerateTaskReport(reportTask, historyId, taskTag, userName,
				totalExpected, successCount, failCount, durationSeconds, startTime.Format(baseFormat), endTime.Format(baseFormat))
		} else {
			// 异步生成任务报告
			go GenerateTaskReport(reportTask, historyId, taskTag, userName,
				totalExpected, successCount, failCount, durationSeconds, startTime.Format(baseFormat), endTime.Format(baseFormat))
		}

	}()

	if dependencyErr != nil {
		err = combineRunErrors(err, dependencyErr)
		return
	}

	switch taskDb.TaskType {
	case "data":
		for _, dataId := range itemIDs {
			err1 := RepeatRunDataFile(userName, dataId, execProduct, "task", taskTag)
			executedCount++
			if err1 != nil {
				failCount++
				err = err1
				Logger.Error("%v", err)
				break // 数据执行完后，后续数据不再执行
			} else {
				successCount++
			}
		}
	case "scene":
		for index, sceneId := range itemIDs {
			var err1 error
			err1 = RunPlaybookFromMgmt(sceneId, "start", execProduct, "task", userName, taskTag)
			executedCount++
			if err1 != nil {
				failCount++
				if err != nil {
					err = fmt.Errorf("%v; %v", err, err1)
				} else {
					err = err1
				}
				if index == 0 && isAuthFailureError(err) {
					Logger.Error(T("error.auth_fail_stop"), sceneId)
					break
				}
			} else {
				successCount++
			}
		}
	}

	return
}

func RunTask(ids, mode, userName string) (err error) {
	idList := strings.Split(ids, ",")
	for _, id := range idList {
		if len(id) == 0 {
			continue
		}

		cronStr, retSchedule, err1 := GetTaskCron(id, mode)
		if err1 != nil {
			err = err1
			Logger.Error("%s", err)
			continue
		}
		// 更新运行中任务的状态和时间
		err1 = models.Orm.Table("schedule").Where("id = ?", retSchedule.Id).Update(&retSchedule).Error
		if err1 != nil {
			err = err1
			Logger.Error("%s", err)
			return
		}

		if cronStr == "once" {
			Logger.Info(T("info.add_once_task"), retSchedule.TaskName)
			go func(id string) {
				defer func() { // 如果遇到panic， 不影响主程序的运行
					if e := recover(); e != nil {
						Logger.Error("panic: %v", e)
						Logger.Error("stack: %v", string(debug.Stack()))
					}
				}()
				RunOnceTask(id, userName)
			}(id)
		} else {
			task := &RunSchecdule{id, userName}
			isExist := CronHandle.IsExists(id)
			if isExist {
				err1 := errors.Errorf(T("error.task_already_added"), retSchedule.TaskName)
				err = err1
				Logger.Warning("%s", err)
			} else {
				Logger.Info(T("info.add_schedule_task"), retSchedule.TaskName)
				err1 := CronHandle.AddByID(id, cronStr, task)
				if err1 != nil {
					err = errors.Errorf(T("error.add_task_failed"), retSchedule.TaskName, err1)
					Logger.Error("%s", err)
				}
			}
		}
	}

	CronHandle.Start()
	return
}

func CopySchedule(id, userName string) (err error) {
	var dbSchedule DbSchedule
	models.Orm.Table("schedule").Where("id = ?", id).Find(&dbSchedule)
	if len(dbSchedule.TaskName) == 0 {
		err = fmt.Errorf(T("error.data_not_found"), id)
		Logger.Error("%s", err)
		return
	}

	var schedule Schedule4Copy
	schedule.TaskName = fmt.Sprintf("%s_%s", dbSchedule.TaskName, T("task.copy_suffix"))
	schedule.TaskType = dbSchedule.TaskType
	schedule.SceneList = dbSchedule.SceneList
	schedule.DataList = dbSchedule.DataList
	schedule.Crontab = dbSchedule.Crontab
	schedule.Week = dbSchedule.Week
	schedule.Time4day = dbSchedule.Time4day
	schedule.Time4week = dbSchedule.Time4week
	schedule.Threading = dbSchedule.Threading
	schedule.Remark = dbSchedule.Remark
	schedule.TaskMode = dbSchedule.TaskMode
	schedule.TaskStatus = "not_started"
	schedule.UserName = userName
	schedule.DataNumber = dbSchedule.DataNumber
	schedule.SceneNumber = dbSchedule.SceneNumber
	schedule.ProductList = dbSchedule.ProductList

	err = models.Orm.Table("schedule").Create(schedule).Error
	if err != nil {
		Logger.Error("%s", err)
	}
	return
}

func ExportSchedule(id, userName string) (fileName string, err error) {
	return exportSchedule(id, userName, nil, false)
}

func exportSchedule(id, userName string, extraProducts []string, allowMissingEnvironment bool) (fileName string, err error) {
	// 首次导出时下载目录可能尚不存在，先创建，避免后续 SQL 文件静默写入失败
	if err = os.MkdirAll(DownloadBasePath, 0755); err != nil {
		return
	}

	sqlRule1 := T("sql.gen_rule")
	sqlRule2 := T("sql.rule1")
	sqlRule3 := T("sql.rule2")

	curTime := time.Now().Format("20060102150405")
	fileName = fmt.Sprintf("%s_%s.sql", T("file.data_sql_prefix"), curTime)

	filePath := fmt.Sprintf("%s/%s", DownloadBasePath, fileName)

	_ = WriteDataInCommonFile(filePath, sqlRule1)
	_ = WriteDataInCommonFile(filePath, sqlRule2)
	_ = WriteDataInCommonFile(filePath, sqlRule3)
	_ = WriteDataInCommonFile(filePath, "")

	_ = WriteDataInCommonFile(filePath, T("sql.select_db"))
	_ = WriteDataInCommonFile(filePath, "use data4test;")
	_ = WriteDataInCommonFile(filePath, "set names utf8;")
	_ = WriteDataInCommonFile(filePath, "")

	dataMapFromTask, playbookMap, productMap, err := GetTaskSQL(userName, id, filePath)
	if err != nil {
		return
	}

	for _, product := range extraProducts {
		productMap[product] = true
	}
	productName, appMapFromProduct, err := GetProductSQL(filePath, productMap)
	if err != nil && !allowMissingEnvironment {
		return
	}
	err = nil

	dataMap := make(map[string]bool)
	if len(playbookMap) > 0 {
		dataMap, err = GetPlaybookSQL(userName, productName, filePath, playbookMap)
		if err != nil {
			return
		}
	}
	for k, _ := range dataMapFromTask {
		if _, ok := dataMap[k]; !ok {
			dataMap[k] = true
		}
	}

	assertMap, sysParameterMap, appMap, fileNameImportMap, err := GetDataSQL(userName, filePath, dataMap, productMap)
	if err != nil {
		return
	}

	// CLI 数据包只导出数据真正用到的 App（scene_data.app），先保留纯数据 App 集合
	dataAppMap := make(map[string]bool)
	for k, _ := range appMap {
		dataAppMap[k] = true
	}

	for k, _ := range appMapFromProduct {
		if _, ok := appMap[k]; !ok {
			appMap[k] = true
		}
	}

	err = GetAppSQL(filePath, appMap)
	if err != nil && !allowMissingEnvironment {
		return
	}
	err = nil

	err = GetAssertTemplateSQL(filePath, assertMap)
	if err != nil {
		return
	}

	err = GetSysParameterSQL(filePath, sysParameterMap)
	if err != nil {
		return
	}

	importFileName := fmt.Sprintf("%s_%s.tgz", T("file.import_file_prefix"), curTime)
	importFilePath := fmt.Sprintf("%s/%s", DownloadBasePath, importFileName)
	isExist, err := GetImportFilePackage(importFilePath, fileNameImportMap)
	if isExist {
		fileName = fmt.Sprintf("%s,%s", fileName, importFileName)
	}

	exportDataFilePackageName := fmt.Sprintf("%s_%s.tgz", T("file.data_file_package_prefix"), curTime)
	exportDataFileAsPackagePath := fmt.Sprintf("%s/%s", DownloadBasePath, exportDataFilePackageName)
	isExist, err = ExportDataFilePackage(exportDataFileAsPackagePath, id, productName, dataMap, playbookMap, assertMap, sysParameterMap, dataAppMap, fileNameImportMap) // 导出数据文件包（App 仅取数据用到的）
	if isExist {
		fileName = fmt.Sprintf("%s,%s", fileName, exportDataFilePackageName)
	}

	return
}

func GetAppSQL(filePath string, appMap map[string]bool) (err error) {
	appSQLDesc := T("sql.app_config")
	var appNames []string
	for k, _ := range appMap {
		if len(k) == 0 {
			continue
		}
		appNames = append(appNames, k)
	}

	var appList []EnvConfig
	models.Orm.Table("env_config").Where("app in (?)", appNames).Find(&appList)
	if len(appList) == 0 {
		err = fmt.Errorf(T("error.app_config_not_found"), appList)
		Logger.Error("%s", err)
		return
	}

	var appValueStr, appNameDesc string
	for index, item := range appList {
		if strings.Contains(item.Remark, "'") {
			item.Remark = strings.Replace(item.Remark, "'", "\\'", -1)
		}
		if index == 0 {
			appValueStr = fmt.Sprintf("('%s','%s','%s','%s','%s','%s','%s','%s','%s')", item.App, item.Ip, item.Protocol, item.Prepath, item.Threading, item.Auth, item.Testmode, item.SwaggerPath, item.Remark)
			appNameDesc = fmt.Sprintf(T("sql.export_app_desc"), item.App)
		} else {
			appValueStr = fmt.Sprintf("%s, ('%s','%s','%s','%s','%s','%s','%s','%s','%s')", appValueStr, item.App, item.Ip, item.Protocol, item.Prepath, item.Threading, item.Auth, item.Testmode, item.SwaggerPath, item.Remark)
			appNameDesc = fmt.Sprintf("%s / %s", appNameDesc, item.App)
		}
	}

	appSQL := fmt.Sprintf("INSERT IGNORE INTO `env_config`(app, ip, protocol, prepath, threading, auth, testmode, swagger_path, remark) VALUES %s;", appValueStr)
	_ = WriteDataInCommonFile(filePath, appSQLDesc)
	_ = WriteDataInCommonFile(filePath, appNameDesc)
	_ = WriteDataInCommonFile(filePath, appSQL)
	_ = WriteDataInCommonFile(filePath, "")

	return
}

func GetProductSQL(filePath string, productMap map[string]bool) (productName string, appMap map[string]bool, err error) {
	productSQLDesc := T("sql.product_config")
	var productNameList []string
	for k, _ := range productMap {
		if len(k) == 0 {
			continue
		}
		productNameList = append(productNameList, k)
	}

	var productList []DbProduct
	models.Orm.Table("product").Where("product in (?)", productNameList).Find(&productList)
	if len(productList) == 0 {
		err = fmt.Errorf(T("error.env_not_found"), productNameList)
		Logger.Error("%s", err)
		return
	}

	var productValueStr, productNameDesc string
	var appNameList []string
	for index, item := range productList {
		if strings.Contains(item.Remark, "'") {
			item.Remark = strings.Replace(item.Remark, "'", "\\'", -1)
		}
		if index == 0 {
			productName = item.Product.Name
			productValueStr = fmt.Sprintf("('%s','%s','%s','%s',%d,'%s','%s','%s',%d,'%s','%s','%s')", item.Product.Name, item.Ip, item.Protocol, item.Threading, item.ThreadNumber, item.Auth, item.Testmode, item.Apps, item.EnvType, item.PrivateAppPrefix, item.PrivateParameter, item.Remark)
			appNameList = strings.Split(item.Apps, ",")
			productNameDesc = fmt.Sprintf(T("sql.export_product_desc"), item.Name)
		} else {
			productValueStr = fmt.Sprintf("%s, ('%s','%s','%s','%s',%d,'%s','%s','%s',%d,'%s','%s','%s')", productValueStr, item.Product.Name, item.Ip, item.Protocol, item.Threading, item.ThreadNumber, item.Auth, item.Testmode, item.Apps, item.EnvType, item.PrivateParameter, item.PrivateParameter, item.Remark)
			appTmp := strings.Split(item.Apps, ",")
			appNameList = append(appNameList, appTmp...)
			productNameDesc = fmt.Sprintf("%s / %s", productNameDesc, item.Name)
		}
	}

	appMap = make(map[string]bool)
	for _, item := range appNameList {
		if _, ok := appMap[item]; !ok {
			appMap[item] = true
		}
	}

	productSQL := fmt.Sprintf("INSERT IGNORE INTO `product`(product, ip, protocol, threading, thread_number, auth,testmode, apps, env_type, private_app_prefix, private_parameter, remark) VALUES %s;", productValueStr)

	_ = WriteDataInCommonFile(filePath, productSQLDesc)
	_ = WriteDataInCommonFile(filePath, productNameDesc)
	_ = WriteDataInCommonFile(filePath, productSQL)
	_ = WriteDataInCommonFile(filePath, "")

	return
}

func GetTaskSQL(userName, taskId, filePath string) (dataMap, playbookMap, productMap map[string]bool, err error) {
	taskSQLDesc := T("sql.task_info")
	var taskList []DbSchedule
	ids := strings.Split(taskId, ",")
	models.Orm.Table("schedule").Where("id in (?)", ids).Find(&taskList)
	if len(taskList) == 0 {
		err = fmt.Errorf(T("warning.data_define_not_found"), taskId)
		Logger.Error("%s", err)
		return
	}

	var productNames []string
	var taskValueStr, taskNameDesc string
	for index, item := range taskList {
		if strings.Contains(item.Remark, "'") {
			item.Remark = strings.Replace(item.Remark, "'", "\\'", -1)
		}
		if index == 0 {
			taskValueStr = fmt.Sprintf("('%s','%s','%s','%s','%s','%s','%s','%s','%s','%s','%s','%s','%s','%s')", item.TaskName, item.TaskMode, item.Threading, item.TaskType, item.DataNumber, item.DataList, item.SceneNumber, item.SceneList, item.ProductList, item.Time4week, item.Time4day, item.Week, item.Remark, userName)
			productNames = strings.Split(item.ProductList, ",")
			taskNameDesc = fmt.Sprintf(T("sql.export_task_desc"), item.TaskName)
		} else {
			taskValueStr = fmt.Sprintf("%s, ('%s','%s','%s','%s','%s','%s','%s','%s','%s','%s','%s','%s','%s','%s')", taskValueStr, item.TaskName, item.TaskMode, item.Threading, item.TaskType, item.DataNumber, item.DataList, item.SceneNumber, item.SceneList, item.ProductList, item.Time4week, item.Time4day, item.Week, item.Remark, userName)
			productTmp := strings.Split(item.ProductList, ",")
			productNames = append(productNames, productTmp...)
			taskNameDesc = fmt.Sprintf("%s / %s", taskNameDesc, item.TaskName)
		}
	}

	productMap = make(map[string]bool)
	for _, item := range productNames {
		if _, ok := productMap[item]; !ok {
			productMap[item] = true
		}
	}

	playbookMap = make(map[string]bool)
	dataMap = make(map[string]bool)
	for _, item := range taskList {
		if item.TaskType == "data" {
			dataTmp := strings.Split(item.DataList, ",")
			for _, item := range dataTmp {
				if _, ok := dataMap[item]; !ok {
					dataMap[item] = true
				}
			}
		} else if item.TaskType == "scene" {
			playbookTmp := strings.Split(item.SceneList, ",")
			for _, item := range playbookTmp {
				if _, ok := playbookMap[item]; !ok {
					playbookMap[item] = true
				}
			}
		}
	}

	taskSQL := fmt.Sprintf("REPLACE INTO `schedule`(task_name, task_mode, threading, task_type, data_number, data_list, scene_number, scene_list, product_list, time4week, time4day, week, remark, user_name) VALUES %s;", taskValueStr)
	_ = WriteDataInCommonFile(filePath, taskSQLDesc)
	_ = WriteDataInCommonFile(filePath, taskNameDesc)
	_ = WriteDataInCommonFile(filePath, taskSQL)
	_ = WriteDataInCommonFile(filePath, "")

	return
}

func GetPlaybookSQL(userName, productName, filePath string, playbookMap map[string]bool) (dataMap map[string]bool, err error) {
	playbookSQLDesc := T("sql.scene_info")
	var playbookNameList []string
	var playbookValueStr string
	for k, _ := range playbookMap {
		playbookNameList = append(playbookNameList, k)
	}

	var playbookList []DbScene
	models.Orm.Table("playbook").Where("name in (?)", playbookNameList).Find(&playbookList)
	if len(playbookList) == 0 {
		err = fmt.Errorf(T("error.scene_playbook_not_found"), playbookNameList)
		Logger.Error("%s", err)
		return
	}

	dataMap = make(map[string]bool)
	for index, item := range playbookList {
		if strings.Contains(item.Remark, "'") {
			item.Remark = strings.Replace(item.Remark, "'", "\\'", -1)
		}
		if index == 0 {
			playbookValueStr = fmt.Sprintf("('%s','%s','%s',%d,%d,'%s','%s','%s')", item.Name, item.DataNumber, item.DataFileList, item.SceneType, item.RunTime, item.Remark, userName, productName)
		} else {
			playbookValueStr = fmt.Sprintf("%s, ('%s','%s','%s',%d,%d,'%s','%s','%s')", playbookValueStr, item.Name, item.DataNumber, item.DataFileList, item.SceneType, item.RunTime, item.Remark, userName, productName)
		}

		dataTmp := strings.Split(item.DataFileList, ",")
		for _, dataItem := range dataTmp {
			if _, ok := dataMap[dataItem]; !ok {
				dataMap[dataItem] = true
			}
		}
	}

	playbookNoDesc := fmt.Sprintf(T("sql.export_scene_count"), len(playbookList))

	playbookSQL := fmt.Sprintf("REPLACE INTO `playbook`(name, data_number, data_file_list, scene_type, run_time, remark, user_name, product) VALUES %s;", playbookValueStr)
	_ = WriteDataInCommonFile(filePath, playbookSQLDesc)
	_ = WriteDataInCommonFile(filePath, playbookNoDesc)
	_ = WriteDataInCommonFile(filePath, playbookSQL)
	_ = WriteDataInCommonFile(filePath, "")

	return
}

// builtinSysParams 引擎按固定名读取的保留系统参数（非数据文件 {name} 占位符），
// 导出任务包/SQL 时无条件并入，保证离线执行环境完整：
//
//	fileName          multipart/form-data 文件字段名列表（run_http.go IsValueInSysParameter）
//	scriptRunEngine   脚本执行引擎映射（data_run.go GetValueFromMapDef）
//	Sex / Bool / YorN mock 取值生成器（mock_server.go）
//	MockTemplateFile  mock 模板文件列表（GetDataSQL 亦按 /mock/file/ 条件收集其文件名）
var builtinSysParams = []string{"fileName", "scriptRunEngine", "Sex", "Bool", "YorN", "MockTemplateFile"}

func GetDataSQL(userName, filePath string, dataMap, productMap map[string]bool) (assertMap, sysParameterMap, appMap, fileNameImportMap map[string]bool, err error) {
	dataSQLDesc := T("sql.data_info")
	var dataNameList []string
	var dataValueStr string
	for k, _ := range dataMap {
		dataNameList = append(dataNameList, k)
	}

	var dataList []DbSceneData
	models.Orm.Table("scene_data").Where("file_name in (?)", dataNameList).Find(&dataList)
	if len(dataList) == 0 {
		err = fmt.Errorf(T("error.data_not_found"), dataNameList)
		Logger.Error("%s", err)
		return
	}

	var appNames []string
	var apiNum int
	models.Orm.Table("scene_data").Where("file_name in (?)", dataNameList).Group("api_id").Count(&apiNum)

	models.Orm.Table("scene_data").Where("file_name in (?)", dataNameList).Group("app").Select("app").Pluck("app", &appNames)

	if len(appNames) == 0 {
		err = fmt.Errorf(T("error.app_info_not_found"), dataNameList)
		Logger.Error("%s", err)
		return
	}

	appMap = make(map[string]bool)
	for _, value := range appNames {
		appMap[value] = true
	}

	fileNameDef := GetValuesFromSysParameter("default", "fileName")

	assertMap = make(map[string]bool)
	sysParameterMap = make(map[string]bool)
	fileNameImportMap = make(map[string]bool)

	// 引擎按固定名读取的保留系统参数，无条件并入导出（不在数据文件中以 {name} 形式出现，扫描不到）。
	for _, name := range builtinSysParams {
		sysParameterMap[name] = true
	}

	// 私有参数（product.private_parameter 的 key）与系统参数（sys_parameter 表）在运行时
	// 优先级都高于断言模板，导出时据此把 assert 段里的 {xxx} 正确归类，避免误判为断言模板。
	privateParamSet := make(map[string]bool)
	{
		var productNames []string
		for name := range productMap {
			if len(name) > 0 {
				productNames = append(productNames, name)
			}
		}
		if len(productNames) > 0 {
			var productList []DbProduct
			models.Orm.Table("product").Where("product in (?)", productNames).Find(&productList)
			for _, p := range productList {
				for k := range p.GetPrivateParameter() {
					privateParamSet[k] = true
				}
			}
		}
	}
	sysParamSet := make(map[string]bool)
	{
		var sysNames []string
		models.Orm.Table("sys_parameter").Pluck("name", &sysNames)
		for _, n := range sysNames {
			sysParamSet[n] = true
		}
	}

	var isGetMockFile bool
	for index, item := range dataList {
		// 历史数据修正
		if strings.Contains(item.Content, "<pre><code>") {
			item.Content = strings.Replace(item.Content, "<pre><code>", "", -1)
			item.Content = strings.Replace(item.Content, "</code></pre>", "", -1)
		}

		if strings.Contains(item.Content, "multipart/form-data") {
			var df DataFile
			fileSuffix := GetStrSuffix(item.FileName)
			switch fileSuffix {
			case ".json":
				err = json.Unmarshal([]byte(item.Content), &df)
			case ".yaml", ".yml":
				err = yaml.Unmarshal([]byte(item.Content), &df)
			default:
				continue // 如果是脚本类型，则直接跳过
			}

			if err != nil {
				Logger.Debug("fileName: %s", item.FileName)
				Logger.Error("%s", err)
				continue
			}

			for _, value := range fileNameDef {
				if _, ok := df.Single.Body[value]; ok {
					fileNameImport := Interface2Str(df.Single.Body[value])
					if strings.Contains(fileNameImport, "{") { // 如果名单名是占位符，则跳过
						continue
					}
					fileNameImportMap[fileNameImport] = true
				}
				if _, ok := df.Multi.Body[value]; ok {
					for _, subV := range df.Multi.Body[value] {
						fileNameImport := Interface2Str(subV)
						if strings.Contains(fileNameImport, "{") { // 如果名单名是占位符，则跳过
							continue
						}
						fileNameImportMap[fileNameImport] = true
					}
				}
			}

		}

		if strings.Contains(item.Content, "/mock/file/") && !isGetMockFile {
			isGetMockFile = true
			sysParameterMap["MockTemplateFile"] = true
			values := GetValuesFromSysParameter("", "MockTemplateFile")
			for _, v := range values {
				fileNameImportMap[v] = true
			}
		}

		// 断言里有正则匹配的转义字符，需要再次转义
		if strings.Contains(item.Content, `\`) {
			item.Content = strings.Replace(item.Content, `\`, `\\`, -1)
		}

		// 导出的SQL用单引号，内容中的单引号需要单独转义
		if strings.Contains(item.Content, "'") {
			item.Content = strings.Replace(item.Content, "'", "\\'", -1)
		}
		if strings.Contains(item.Remark, "'") {
			item.Remark = strings.Replace(item.Remark, "'", "\\'", -1)
		}
		if index == 0 {
			dataValueStr = fmt.Sprintf("('%s','%s','%s','%s',%d,'%s',%d,'%s','%s')", item.Name, item.ApiId, item.App, item.FileName, item.FileType, item.Content, item.RunTime, item.Remark, userName)
		} else {
			dataValueStr = fmt.Sprintf("%s, ('%s','%s','%s','%s',%d,'%s',%d,'%s','%s')", dataValueStr, item.Name, item.ApiId, item.App, item.FileName, item.FileType, item.Content, item.RunTime, item.Remark, userName)
		}

		indexStr, _, _, _ := GetStrByIndex(item.Content, "assert:", "output: {}")
		if len(indexStr) > 0 {
			assertVars, _ := GetInStrDef(indexStr)
			for name := range assertVars {
				if privateParamSet[name] {
					continue // 私有参数：已随 product 行（private_parameter）一并导出
				}
				if sysParamSet[name] {
					sysParameterMap[name] = true // 系统参数：归入系统参数导出
					continue
				}
				assertMap[name] = true
			}
		}

		indexStr, _, _, _ = GetStrByIndex(item.Content, "env:", "action:")
		if len(indexStr) > 0 {
			systemParameterVars, _ := GetInStrDef(indexStr)
			for item, _ := range systemParameterVars {
				if _, ok := sysParameterMap[item]; !ok {
					sysParameterMap[item] = true
				}
			}
		}
	}

	dataNoDesc := fmt.Sprintf(T("sql.export_data_count"), len(dataList), apiNum)

	dataSQL := fmt.Sprintf("REPLACE INTO `scene_data`(name, api_id, app, file_name, file_type, content, run_time, remark, user_name) VALUES %s;", dataValueStr)
	_ = WriteDataInCommonFile(filePath, dataSQLDesc)
	_ = WriteDataInCommonFile(filePath, dataNoDesc)
	_ = WriteDataInCommonFile(filePath, dataSQL)
	_ = WriteDataInCommonFile(filePath, "")

	return
}

func GetAssertTemplateSQL(filePath string, assertMap map[string]bool) (err error) {
	assertTemplateSQLDesc := T("sql.assert_template_info")
	var assertNameList []string
	var assertValueStr string

	for k, _ := range assertMap {
		assertNameList = append(assertNameList, k)
	}
	//无断言模板信息，直接跳过
	if len(assertNameList) == 0 {
		return
	}
	var assertList []AssertValueDefine
	models.Orm.Table("assert_template").Where("name in (?)", assertNameList).Find(&assertList)
	if len(assertList) == 0 {
		err = fmt.Errorf(T("error.assert_list_not_linked"), assertNameList)
		Logger.Error("%s", err)
		return
	}

	for index, item := range assertList {
		if strings.Contains(item.Remark, "'") {
			item.Remark = strings.Replace(item.Remark, "'", "\\'", -1)
		}
		if index == 0 {
			assertValueStr = fmt.Sprintf("('%s','%s','%s','%s')", item.Name, item.Value, item.Remark, item.UerName)
		} else {
			assertValueStr = fmt.Sprintf("%s, ('%s','%s','%s','%s')", assertValueStr, item.Name, item.Value, item.Remark, item.UerName)
		}
	}

	assertNoDesc := fmt.Sprintf(T("sql.export_assert_count"), len(assertList))

	assertTemplateSQL := fmt.Sprintf("REPLACE INTO `assert_template`(name, value, remark, user_name) VALUES %s;", assertValueStr)
	_ = WriteDataInCommonFile(filePath, assertTemplateSQLDesc)
	_ = WriteDataInCommonFile(filePath, assertNoDesc)
	_ = WriteDataInCommonFile(filePath, assertTemplateSQL)
	_ = WriteDataInCommonFile(filePath, "")

	return
}

func GetSysParameterSQL(filePath string, systemParameterMap map[string]bool) (err error) {
	sysParameterSQLDesc := T("sql.sys_parameter_info")
	var sysParameterNameList []string
	var sysParameterValueStr string

	for k, _ := range systemParameterMap {
		sysParameterNameList = append(sysParameterNameList, k)
	}

	//无系统定义，无需拦截
	if len(sysParameterNameList) == 0 {
		return
	}

	var sysParameterList []SysParameter
	models.Orm.Table("sys_parameter").Where("name in (?)", sysParameterNameList).Find(&sysParameterList)

	//无系统参数，无需拦截
	if len(sysParameterList) == 0 {
		return
	}

	for index, item := range sysParameterList {
		if strings.Contains(item.Remark, "'") {
			item.Remark = strings.Replace(item.Remark, "'", "\\'", -1)
		}
		if index == 0 {
			sysParameterValueStr = fmt.Sprintf("('%s','%s','%s')", item.Name, item.ValueList, item.Remark)
		} else {
			sysParameterValueStr = fmt.Sprintf("%s, ('%s','%s','%s')", sysParameterValueStr, item.Name, item.ValueList, item.Remark)
		}
	}

	sysParamterNoDesc := fmt.Sprintf(T("sql.export_sys_param_count"), len(sysParameterList))

	sysParameterSQL := fmt.Sprintf("REPLACE INTO `sys_parameter`(name, value_list, remark) VALUES %s;", sysParameterValueStr)
	_ = WriteDataInCommonFile(filePath, sysParameterSQLDesc)
	_ = WriteDataInCommonFile(filePath, sysParamterNoDesc)
	_ = WriteDataInCommonFile(filePath, sysParameterSQL)
	_ = WriteDataInCommonFile(filePath, "")

	return
}

func GetImportFilePackage(filePath string, fileNameImportMap map[string]bool) (isExist bool, err error) {
	count := 0
	// 首次导出时下载目录可能尚不存在，先创建，避免 os.Create 返回 nil 文件
	if err = os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		Logger.Error("%s", err)
		return
	}
	fw, err := os.Create(filePath)
	if err != nil {
		Logger.Debug("filePath: %v", filePath)
		Logger.Error("%s", err)
		return
	}
	defer fw.Close()
	// gzip write
	gw := gzip.NewWriter(fw)
	defer gw.Close()
	// tar write

	tw := tar.NewWriter(gw)
	defer tw.Close()

	for item, _ := range fileNameImportMap {
		count++
		srcFilePath := fmt.Sprintf("%s/%s", UploadBasePath, item)
		fi, errTmp := os.Stat(srcFilePath)
		if errTmp != nil {
			srcDFilePath := fmt.Sprintf("%s/%s", DownloadBasePath, item)
			_, errDTmp := os.Stat(srcDFilePath)
			if errDTmp != nil {
				Logger.Warning(T("sql.file_not_found"), item)
			}
			continue // 不做强拦截
		}

		fr, errTmp := os.Open(srcFilePath)
		if errTmp != nil {
			Logger.Error("%s", errTmp)
			continue // 不做强拦截
		}

		var subDirPath string
		if strings.Contains(item, "/") {
			splitTmp := strings.Split(item, "/")
			subDirPath = item[:len(item)-len(splitTmp[len(splitTmp)-1])-1]
		}

		h := new(tar.Header)
		if len(subDirPath) > 0 {
			h.Name = fmt.Sprintf("%s/%s", subDirPath, fi.Name())
		} else {
			h.Name = fi.Name()
		}

		h.Size = fi.Size()
		h.Mode = int64(fi.Mode())
		h.ModTime = fi.ModTime()

		// 写信息头
		errTmp = tw.WriteHeader(h)
		if errTmp != nil {
			Logger.Error("%s", errTmp)
			continue
		}

		// 写文件
		_, errTmp = io.Copy(tw, fr)
		if errTmp != nil {
			Logger.Error("%s", errTmp)
		}
	}

	if count > 0 {
		isExist = true
	}

	return
}

func UpdateTaskInfoList(id, taskType string, dataList, dataNumList []string) (err error) {
	var dbSchedule DbSchedule
	models.Orm.Table("schedule").Where("id = ?", id).Find(&dbSchedule)
	var dataStr, dataNumStr string
	if len(dbSchedule.TaskName) == 0 {
		return
	}

	var tDataList []string

	for _, v := range dataList {
		if len(v) == 0 {
			continue
		}
		tDataList = append(tDataList, v)
	}

	for index, value := range tDataList {
		if index == 0 {
			dataStr = value
			if len(dataNumList) == 0 {
				dataNumList = append(dataNumList, fmt.Sprintf("%d", index+1))
			}
			dataNumStr = fmt.Sprintf("%v", dataNumList[index])
		} else {
			dataStr = fmt.Sprintf("%s,%s", dataStr, value)
			if len(dataNumList)-1 < index {
				dataNumList = append(dataNumList, fmt.Sprintf("%d", index+1))
			} else if len(dataNumList[index]) == 0 {
				dataNumList[index] = fmt.Sprintf("%d", index+1)
			}
			dataNumStr = fmt.Sprintf("%s,%v", dataNumStr, dataNumList[index])

		}
	}

	dbSchedule.TaskType = taskType

	if dbSchedule.TaskType == "data" {
		dbSchedule.DataList = dataStr
		dbSchedule.DataNumber = dataNumStr
	} else {
		dbSchedule.SceneList = dataStr
		dbSchedule.SceneNumber = dataNumStr
	}

	err = models.Orm.Table("schedule").Where("id = ?", dbSchedule.Id).Update(dbSchedule).Error
	if err != nil {
		Logger.Error("%s", err)
	}

	return
}

func AutoCreateSchedule(id, userName string, taskType string) (err error) {
	var schedule Schedule4Copy
	curTimeStr := fmt.Sprintf(time.Unix(time.Now().Unix(), 0).Format("20060102"))
	idList := strings.Split(id, ",")
	var numStr string
	for index, item := range idList {
		if len(item) == 0 {
			continue
		}
		if index == 0 {
			numStr = fmt.Sprintf("%v", index+1)
		} else {
			numStr = fmt.Sprintf("%s,%v", numStr, index+1)
		}
	}
	var dbSceneDatas []DbSceneData
	var playbooks []Playbook
	if taskType == "data" {
		models.Orm.Table("scene_data").Where("id in (?)", idList).Find(&dbSceneDatas)
		if len(dbSceneDatas) == 0 {
			err = fmt.Errorf(T("error.scene_data_not_found"), id)
			Logger.Error("%s", err)
			return
		}
		for _, item := range dbSceneDatas {
			if len(schedule.DataList) == 0 {
				schedule.DataList = item.FileName
			} else {
				schedule.DataList = fmt.Sprintf("%s,%s", schedule.DataList, item.FileName)
			}
		}
		schedule.DataNumber = numStr
		schedule.TaskName = fmt.Sprintf(T("task.data_task_name_format"), curTimeStr, GetRandomStr(4, ""))
	} else if taskType == "scene" {
		models.Orm.Table("playbook").Where("id in (?)", idList).Find(&playbooks)
		if len(playbooks) == 0 {
			err = fmt.Errorf(T("error.scene_data_not_found"), id)
			Logger.Error("%s", err)
			return
		}
		for _, item := range playbooks {
			if len(schedule.SceneList) == 0 {
				schedule.SceneList = item.Name
			} else {
				schedule.SceneList = fmt.Sprintf("%s,%s", schedule.SceneList, item.Name)
			}
		}
		schedule.SceneNumber = numStr
		schedule.TaskName = fmt.Sprintf(T("task.scene_task_name_format"), curTimeStr, GetRandomStr(4, ""))

	}

	schedule.TaskType = taskType
	schedule.Threading = "no"
	schedule.TaskMode = "once"
	schedule.TaskStatus = "not_started"
	schedule.UserName = userName

	err = models.Orm.Table("schedule").Create(schedule).Error
	if err != nil {
		Logger.Error("%s", err)
	}

	// 创建任务直接调任务先屏蔽，正常功能可能需要先创建任务，再单独发起执行
	//var dbSchedule DbSchedule
	//
	//models.Orm.Table("schedule").Where("task_name =?", schedule.TaskName).Find(&dbSchedule)
	//if len(dbSchedule.TaskName) == 0 {
	//	Logger.Error("未找到名称[%s]的任务，请核对", schedule.TaskName)
	//	return
	//}
	//
	//if taskType == "scene" {
	//	err = RunTask(dbSchedule.Id)
	//}

	return
}

func GetTaskDataStr(id string) (dataStr string) {
	var task DbSchedule
	models.Orm.Table("schedule").Where("id = ?", id).Find(&task)
	if len(task.TaskName) == 0 {
		return
	}

	if task.TaskType == "data" {
		dataStr = task.DataList
	} else {
		dataStr = task.SceneList
	}

	dataStr = strings.Replace(dataStr, ",", "\r\n", -1)

	return
}

func GetTaskEditTypeById(id string) (editType string) {
	var task DbSchedule
	models.Orm.Table("schedule").Where("id = ?", id).Find(&task)
	if len(task.TaskName) == 0 {
		return "select_scene"
	}

	if task.TaskType == "data" {
		if len(task.DataList) > 0 {
			editType = "input_data"
		} else {
			editType = "select_data"
		}
	} else if task.TaskType == "scene" {
		if len(task.SceneList) > 0 {
			editType = "input_scene"
		} else {
			editType = "select_scene"
		}
	} else {
		editType = "input_scene"
	}

	return
}

// GetScheduleProductListByIds 根据任务ID列表查询关联产品列表，去重后返回逗号分隔的字符串
func GetScheduleProductListByIds(idStr string) string {
	if len(idStr) == 0 || idStr == "," {
		return ""
	}
	ids := strings.Split(idStr, ",")
	productSet := make(map[string]bool)
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if len(id) == 0 {
			continue
		}
		var task DbSchedule
		models.Orm.Table("schedule").Select("product_list").Where("id = ?", id).Find(&task)
		if len(task.ProductList) == 0 {
			continue
		}
		for _, p := range strings.Split(task.ProductList, ",") {
			p = strings.TrimSpace(p)
			if len(p) > 0 {
				productSet[p] = true
			}
		}
	}
	var products []string
	for p := range productSet {
		products = append(products, p)
	}
	return strings.Join(products, ",")
}

func GetPlaybookLinkByPlaybookStr(pStr, lang string) (linkStr string) {
	pList := strings.Split(pStr, ",")
	for _, item := range pList {
		if len(item) == 0 {
			continue
		}
		displayName := GetPlaybookLocalized(item, lang)
		var ids []int
		models.Orm.Table("playbook").Where("name = ?", item).Pluck("id", &ids)
		if len(ids) == 0 {
			Logger.Warning(T("warn.scene_playbook_not_found"), item)
			if len(linkStr) == 0 {
				linkStr = displayName //跳详情，可点击编辑进行改写
			} else {
				linkStr = fmt.Sprintf("%s<br>%s", linkStr, displayName)
			}
		} else {
			if len(linkStr) == 0 {
				linkStr = fmt.Sprintf("<a href=\"/admin/info/playbook/detail?__goadmin_detail_pk=%d\">%s</a>", ids[0], displayName) //跳编辑区可直接改写
			} else {
				linkStr = fmt.Sprintf("%s<br><a href=\"/admin/info/playbook/detail?__goadmin_detail_pk=%d\">%s</a>", linkStr, ids[0], displayName)
			}
		}
	}
	return
}

func ExportDataFilePackage(filePath, taskId, productName string, fileNameImportMap, playbookNameMap, assertMap, sysParameterMap, appMap, uploadFileMap map[string]bool) (isExist bool, err error) {
	var dataNameList []string
	for k, _ := range fileNameImportMap {
		dataNameList = append(dataNameList, k)
	}

	count := 0
	// 首次导出时下载目录可能尚不存在，先创建，避免 os.Create 返回 nil 文件
	if err = os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		Logger.Error("%s", err)
		return
	}
	fw, err := os.Create(filePath)
	if err != nil {
		Logger.Debug("filePath: %v", filePath)
		Logger.Error("%s", err)
		return
	}
	defer fw.Close()
	// gzip write
	gw := gzip.NewWriter(fw)
	defer gw.Close()
	// tar write

	tw := tar.NewWriter(gw)
	defer tw.Close()

	var dataList []DbSceneData
	models.Orm.Table("scene_data").Where("file_name in (?)", dataNameList).Find(&dataList)
	if len(dataList) == 0 {
		err = fmt.Errorf(T("error.data_not_found"), dataNameList)
		Logger.Error("%s", err)
		return
	}

	curTime := time.Now().Format("20060102150405")
	exportDataFileDir := fmt.Sprintf("%s/%s_%s", DownloadBasePath, T("file.data_files_dir_prefix"), curTime)

	if _, err := os.Stat(exportDataFileDir); os.IsNotExist(err) {
		// 目录不存在，递归创建
		if err := os.MkdirAll(exportDataFileDir, 0755); err != nil {
			Logger.Error("%s", err)
		}
	}

	for _, item := range dataList {
		if len(item.FileName) == 0 {
			Logger.Warning(T("warn.data_empty_export"), item.FileName)
			continue
		}
		count++
		ymlFilePath := fmt.Sprintf("%s/%s", exportDataFileDir, item.FileName)

		err = ioutil.WriteFile(ymlFilePath, []byte(item.Content), 0644)
		if err != nil {
			Logger.Warning("ymlFilePath: %s", ymlFilePath)
			Logger.Error("%s", err)
		}
		errTmp := WriteTarFile(tw, ymlFilePath)
		if errTmp != nil {
			Logger.Warning("ymlFilePath: %s", ymlFilePath)
			Logger.Error("%s", errTmp)
			continue
		}
	}

	// 导出任务信息（参照 knowledge.go WriteTaskKnowledge 组装方式）
	var taskList []DbSchedule
	ids := strings.Split(taskId, ",")
	models.Orm.Table("schedule").Where("id in (?)", ids).Find(&taskList)

	// 按 id 升序（自增主键，等价于创建时间正序）组装 task_info.yaml，替代原先 map（无序）+ 任务名字典序
	sort.SliceStable(taskList, func(i, j int) bool {
		idI, _ := strconv.Atoi(taskList[i].Id)
		idJ, _ := strconv.Atoi(taskList[j].Id)
		return idI < idJ
	})
	taskSlice := make(yaml.MapSlice, 0, len(taskList))
	for _, task := range taskList {
		var kTask KTask
		kTask.Name = task.TaskName
		kTask.TaskMode = task.TaskMode
		products := task.ProductList
		kTask.ProductList = &products
		if yamlType, ok := TaskTypeToYaml[task.TaskType]; ok {
			kTask.TaskType = yamlType
		} else {
			kTask.TaskType = task.TaskType
		}
		if task.TaskType == "scene" {
			kTask.PlaybookList = strings.Split(task.SceneList, ",")
		} else {
			kTask.PlaybookList = strings.Split(task.DataList, ",")
		}
		if len(kTask.PlaybookList) > 0 && len(kTask.PlaybookList[len(kTask.PlaybookList)-1]) == 0 {
			kTask.PlaybookList = kTask.PlaybookList[:len(kTask.PlaybookList)-1]
		}
		kTask.Remark = task.Remark
		taskSlice = append(taskSlice, yaml.MapItem{Key: task.TaskName, Value: kTask})
	}

	taskFileName := "task_info.yaml"
	taskFilePath := fmt.Sprintf("%s/%s", exportDataFileDir, taskFileName)
	kTaskByte, _ := yaml.Marshal(taskSlice)
	_ = ioutil.WriteFile(taskFilePath, kTaskByte, 0644)
	_ = WriteTarFile(tw, taskFilePath)

	// 元信息独立于产品存在；无产品的任务仍需迁移应用环境、参数和断言。
	cliCfgBytes, err := buildCliConfigYaml(productName, appMap, sysParameterMap, assertMap)
	if err != nil {
		return false, err
	}
	cliCfgPath := fmt.Sprintf("%s/env_config.yaml", exportDataFileDir)
	if err = ioutil.WriteFile(cliCfgPath, cliCfgBytes, 0644); err != nil {
		return false, err
	}
	if err = WriteTarFile(tw, cliCfgPath); err != nil {
		return false, err
	}

	for item := range uploadFileMap {
		srcFilePath := fmt.Sprintf("%s/%s", UploadBasePath, item)
		if _, e := os.Stat(srcFilePath); e != nil {
			srcFilePath = fmt.Sprintf("%s/%s", DownloadBasePath, item)
			if _, e := os.Stat(srcFilePath); e != nil {
				Logger.Warning(T("sql.file_not_found"), item)
				continue
			}
		}
		prefix := "upload/"
		if idx := strings.LastIndex(item, "/"); idx >= 0 {
			prefix = "upload/" + item[:idx+1]
		}
		_ = WriteTarFileWithPrefix(tw, srcFilePath, prefix)
	}

	// 打包实体多语言语料（i18n_task / i18n_playbook / i18n_data），供离线 CLI 英文模式翻译业务名称。
	// 语料源为 mgmt/i18n/<子目录>/*.yaml，tar 内统一放 i18n/<子目录>/ 前缀；解包后由 CLI 挪到 mgmt/i18n 下。
	// 按本次任务链路（task → playbook → data）用到的中文 key 过滤，用多少导出多少。
	keys, keyErr := collectEntityI18nKeys(taskId)
	for _, cd := range []struct {
		name, dir string
		set       map[string]string
	}{
		{"i18n_task", i18nTaskDir(), keys.taskSet},
		{"i18n_playbook", i18nPlaybookDir(), keys.playbookSet},
		{"i18n_data", i18nDataDir(), keys.dataSet},
	} {
		files, e := ioutil.ReadDir(cd.dir)
		if e != nil {
			continue // 语料目录不存在则跳过，保持向后兼容
		}
		for _, f := range files {
			if f.IsDir() || (!strings.HasSuffix(f.Name(), ".yaml") && !strings.HasSuffix(f.Name(), ".yml")) {
				continue
			}
			// key 集合不可用 / 读取或解析失败时，回退为整文件导出，保持向后兼容
			if keyErr != nil || cd.set == nil {
				_ = WriteTarFileWithPrefix(tw, filepath.Join(cd.dir, f.Name()), "i18n/"+cd.name+"/")
				continue
			}
			raw, re := ioutil.ReadFile(filepath.Join(cd.dir, f.Name()))
			if re != nil {
				_ = WriteTarFileWithPrefix(tw, filepath.Join(cd.dir, f.Name()), "i18n/"+cd.name+"/")
				continue
			}
			var m map[string]string
			if yaml.Unmarshal(raw, &m) != nil {
				_ = WriteTarFileWithPrefix(tw, filepath.Join(cd.dir, f.Name()), "i18n/"+cd.name+"/")
				continue
			}
			filtered := make(map[string]string)
			for k, v := range m {
				if _, ok := cd.set[k]; ok {
					filtered[k] = v
				}
			}
			out, me := yaml.Marshal(filtered)
			if me != nil {
				continue
			}
			_ = WriteTarBytesWithPrefix(tw, f.Name(), "i18n/"+cd.name+"/", out)
		}
	}

	fileName := "playbook_info.yaml"
	playbookFilePath := fmt.Sprintf("%s/%s", exportDataFileDir, fileName)
	var playbookList []DbScene
	var playbookNameList []string

	for k := range playbookNameMap {
		playbookNameList = append(playbookNameList, k)
	}

	models.Orm.Table("playbook").Where("name in (?)", playbookNameList).Find(&playbookList)
	if len(playbookList) == 0 {
		// data-only 任务也已生成数据文件与 task_info.yaml，必须返回该依赖包。
		isExist = count > 0
		return
	}

	// 按 id 升序（自增主键，等价于创建时间正序）组装 playbook_info.yaml，替代原先 map（无序）+ 场景名字典序
	sort.SliceStable(playbookList, func(i, j int) bool {
		idI, _ := strconv.Atoi(playbookList[i].Id)
		idJ, _ := strconv.Atoi(playbookList[j].Id)
		return idI < idJ
	})
	playbookSlice := make(yaml.MapSlice, 0, len(playbookList))

	for _, playbook := range playbookList {
		var kPlaybook KPlaybook
		kPlaybook.Name = playbook.Name
		kPlaybook.DataList = strings.Split(playbook.DataFileList, ",")
		if len(kPlaybook.DataList) > 0 && len(kPlaybook.DataList[len(kPlaybook.DataList)-1]) == 0 {
			kPlaybook.DataList = kPlaybook.DataList[:len(kPlaybook.DataList)-1]
		}
		if runType, ok := SceneTypeToRunType[playbook.SceneType]; ok {
			kPlaybook.RunType = runType
		}
		playbookSlice = append(playbookSlice, yaml.MapItem{Key: playbook.Name, Value: kPlaybook})
	}
	kByte, _ := yaml.Marshal(playbookSlice)
	WriteDataInCommonFile(playbookFilePath, string(kByte))
	WriteTarFile(tw, playbookFilePath)

	if count > 0 {
		isExist = true
	}

	return
}

func WriteTarFile(tw *tar.Writer, filePath string) (err error) {
	fi, err := os.Stat(filePath)
	if err != nil {
		Logger.Warning("filePath: %v", filePath)
		Logger.Error("%s", err)
		return
	}

	fr, err := os.Open(filePath)
	if err != nil {
		Logger.Warning("filePath: %v", filePath)
		Logger.Error("%s", err)
		return
	}
	defer fr.Close()

	h := new(tar.Header)

	h.Name = fi.Name()
	h.Size = fi.Size()
	h.Mode = int64(fi.Mode())
	h.ModTime = fi.ModTime()

	// 写信息头
	err = tw.WriteHeader(h)
	if err != nil {
		Logger.Error("%s", err)
		return
	}

	// 写文件
	_, err = io.Copy(tw, fr)
	if err != nil {
		Logger.Error("%s", err)
		return
	}

	return
}

// WriteTarFileWithPrefix 将 filePath 写入 tar，头名称带目录前缀（如 upload/subdir/name）。
func WriteTarFileWithPrefix(tw *tar.Writer, filePath, prefix string) (err error) {
	fi, err := os.Stat(filePath)
	if err != nil {
		Logger.Warning("filePath: %v", filePath)
		Logger.Error("%s", err)
		return
	}

	fr, err := os.Open(filePath)
	if err != nil {
		Logger.Warning("filePath: %v", filePath)
		Logger.Error("%s", err)
		return
	}
	defer fr.Close()

	h := new(tar.Header)
	h.Name = prefix + fi.Name()
	h.Size = fi.Size()
	h.Mode = int64(fi.Mode())
	h.ModTime = fi.ModTime()

	// 写信息头
	err = tw.WriteHeader(h)
	if err != nil {
		Logger.Error("%s", err)
		return
	}

	// 写文件
	_, err = io.Copy(tw, fr)
	if err != nil {
		Logger.Error("%s", err)
		return
	}

	return
}

// WriteTarBytesWithPrefix 将内存内容 data 写入 tar，头名称带目录前缀（如 i18n/i18n_task/zh-CN.yaml）。
func WriteTarBytesWithPrefix(tw *tar.Writer, name, prefix string, data []byte) (err error) {
	h := new(tar.Header)
	h.Name = prefix + name
	h.Size = int64(len(data))
	h.Mode = 0644
	h.ModTime = time.Now()

	if err = tw.WriteHeader(h); err != nil {
		Logger.Error("%s", err)
		return
	}
	_, err = tw.Write(data)
	return
}

// buildCliConfigYaml 生成 env_config.yaml：product.name 原样导出，ip/auth 原样导出，
// 其余字段（protocol/apps/threading/private_* 等）保留真实值作为模板。
// 环境类信息（sys_parameter / assert_template）一并写入 env_config.yaml。
func buildCliConfigYaml(productName string, appMap, sysParameterMap, assertMap map[string]bool) ([]byte, error) {
	var dbProduct DbProduct
	if productName != "" {
		if err := models.Orm.Table("product").Where("product = ?", productName).Limit(1).Find(&dbProduct).Error; err != nil {
			return nil, err
		}
		if dbProduct.Name == "" {
			return nil, fmt.Errorf(T("error.product_not_found"), productName)
		}
	}

	product := CliProduct{
		Name:             dbProduct.Name,
		Protocol:         dbProduct.Protocol,
		Ip:               dbProduct.Ip,
		Auth:             CliJSONField(dbProduct.Auth),
		EnvType:          dbProduct.EnvType,
		Threading:        dbProduct.Threading,
		ThreadNumber:     dbProduct.ThreadNumber,
		Apps:             dbProduct.Apps,
		Testmode:         dbProduct.Testmode,
		PrivateAppPrefix: CliJSONField(dbProduct.PrivateAppPrefix),
		PrivateParameter: CliJSONField(dbProduct.PrivateParameter),
		Remark:           dbProduct.Remark,
	}

	apps := make(map[string]CliApp)
	for appName := range appMap {
		if len(appName) == 0 {
			continue
		}
		var e EnvConfig
		models.Orm.Table("env_config").Where("app = ?", appName).Limit(1).Find(&e)
		if len(e.App) == 0 {
			continue
		}
		appProduct, appThreads := e.Product, e.MaxThreadNum
		apps[appName] = CliApp{
			Product:      &appProduct,
			ThreadNumber: &appThreads,
			Protocol:     e.Protocol,
			Ip:           e.Ip,
			Prepath:      e.Prepath,
			Auth:         CliJSONField(e.Auth),
			Threading:    e.Threading,
			Testmode:     e.Testmode,
			Swagger:      e.SwaggerPath,
			Remark:       e.Remark,
		}
	}

	cfg := CliConfig{
		Product:         product,
		App:             apps,
		SysParameter:    buildSysParameterMap(sysParameterMap),
		AssertTemplates: buildAssertTemplateMap(assertMap),
		Mock:            CliMock{Port: SERVER_PORT},
	}
	return yamlv3.Marshal(cfg)
}

// buildSysParameterMap 根据引用的系统参数名集合，从 sys_parameter 表取回 name → value_list 映射。
func buildSysParameterMap(sysParameterMap map[string]bool) map[string]CliJSONField {
	out := make(map[string]CliJSONField)
	for name := range sysParameterMap {
		if len(name) == 0 {
			continue
		}
		var sp SysParameter
		models.Orm.Table("sys_parameter").Where("name = ?", name).Limit(1).Find(&sp)
		if len(sp.Name) == 0 {
			continue
		}
		out[name] = CliJSONField(sp.ValueList)
	}
	return out
}

// buildAssertTemplateMap 根据引用的断言模板名集合，从 assert_template 表取回 name → value 映射。
func buildAssertTemplateMap(assertMap map[string]bool) map[string]CliJSONField {
	out := make(map[string]CliJSONField)
	for name := range assertMap {
		if len(name) == 0 {
			continue
		}
		var av AssertValueDefine
		models.Orm.Table("assert_template").Where("name = ?", name).Limit(1).Find(&av)
		if len(av.Name) == 0 {
			continue
		}
		out[name] = CliJSONField(av.Value)
	}
	return out
}

func GetTaskName(id string) (taskName, productName string, err error) {
	var dbTask DbSchedule
	models.Orm.Table("schedule").Where("id = ?", id).Find(&dbTask).Limit(1)
	if len(dbTask.TaskName) == 0 {
		err = fmt.Errorf(T("error.product_not_found"), id)
		Logger.Error("%s", err)
		return
	}

	taskName = dbTask.TaskName

	productName = strings.Split(dbTask.ProductList, ",")[0]

	return
}

// GetTaskNamesByIDs 根据逗号分隔的schedule ID获取任务名称列表
func GetTaskNamesByIDs(idStr string) string {
	if len(idStr) == 0 {
		return "-"
	}
	ids := strings.Split(idStr, ",")
	var names []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if len(id) == 0 {
			continue
		}
		var name string
		models.Orm.Table("schedule").Select("task_name").Where("id = ?", id).Limit(1).Pluck("task_name", &name)
		//if len(name) > 0 {
		//	names = append(names, name)
		//} else {
		//	names = append(names, id)
		//}
	}

	return fmt.Sprintf("%s等%d个任务", names, len(names))
	//if len(names) > 1 {
	//	return fmt.Sprintf("%s等%d个任务", names[0], len(names))
	//}
	//return strings.Join(names, ", ")
}

// ImportScheduleCheck 解析上传的tgz包，检查名称冲突，将完整结果保存到临时文件
func ImportScheduleCheck(tgzFilePath, userName string) (result ImportResult, err error) {
	importId := uuid.NewV4().String()
	LastImportId = importId
	result.ImportId = importId
	result.UserName = userName
	result.Conflicts = make(map[string]string)
	result.ConflictCreators = make(map[string]string)

	// 1. 读取文件并检测格式
	// 解包目录持久化到 staging 目录：confirm 阶段需读取 env_config.yaml / upload / i18n
	tmpDir := fmt.Sprintf("%s/import_stage_%s", DownloadBasePath, importId)
	result.StagingDir = tmpDir
	// 出错（读文件/解压/写结果失败）时清理 staging；成功时留给 confirm 阶段读取
	defer func() {
		if err != nil {
			os.RemoveAll(tmpDir)
		}
	}()

	if err = os.MkdirAll(tmpDir, 0755); err != nil {
		Logger.Error("create tmp dir failed: %s", err)
		return
	}

	// 读取文件内容到内存，检测格式
	fileData, err := ioutil.ReadFile(tgzFilePath)
	if err != nil {
		Logger.Error("read file failed: %s", err)
		return
	}

	// 检测并解压：支持 zip / gzip+tar / raw tar
	if len(fileData) >= 2 && fileData[0] == 0x50 && fileData[1] == 0x4b {
		// ZIP 格式 (magic: "PK")
		err = extractZip(fileData, tmpDir)
	} else if len(fileData) >= 2 && fileData[0] == 0x1f && fileData[1] == 0x8b {
		// gzip 压缩 (magic: 1f 8b)，内部是 tar
		err = extractGzipTar(fileData, tmpDir)
	} else {
		// 原始 tar 格式
		err = extractRawTar(fileData, tmpDir)
	}

	if err != nil {
		Logger.Error("extract archive failed: %s", err)
		return
	}

	// 归一化解包目录：部分导出包会在包根下再包一层目录（如「数据文件包_xxx/」），
	// 上提后 i18n/、upload/ 的前缀排除判断才能命中，避免语料/上传文件被误当数据导入。
	normalizeCliExtractDir(tmpDir)

	// 读取 env_config.yaml 中的产品名，作为导入任务/场景的默认关联产品；
	// 同时对比系统库，收集环境参数差异（同名值不同项），供前端确认前展示。
	envConfigPath := findFileInDir(tmpDir, "env_config.yaml")
	if len(envConfigPath) > 0 {
		var cfg CliConfig
		if err := readCliConfigFile(envConfigPath, &cfg); err != nil {
			// 文件格式错误：记录 Error 日志，由人工修正数据后重新导入，不做容错处理
			Logger.Error("env_config.yaml 解析失败，请修正后重新导入: %s", err)
		} else {
			result.ProductName = cfg.Product.Name
			result.EnvMetaDiff = buildEnvMetaDiff(cfg, cfg.Product.Name)
		}
	}

	// 2. 读取 task_info.yaml（用 yaml.MapSlice 保留文件内顺序，供 CLI 按 task_info.yaml 顺序执行）
	taskFilePath := findFileInDir(tmpDir, "task_info.yaml")
	if len(taskFilePath) > 0 {
		taskData, readErr := ioutil.ReadFile(taskFilePath)
		if readErr == nil {
			var taskSlice yaml.MapSlice
			if yaml.Unmarshal(taskData, &taskSlice) == nil {
				for _, item := range taskSlice {
					name, ok := item.Key.(string)
					if !ok {
						continue
					}
					valBytes, _ := yaml.Marshal(item.Value)
					var t KTask
					if yaml.Unmarshal(valBytes, &t) != nil {
						continue
					}
					t.Name = name
					result.Tasks = append(result.Tasks, t)
				}
			}
		}
	}

	// 3. 读取 playbook_info.yaml
	playbookFilePath := findFileInDir(tmpDir, "playbook_info.yaml")
	if len(playbookFilePath) > 0 {
		playbookData, readErr := ioutil.ReadFile(playbookFilePath)
		if readErr == nil {
			var playbookMap map[string]KPlaybook
			if yaml.Unmarshal(playbookData, &playbookMap) == nil {
				for name, p := range playbookMap {
					p.Name = name
					result.Playbooks = append(result.Playbooks, p)
				}
			}
		}
	}

	// 4. 扫描包内所有数据文件（排除 task_info.yaml / playbook_info.yaml 元信息文件，及 CLI 元信息文件 env_config.yaml / upload/ 目录）
	var dataFiles []string
	collectDataFiles(tmpDir, &dataFiles)
	for _, filePath := range dataFiles {
		baseName := filepath.Base(filePath)
		if baseName == "task_info.yaml" || baseName == "playbook_info.yaml" ||
			baseName == "env_config.yaml" {
			continue
		}
		relPath, relErr := filepath.Rel(tmpDir, filePath)
		if relErr == nil && (relPath == "upload" || strings.HasPrefix(relPath, "upload"+string(os.PathSeparator)) ||
			relPath == "i18n" || strings.HasPrefix(relPath, "i18n"+string(os.PathSeparator))) {
			continue
		}
		content, readErr := ioutil.ReadFile(filePath)
		if readErr != nil {
			Logger.Warning("read data file failed: %s, %s", filePath, readErr)
			continue
		}
		kData := KData{
			Name:     baseName,
			FileName: baseName,
			Content:  string(content),
		}
		result.DataFiles = append(result.DataFiles, kData)
	}

	// 5. 批量检查名称冲突
	if len(result.Tasks) > 0 {
		var taskNames []string
		for _, t := range result.Tasks {
			if len(t.Name) > 0 {
				taskNames = append(taskNames, t.Name)
			}
		}
		if len(taskNames) > 0 {
			var existingTasks []DbSchedule
			models.Orm.Table("schedule").Where("task_name in (?)", taskNames).Find(&existingTasks)
			for _, et := range existingTasks {
				result.Conflicts[et.TaskName] = "task"
				result.ConflictCreators[et.TaskName] = et.UserName
			}
		}
	}

	if len(result.Playbooks) > 0 {
		var sceneNames []string
		for _, p := range result.Playbooks {
			if len(p.Name) > 0 {
				sceneNames = append(sceneNames, p.Name)
			}
		}
		if len(sceneNames) > 0 {
			var existingScenes []DbScene
			models.Orm.Table("playbook").Where("name in (?)", sceneNames).Find(&existingScenes)
			for _, es := range existingScenes {
				result.Conflicts[es.Name] = "scene"
				result.ConflictCreators[es.Name] = es.UserName
			}
		}
	}

	if len(result.DataFiles) > 0 {
		var dataNames []string
		for _, d := range result.DataFiles {
			if len(d.FileName) > 0 {
				dataNames = append(dataNames, d.FileName)
			}
		}
		if len(dataNames) > 0 {
			var existingData []DbSceneData
			models.Orm.Table("scene_data").Where("file_name in (?)", dataNames).Find(&existingData)
			for _, ed := range existingData {
				result.Conflicts[ed.FileName] = "data"
				result.ConflictCreators[ed.FileName] = ed.UserName
			}
		}
	}

	// 6. 保存完整结果到临时 JSON 文件
	resultFilePath := fmt.Sprintf("%s/import_%s.json", DownloadBasePath, importId)
	resultBytes, _ := json.MarshalIndent(result, "", "  ")
	if writeErr := ioutil.WriteFile(resultFilePath, resultBytes, 0644); writeErr != nil {
		Logger.Error("write import result failed: %s", writeErr)
		err = writeErr
		return
	}

	Logger.Info("Import check done: id=%s, tasks=%d, playbooks=%d, data=%d, conflicts=%d",
		importId, len(result.Tasks), len(result.Playbooks), len(result.DataFiles), len(result.Conflicts))

	return
}

// ImportScheduleConfirm 根据用户选择（skip/cancel）执行导入或取消
func ImportScheduleConfirm(importId, mode, userName string) (err error) {
	resultFilePath := fmt.Sprintf("%s/import_%s.json", DownloadBasePath, importId)

	if mode == "cancel" {
		os.Remove(resultFilePath)
		os.RemoveAll(fmt.Sprintf("%s/import_stage_%s", DownloadBasePath, importId))
		Logger.Info("Import cancelled: id=%s, user=%s", importId, userName)
		return
	}

	data, readErr := ioutil.ReadFile(resultFilePath)
	if readErr != nil {
		err = fmt.Errorf(T("error.data_not_found"), importId)
		Logger.Error("%s", err)
		return
	}

	var result ImportResult
	if unmarshalErr := json.Unmarshal(data, &result); unmarshalErr != nil {
		err = unmarshalErr
		Logger.Error("unmarshal import result failed: %s", err)
		return
	}

	var newTasks []KTask
	var newPlaybooks []KPlaybook
	var newDataFiles []KData
	var overwriteTasks []KTask
	var overwritePlaybooks []KPlaybook
	var overwriteDataFiles []KData

	isOverwrite := mode == "overwrite"

	for _, t := range result.Tasks {
		if _, isConflict := result.Conflicts[t.Name]; !isConflict {
			newTasks = append(newTasks, t)
		} else if isOverwrite {
			overwriteTasks = append(overwriteTasks, t)
		}
	}
	for _, p := range result.Playbooks {
		if _, isConflict := result.Conflicts[p.Name]; !isConflict {
			newPlaybooks = append(newPlaybooks, p)
		} else if isOverwrite {
			overwritePlaybooks = append(overwritePlaybooks, p)
		}
	}
	for _, d := range result.DataFiles {
		if _, isConflict := result.Conflicts[d.FileName]; !isConflict {
			newDataFiles = append(newDataFiles, d)
		} else if isOverwrite {
			overwriteDataFiles = append(overwriteDataFiles, d)
		}
	}

	if len(newTasks) == 0 && len(newPlaybooks) == 0 && len(newDataFiles) == 0 &&
		len(overwriteTasks) == 0 && len(overwritePlaybooks) == 0 && len(overwriteDataFiles) == 0 {
		if userName != "cli" {
			if metaErr := importScheduleMetaMode(result.StagingDir, mode); metaErr != nil {
				return metaErr
			}
		}
		os.Remove(resultFilePath)
		if len(result.StagingDir) > 0 {
			os.RemoveAll(result.StagingDir)
		}
		Logger.Info("Import skipped (all conflicts): id=%s", importId)
		return
	}

	importedCount := 0
	overwriteCount := 0
	skippedCount := len(result.Conflicts)

	for _, kd := range newDataFiles {
		var dbSceneData DbSceneData
		models.Orm.Table("scene_data").Where("file_name = ?", kd.FileName).Find(&dbSceneData)

		suffix := GetStrSuffix(kd.FileName)
		fileType := GetFileTypeBySuffix(suffix)

		sceneDataRecord := SceneData{
			FileName: kd.FileName,
			RunTime:  1,
			UserName: userName,
			CommonDataBase: CommonDataBase{
				Name:     strings.TrimSuffix(kd.FileName, suffix),
				FileType: fileType,
			},
		}
		sceneDataRecord.Content = kd.Content

		// 仅标准文件解析 api_id 和 app；脚本文件无此字段
		if fileType == 1 {
			var df DataFile
			if suffix == ".json" {
				_ = json.Unmarshal([]byte(kd.Content), &df)
			} else {
				_ = yaml.Unmarshal([]byte(kd.Content), &df)
			}
			sceneDataRecord.ApiId = df.ApiId
			sceneDataRecord.App = df.Api.App
		}

		if len(dbSceneData.FileName) == 0 {
			createErr := models.Orm.Table("scene_data").Create(&sceneDataRecord).Error
			if createErr != nil {
				Logger.Error("create scene_data failed: %s, %s", kd.FileName, createErr)
				continue
			}
		}

		filePath := fmt.Sprintf("%s/%s", DataBasePath, kd.FileName)
		if writeErr := ioutil.WriteFile(filePath, []byte(kd.Content), 0644); writeErr != nil {
			Logger.Error("write data file failed: %s, %s", filePath, writeErr)
		}
		importedCount++
	}

	// 覆盖模式：更新已存在的数据文件（需创建人一致）
	for _, kd := range overwriteDataFiles {
		var dbSceneData DbSceneData
		models.Orm.Table("scene_data").Where("file_name = ?", kd.FileName).Find(&dbSceneData)
		if len(dbSceneData.Id) == 0 {
			continue
		}

		// 内容一致（标准文件忽略 version）则跳过，不升级版本
		if IsSameContent(dbSceneData.Content, kd.Content, kd.FileName) {
			continue
		}

		// 备份旧版本（标准文件在此处升级 version 并更新 DB content）
		if bakErr := BakOldVer(dbSceneData.Id, kd.Content, kd.FileName); bakErr != nil {
			Logger.Error("backup data failed: %s, %s", kd.FileName, bakErr)
		}

		suffix := GetStrSuffix(kd.FileName)
		fileType := GetFileTypeBySuffix(suffix)

		updateMap := map[string]interface{}{
			"updated_at": time.Now().Format("2006-01-02 15:04:05"),
		}

		if fileType == 1 {
			// 标准文件：解析 api_id/app（.json 走 json 解析）
			var df2 DataFile
			if suffix == ".json" {
				_ = json.Unmarshal([]byte(kd.Content), &df2)
			} else {
				_ = yaml.Unmarshal([]byte(kd.Content), &df2)
			}
			updateMap["api_id"] = df2.ApiId
			updateMap["app"] = df2.Api.App
		} else {
			// 非标准脚本文件：BakOldVer 不更新 DB content，此处显式更新
			updateMap["content"] = kd.Content
		}
		models.Orm.Table("scene_data").Where("id = ?", dbSceneData.Id).Updates(updateMap)
		overwriteCount++
	}

	for _, kp := range newPlaybooks {
		var dbScene DbScene
		models.Orm.Table("playbook").Where("name = ?", kp.Name).Find(&dbScene)

		if len(dbScene.Name) == 0 {
			sceneType := 3 // 默认串行继续
			if st, ok := RunTypeToSceneType[kp.RunType]; ok {
				sceneType = st
			}
			scene := SceneWithNoUpdateTime{
				Name:         kp.Name,
				DataFileList: strings.Join(kp.DataList, ","),
				SceneType:    sceneType,
				Product:      result.ProductName,
				UserName:     userName,
				Remark:       "",
				Priority:     999,
				RunTime:      1,
				DataNumber:   strconv.Itoa(len(kp.DataList)),
			}
			createErr := models.Orm.Table("playbook").Create(&scene).Error
			if createErr != nil {
				Logger.Error("create playbook failed: %s, %s", kp.Name, createErr)
				continue
			}
			importedCount++
		}
	}

	// 覆盖模式：更新已存在的场景
	for _, kp := range overwritePlaybooks {
		var dbScene DbScene
		models.Orm.Table("playbook").Where("name = ?", kp.Name).Find(&dbScene)
		if len(dbScene.Name) == 0 {
			continue
		}

		sceneType := 3
		if st, ok := RunTypeToSceneType[kp.RunType]; ok {
			sceneType = st
		}

		updateMap := map[string]interface{}{
			"data_file_list": strings.Join(kp.DataList, ","),
			"scene_type":     sceneType,
			"data_number":    strconv.Itoa(len(kp.DataList)),
			"updated_at":     time.Now().Format("2006-01-02 15:04:05"),
		}
		models.Orm.Table("playbook").Where("id = ?", dbScene.Id).Updates(updateMap)
		overwriteCount++
	}

	for _, kt := range newTasks {
		var dbSchedule DbSchedule
		models.Orm.Table("schedule").Where("task_name = ?", kt.Name).Find(&dbSchedule)

		if len(dbSchedule.TaskName) == 0 {
			// 同名依赖在 skip 模式下复用，关联名称始终保留。
			sceneNameList := kt.PlaybookList

			taskMode := kt.TaskMode
			if len(taskMode) == 0 {
				taskMode = "once"
			}
			taskType := kt.TaskType
			if len(taskType) == 0 {
				taskType = "scene"
			}
			// YAML 中的 "playbook" 映射为 DB 中的 "scene"
			if dbType, ok := TaskTypeFromYaml[taskType]; ok {
				taskType = dbType
			}

			schedule := Schedule4Copy{
				TaskName:    kt.Name,
				TaskMode:    taskMode,
				TaskType:    taskType,
				Threading:   "no",
				SceneList:   "",
				DataList:    "",
				ProductList: importedTaskProducts(kt, result.ProductName),
				TaskStatus:  "not_started",
				Crontab:     "",
				UserName:    userName,
				Remark:      kt.Remark,
			}

			if taskType == "data" {
				schedule.DataList = strings.Join(sceneNameList, ",")
			} else {
				schedule.SceneList = strings.Join(sceneNameList, ",")
			}
			createErr := models.Orm.Table("schedule").Create(&schedule).Error
			if createErr != nil {
				Logger.Error("create schedule failed: %s, %s", kt.Name, createErr)
				continue
			}
			importedCount++
		}
	}

	// 覆盖模式：更新已存在的任务
	for _, kt := range overwriteTasks {
		var dbSchedule DbSchedule
		models.Orm.Table("schedule").Where("task_name = ?", kt.Name).Find(&dbSchedule)
		if len(dbSchedule.TaskName) == 0 {
			continue
		}

		taskMode := kt.TaskMode
		if len(taskMode) == 0 {
			taskMode = "once"
		}
		taskType := kt.TaskType
		if len(taskType) == 0 {
			taskType = "scene"
		}
		if dbType, ok := TaskTypeFromYaml[taskType]; ok {
			taskType = dbType
		}

		updateMap := map[string]interface{}{
			"task_mode":    taskMode,
			"task_type":    taskType,
			"scene_list":   "",
			"data_list":    "",
			"product_list": importedTaskProducts(kt, result.ProductName),
			"remark":       kt.Remark,
			"updated_at":   time.Now().Format("2006-01-02 15:04:05"),
		}
		if taskType == "data" {
			updateMap["data_list"] = strings.Join(kt.PlaybookList, ",")
		} else {
			updateMap["scene_list"] = strings.Join(kt.PlaybookList, ",")
		}
		if err = models.Orm.Table("schedule").Where("id = ?", dbSchedule.Id).Updates(updateMap).Error; err != nil {
			return
		}
		overwriteCount++
	}

	if userName != "cli" {
		if metaErr := importScheduleMetaMode(result.StagingDir, mode); metaErr != nil {
			return metaErr
		}
	}
	os.Remove(resultFilePath)
	if len(result.StagingDir) > 0 {
		os.RemoveAll(result.StagingDir)
	}
	Logger.Info("Import done: id=%s, imported=%d, overwritten=%d, skipped=%d", importId, importedCount, overwriteCount, skippedCount)
	return
}

// buildEnvMetaDiff 对比包内 env_config.yaml 与系统库，返回"同名值不同"的环境参数差异。
// 私有参数按 key 语义比较（JSON 反序列化后逐值比），系统参数/断言模板按 name 整值比较。
func buildEnvMetaDiff(cfg CliConfig, productName string) *EnvMetaDiff {
	diff := &EnvMetaDiff{}

	// 私有参数：product.private_parameter（JSON map）
	if productName != "" && len(cfg.Product.PrivateParameter) > 2 {
		var pkgMap map[string]interface{}
		if json.Unmarshal([]byte(cfg.Product.PrivateParameter), &pkgMap) == nil {
			var dbProduct DbProduct
			models.Orm.Table("product").Where("product = ?", productName).Find(&dbProduct)
			sysMap := dbProduct.GetPrivateParameter()
			for k, pkgVal := range pkgMap {
				if sysVal, ok := sysMap[k]; ok && !deepSemanticEqual(sysVal, pkgVal) {
					diff.PrivateParameter = append(diff.PrivateParameter, EnvMetaDiffItem{
						Name:        k,
						SystemValue: envDiffValueString(sysVal),
						PkgValue:    envDiffValueString(pkgVal),
					})
				}
			}
		}
	}

	// 系统参数：sys_parameter.name → value_list
	for name, pkgVal := range cfg.SysParameter {
		var sp SysParameter
		models.Orm.Table("sys_parameter").Where("name = ?", name).Limit(1).Find(&sp)
		if len(sp.Name) > 0 && !semanticEqualValue(sp.ValueList, string(pkgVal)) {
			diff.SysParameter = append(diff.SysParameter, EnvMetaDiffItem{
				Name:        name,
				SystemValue: sp.ValueList,
				PkgValue:    string(pkgVal),
			})
		}
	}

	// 断言模板：assert_template.name → value
	for name, pkgVal := range cfg.AssertTemplates {
		var av AssertValueDefine
		models.Orm.Table("assert_template").Where("name = ?", name).Limit(1).Find(&av)
		if len(av.Name) > 0 && !semanticEqualValue(av.Value, string(pkgVal)) {
			diff.AssertTemplate = append(diff.AssertTemplate, EnvMetaDiffItem{
				Name:        name,
				SystemValue: av.Value,
				PkgValue:    string(pkgVal),
			})
		}
	}

	if len(diff.PrivateParameter) == 0 && len(diff.SysParameter) == 0 && len(diff.AssertTemplate) == 0 {
		return nil
	}
	return diff
}

// envDiffValueString 把私有参数的 JSON 值转成展示用字符串：字符串原样返回，其余紧凑 JSON。
func envDiffValueString(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	default:
		if b, err := json.Marshal(t); err == nil {
			return string(b)
		}
		return fmt.Sprintf("%v", t)
	}
}

// semanticEqualValue 判断两个字符串是否语义相等：
// 双方都能解析为 JSON 时按反序列化后的值比较（忽略空白/字段顺序等格式差异），
// 否则按去除首尾空白后的字符串比较。用于断言模板/系统参数的值对比，避免仅格式不同被误判为差异。
func semanticEqualValue(a, b string) bool {
	if a == b {
		return true
	}
	var ja, jb interface{}
	if json.Unmarshal([]byte(a), &ja) == nil && json.Unmarshal([]byte(b), &jb) == nil {
		return reflect.DeepEqual(ja, jb)
	}
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

// deepSemanticEqual 深层语义比较：先 DeepEqual，再对同为字符串的值做 JSON 语义比较，
// 处理私有参数值本身是 JSON 字符串（如 hiveHaConfig）时仅空白/格式差异被误判的问题。
func deepSemanticEqual(a, b interface{}) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	sa, aok := a.(string)
	sb, bok := b.(string)
	if aok && bok {
		return semanticEqualValue(sa, sb)
	}
	return false
}

// buildEnvMetaDiffHTML 把环境参数差异渲染成 HTML（三张表，风格对齐前端 schedule_import）。
func buildEnvMetaDiffHTML(diff *EnvMetaDiff) string {
	if diff == nil || (len(diff.PrivateParameter) == 0 && len(diff.SysParameter) == 0 && len(diff.AssertTemplate) == 0) {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(`<div class="env-diff">`)
	sb.WriteString(`<div class="env-diff-title">` + html.EscapeString(T("schedule.env_diff_title")) + `</div>`)
	sb.WriteString(`<div class="env-diff-hint"><span class="icon">&#9888;</span>` + html.EscapeString(T("schedule.env_diff_hint")) + `</div>`)

	writeGroup := func(label string, items []EnvMetaDiffItem) {
		if len(items) == 0 {
			return
		}
		sb.WriteString(`<div class="diff-group">`)
		sb.WriteString(`<div class="diff-group-label">` + html.EscapeString(label) + `<span class="count">` + html.EscapeString(T("schedule.env_diff_count", len(items))) + `</span></div>`)
		sb.WriteString(`<table class="diff-table"><colgroup><col style="width:24%"><col style="width:38%"><col style="width:38%"></colgroup><thead><tr><th>` + html.EscapeString(T("schedule.env_diff_col_name")) + `</th><th>` + html.EscapeString(T("schedule.env_diff_col_system")) + `</th><th>` + html.EscapeString(T("schedule.env_diff_col_pkg")) + `</th></tr></thead><tbody>`)
		for _, it := range items {
			sb.WriteString(`<tr>`)
			sb.WriteString(`<td class="c-name">` + html.EscapeString(it.Name) + `</td>`)
			sb.WriteString(`<td class="v-system"><code>` + html.EscapeString(it.SystemValue) + `</code></td>`)
			sb.WriteString(`<td class="v-pkg"><code>` + html.EscapeString(it.PkgValue) + `</code></td>`)
			sb.WriteString(`</tr>`)
		}
		sb.WriteString(`</tbody></table></div>`)
	}

	writeGroup(T("schedule.env_diff_private_param"), diff.PrivateParameter)
	writeGroup(T("schedule.env_diff_sys_param"), diff.SysParameter)
	writeGroup(T("schedule.env_diff_assert"), diff.AssertTemplate)

	sb.WriteString(`</div>`)
	return sb.String()
}

// BuildImportCheckResult 构造结构化导入检查结果，供前端页面渲染
func BuildImportCheckResult(result ImportResult) map[string]interface{} {
	resp := make(map[string]interface{})

	conflictTasks := filterConflictsByType(result, "task")
	conflictScenes := filterConflictsByType(result, "scene")
	conflictData := filterConflictsByType(result, "data")
	nonConflictTasks := getNonConflictItems(result.Tasks, result.Conflicts)
	nonConflictScenes := getNonConflictPlaybookItems(result.Playbooks, result.Conflicts)
	nonConflictData := getNonConflictDataItems(result.DataFiles, result.Conflicts)

	resp["conflicts"] = len(result.Conflicts)
	resp["task_count"] = len(nonConflictTasks)
	resp["scene_count"] = len(nonConflictScenes)
	resp["data_count"] = len(nonConflictData)

	// 冲突详情 (HTML格式，每个名称一行)
	if len(result.Conflicts) > 0 {
		var htmlParts []string

		// 统计数据放在冲突列表上方
		var stats []string
		if len(conflictTasks) > 0 {
			stats = append(stats, fmt.Sprintf("%d个%s冲突", len(conflictTasks), strings.TrimSuffix(strings.TrimSuffix(T("common.task_name"), "名称"), " Name")))
		}
		if len(conflictScenes) > 0 {
			stats = append(stats, fmt.Sprintf("%d个%s冲突", len(conflictScenes), T("common.scene")))
		}
		if len(conflictData) > 0 {
			stats = append(stats, fmt.Sprintf("%d个%s冲突", len(conflictData), T("common.data")))
		}
		if len(nonConflictTasks)+len(nonConflictScenes)+len(nonConflictData) > 0 {
			var importStats []string
			if len(nonConflictTasks) > 0 {
				importStats = append(importStats, fmt.Sprintf("%d个%s", len(nonConflictTasks), strings.TrimSuffix(strings.TrimSuffix(T("common.task_name"), "名称"), " Name")))
			}
			if len(nonConflictScenes) > 0 {
				importStats = append(importStats, fmt.Sprintf("%d个%s", len(nonConflictScenes), T("common.scene")))
			}
			if len(nonConflictData) > 0 {
				importStats = append(importStats, fmt.Sprintf("%d个%s", len(nonConflictData), T("common.data")))
			}
			htmlParts = append(htmlParts, fmt.Sprintf(`<div class="summary-bar">%s，可导入: %s</div>`, strings.Join(stats, "，"), strings.Join(importStats, "，")))
		} else {
			htmlParts = append(htmlParts, fmt.Sprintf(`<div class="summary-bar">%s，无可导入项</div>`, strings.Join(stats, "，")))
		}

		// 冲突列表标题
		htmlParts = append(htmlParts, `<div class="section-subtitle">冲突明细</div>`)

		for _, name := range conflictTasks {
			taskLabel := strings.TrimSuffix(strings.TrimSuffix(T("common.task_name"), "名称"), " Name")
			taskLabel = strings.TrimSpace(taskLabel)
			htmlParts = append(htmlParts, fmt.Sprintf(`<div class="conflict-item"><span class="type-tag">%s</span> %s</div>`, taskLabel, name))
		}
		for _, name := range conflictScenes {
			htmlParts = append(htmlParts, fmt.Sprintf(`<div class="conflict-item"><span class="type-tag">%s</span> %s</div>`, T("common.scene"), name))
		}
		for _, name := range conflictData {
			htmlParts = append(htmlParts, fmt.Sprintf(`<div class="conflict-item"><span class="type-tag">%s</span> %s</div>`, T("common.data"), name))
		}
		resp["conflicts_html"] = strings.Join(htmlParts, "")
	}

	// 可导入项
	importable := make(map[string][]string)
	if len(nonConflictTasks) > 0 {
		importable["任务"] = nonConflictTasks
	}
	if len(nonConflictScenes) > 0 {
		importable["场景"] = nonConflictScenes
	}
	if len(nonConflictData) > 0 {
		importable["数据"] = nonConflictData
	}
	resp["importable"] = importable

	// 为每个冲突项附带创建人信息，前端据此判断是否允许覆盖
	conflictWithCreator := make(map[string]map[string]string)
	for name, typ := range result.Conflicts {
		info := map[string]string{"type": typ}
		if creator, ok := result.ConflictCreators[name]; ok {
			info["creator"] = creator
		}
		conflictWithCreator[name] = info
	}
	resp["conflict_details"] = conflictWithCreator

	// 创建人不一致的冲突项列表，前端据此提醒用户谨慎覆盖
	var creatorMismatch []map[string]string
	for name, creator := range result.ConflictCreators {
		if creator != result.UserName {
			creatorMismatch = append(creatorMismatch, map[string]string{
				"name":    name,
				"type":    result.Conflicts[name],
				"creator": creator,
			})
		}
	}
	resp["creator_mismatch"] = creatorMismatch

	// 环境参数差异（仅同名值不同项）：HTML 供前端直接渲染，结构化数据供自定义展示
	if envDiffHTML := buildEnvMetaDiffHTML(result.EnvMetaDiff); envDiffHTML != "" {
		resp["env_meta_diff_html"] = envDiffHTML
	}
	if result.EnvMetaDiff != nil {
		resp["env_meta_diff"] = result.EnvMetaDiff
	}

	return resp
}

func getNonConflictItems(tasks []KTask, conflicts map[string]string) []string {
	var names []string
	for _, t := range tasks {
		if _, ok := conflicts[t.Name]; !ok {
			names = append(names, t.Name)
		}
	}
	return names
}

func getNonConflictPlaybookItems(playbooks []KPlaybook, conflicts map[string]string) []string {
	var names []string
	for _, p := range playbooks {
		if _, ok := conflicts[p.Name]; !ok {
			names = append(names, p.Name)
		}
	}
	return names
}

func getNonConflictDataItems(dataFiles []KData, conflicts map[string]string) []string {
	var names []string
	for _, d := range dataFiles {
		if _, ok := conflicts[d.FileName]; !ok {
			names = append(names, d.FileName)
		}
	}
	return names
}

// BuildConflictMsg 根据导入结果构造冲突/摘要消息
func BuildConflictMsg(result ImportResult) string {
	var sb strings.Builder

	conflictTasks := filterConflictsByType(result, "task")
	conflictScenes := filterConflictsByType(result, "scene")
	conflictData := filterConflictsByType(result, "data")
	countTasks := countNonConflict(result.Tasks, result.Conflicts)
	countScenes := countNonConflictPlaybooks(result.Playbooks, result.Conflicts)
	countData := countNonConflictData(result.DataFiles, result.Conflicts)

	if len(result.Conflicts) > 0 {
		sb.WriteString("⚠ ")
		sb.WriteString(T("schedule.import_conflict_title"))
		sb.WriteString("\n\n")

		if len(conflictTasks) > 0 {
			sb.WriteString("  ✗ ")
			sb.WriteString(fmt.Sprintf(T("schedule.import_conflict_detail"), T("common.task_name"), strings.Join(conflictTasks, ", ")))
			sb.WriteString("\n")
		}
		if len(conflictScenes) > 0 {
			sb.WriteString("  ✗ ")
			sb.WriteString(fmt.Sprintf(T("schedule.import_conflict_detail"), T("common.scene"), strings.Join(conflictScenes, ", ")))
			sb.WriteString("\n")
		}
		if len(conflictData) > 0 {
			sb.WriteString("  ✗ ")
			sb.WriteString(fmt.Sprintf(T("schedule.import_conflict_detail"), T("common.data"), strings.Join(conflictData, ", ")))
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
	}

	if countTasks+countScenes+countData > 0 {
		sb.WriteString("✓ 可导入:\n")
		if countTasks > 0 {
			sb.WriteString(fmt.Sprintf("  · %s: %d个\n", T("common.task_name"), countTasks))
		}
		if countScenes > 0 {
			sb.WriteString(fmt.Sprintf("  · %s: %d个\n", T("common.scene"), countScenes))
		}
		if countData > 0 {
			sb.WriteString(fmt.Sprintf("  · %s: %d个\n", T("common.data"), countData))
		}
		sb.WriteString("\n")
	} else if len(result.Conflicts) > 0 {
		sb.WriteString("(全部冲突，无可导入项)\n\n")
	}

	sb.WriteString(fmt.Sprintf("导入ID: %s\n", result.ImportId))
	sb.WriteString("\n")

	if len(result.Conflicts) > 0 {
		sb.WriteString("→ 请关闭本窗口，点击 [确认导入] 按钮\n")
		sb.WriteString("→ 选择 [跳过冲突项继续] 仅导入不冲突的项\n")
	} else {
		sb.WriteString("→ 请关闭本窗口，点击 [确认导入] 按钮完成导入\n")
	}

	return sb.String()
}

// extractZip 解压 ZIP 格式数据到目标目录
func extractZip(data []byte, destDir string) error {
	return extractBoundedZip(data, destDir, archiveMaxFiles, archiveMaxBytes)
}
func extractGzipTar(data []byte, destDir string) error {
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gr.Close()
	return extractTarReader(gr, destDir)
}
func extractRawTar(data []byte, destDir string) error {
	return extractTarReader(bytes.NewReader(data), destDir)
}
func extractTarReader(r io.Reader, destDir string) error {
	return extractBoundedTar(r, destDir, archiveMaxFiles, archiveMaxBytes)
}

func findFileInDir(dir, targetName string) string {
	var found string
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && info.Name() == targetName {
			found = path
		}
		return nil
	})
	return found
}

func collectDataFiles(dir string, result *[]string) {
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			*result = append(*result, path)
		}
		return nil
	})
}

// GetFileTypeBySuffix 根据文件扩展名返回 scene_data.file_type：
// 1=标准(.yaml/.yml/.json) 2=Python(.py) 3=Shell(.sh) 4=Bat(.bat) 5=JMeter(.jmx) 99=其他
func GetFileTypeBySuffix(suffix string) int {
	switch suffix {
	case ".yml", ".yaml", ".json":
		return 1
	case ".py":
		return 2
	case ".sh":
		return 3
	case ".bat":
		return 4
	case ".jmx":
		return 5
	default:
		return 99
	}
}

func filterConflictsByType(result ImportResult, typeName string) []string {
	var names []string
	for name, typ := range result.Conflicts {
		if typ == typeName {
			names = append(names, name)
		}
	}
	return names
}

func countNonConflict(tasks []KTask, conflicts map[string]string) int {
	count := 0
	for _, t := range tasks {
		if _, ok := conflicts[t.Name]; !ok {
			count++
		}
	}
	return count
}

func countNonConflictPlaybooks(playbooks []KPlaybook, conflicts map[string]string) int {
	count := 0
	for _, p := range playbooks {
		if _, ok := conflicts[p.Name]; !ok {
			count++
		}
	}
	return count
}

func countNonConflictData(dataFiles []KData, conflicts map[string]string) int {
	count := 0
	for _, d := range dataFiles {
		if _, ok := conflicts[d.FileName]; !ok {
			count++
		}
	}
	return count
}

// importedTaskProducts 保留新版包的任务产品；旧包仍回退到默认产品。
func importedTaskProducts(task KTask, fallback string) string {
	if task.ProductList != nil {
		return *task.ProductList
	}
	return fallback
}
