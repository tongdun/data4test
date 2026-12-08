package biz

import (
	"data4test/models"
	"encoding/json"
	"fmt"
	jsoniter "github.com/json-iterator/go"
	"gopkg.in/yaml.v2"
	"io/ioutil"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

func GetResultFilePath(src string) (dst string, err error) {
	var dirName, targetDirName string
	fileName := path.Base(src)

	b, num := IsStrEndWithTimeFormat(fileName)
	suffix := GetStrSuffix(fileName)

	if b {
		dirName = fileName[:len(fileName)-num-len(suffix)]
	} else {
		dirName = fileName[:len(fileName)-len(suffix)]
	}

	curTime := time.Now().Format("20060102_150405.999999999")

	switch strings.ToLower(suffix) {
	case ".yaml", ".yml", ".json":
		dst = fmt.Sprintf("%s/%s/%s_%s%s", HistoryBasePath, dirName, dirName, curTime, suffix)
	default:
		dst = fmt.Sprintf("%s/%s/%s_%s.log", HistoryBasePath, dirName, dirName, curTime)
	}

	targetDirName = fmt.Sprintf("%s/%s", HistoryBasePath, dirName)

	// 判断目录是否存在，若不存在，则自动新建
	_, err = os.Stat(targetDirName)
	if os.IsNotExist(err) {
		//mask := syscall.Umask(0)  // 后续根据系统不同做适配
		//defer syscall.Umask(mask)
		err = os.MkdirAll(targetDirName, 0755)
		if err != nil {
			Logger.Error("%s", err)
			return
		}
	}

	return
}

func GetSceneContent(fileName string) (sceneContent DataFile, err error) {
	var mode string
	if strings.HasSuffix(fileName, ".yml") {
		mode = "yaml"
	} else if strings.HasSuffix(fileName, ".json") {
		mode = "json"
	} else {
		err = fmt.Errorf(T("error.unsupported_given_file_type"), fileName)
		Logger.Error("%s", err)
		return
	}
	filePath := fmt.Sprintf("%s/%s", DataBasePath, fileName)

	content, err := ioutil.ReadFile(filePath)
	if err != nil {
		err = fmt.Errorf(T("error.check_file"), err, fileName)
		Logger.Error("%s", err)
		return
	}
	if mode == "json" {
		err = json.Unmarshal([]byte(content), &sceneContent)
	} else if mode == "yaml" {
		err = yaml.Unmarshal([]byte(content), &sceneContent)
	}

	if err != nil {
		err = fmt.Errorf(T("error.check_file"), err, fileName)
		Logger.Error("%s", err)
		return
	}
	return
}

func WriteDataResultByFile(userName, src, result, dst, product, source string, envType int, errIn error, taskId string) (err error) {
	var df DataFile
	var content []byte

	switch source {
	case "task":
		content, err = ioutil.ReadFile(dst)
	case "data", "playbook":
		content, err = ioutil.ReadFile(src)
	default:
		content, err = ioutil.ReadFile(dst)
	}

	if err != nil {
		Logger.Error("src: %s", src)
		Logger.Error("dst: %s", dst)
		Logger.Error("Error: %s", err)

	}

	tmps := strings.Split(src, ".")
	fileType := tmps[len(tmps)-1]

	var sceneDataRecord SceneDataRecord
	var apiStr string

	switch fileType {
	case "yml", "yaml":
		err = yaml.Unmarshal(content, &df)
	case "json":
		err = json.Unmarshal(content, &df)
	}

	if err != nil {
		Logger.Debug("content: %s", string(content))
		Logger.Error("%s", err)
	}

	switch fileType {
	case "yml", "yaml", "json":
		sceneDataRecord.ApiId = df.ApiId
		sceneDataRecord.App = df.Api.App
	default:
		var dbSD DbSceneData
		fileName := path.Base(src)
		models.Orm.Table("scene_data").Where("file_name = ?", fileName).Find(&dbSD)
		sceneDataRecord.ApiId = dbSD.ApiId
		sceneDataRecord.App = dbSD.App
	}

	apiStr = GetLastFileLink(dst)

	sceneDataRecord.Content = apiStr
	if len(df.Name) == 0 {
		dirName := GetHistoryDataDirName(path.Base(dst))
		sceneDataRecord.Name = dirName
	} else {
		sceneDataRecord.Name = df.Name
	}

	sceneDataRecord.Result = result
	sceneDataRecord.EnvType = envType
	sceneDataRecord.Product = product
	sceneDataRecord.UserName = userName
	sceneDataRecord.TaskId = taskId

	if errIn != nil {
		sceneDataRecord.FailReason = fmt.Sprintf("%s", errIn)
	}

	err = models.Orm.Table("scene_data_test_history").Create(sceneDataRecord).Error

	if err != nil {
		Logger.Error("%s", err)
	}

	return
}

func (apiModel ApiDataSaveModel) WriteDataFileHistoryResult(result, dst string, envType int, errIn error) (err error) {
	var sceneDataRecord SceneDataRecord

	dirName := GetHistoryDataDirName(path.Base(dst))

	apiStr := fmt.Sprintf("<a href=\"/admin/fm/history/preview?path=/%s/%s\">%s</a>", dirName, path.Base(dst), path.Base(dst))

	sceneDataRecord.Content = apiStr

	sceneDataRecord.Name = dirName
	sceneDataRecord.ApiId = fmt.Sprintf("%s_%s", apiModel.Method, apiModel.Path)
	sceneDataRecord.App = apiModel.App
	sceneDataRecord.Result = result
	sceneDataRecord.EnvType = envType
	sceneDataRecord.Product = apiModel.Product

	if errIn != nil {
		sceneDataRecord.FailReason = fmt.Sprintf("%s", errIn)
	}

	err = models.Orm.Table("scene_data_test_history").Create(sceneDataRecord).Error

	if err != nil {
		Logger.Error("%s", err)
	}

	return
}

func (apiModel HistorySaveModel) WriteDataFileHistoryResult(result, dst string, envType int, errIn error) (err error) {
	var sceneDataRecord SceneDataRecord

	dirName := GetHistoryDataDirName(path.Base(dst))

	apiStr := fmt.Sprintf("<a href=\"/admin/fm/history/preview?path=/%s/%s\">%s</a>", dirName, path.Base(dst), path.Base(dst))

	sceneDataRecord.Content = apiStr
	sceneDataRecord.Name = fmt.Sprintf("%s-%s-%s", apiModel.Module, apiModel.ApiDesc, apiModel.DataDesc)

	sceneDataRecord.ApiId = fmt.Sprintf("%s_%s", apiModel.Method, apiModel.Path)
	sceneDataRecord.App = apiModel.App
	sceneDataRecord.Result = result
	sceneDataRecord.EnvType = envType
	sceneDataRecord.Product = apiModel.Product

	if errIn != nil {
		sceneDataRecord.FailReason = fmt.Sprintf("%s", errIn)
	}

	err = models.Orm.Table("scene_data_test_history").Create(sceneDataRecord).Error

	if err != nil {
		Logger.Error("%s", err)
	}

	return
}

func WriteSceneDataResult(userName, id string, result, dst, product, source string, envType int, errIn error, taskId string) (err error) {
	var dbSceneData DbSceneData
	s, _ := strconv.Atoi(id)
	if source == "ai_data" {
		models.Orm.Table("ai_data").Where("id = ?", s).Find(&dbSceneData)
	} else {
		models.Orm.Table("scene_data").Where("id = ?", s).Find(&dbSceneData)
		if len(dbSceneData.ApiId) == 0 {
			return
		}
	}

	if len(result) == 0 {
		dbSceneData.Result = " "
	} else {
		dbSceneData.Result = result
	}

	if errIn != nil {
		dbSceneData.FailReason = fmt.Sprintf("%s", errIn)
	} else {
		dbSceneData.FailReason = " " // 用空字符串刷新数据结果
	}

	if source == "ai_data" {
		err = models.Orm.Table("ai_data").Where("id = ?", dbSceneData.Id).Update(&dbSceneData).Error
	} else {
		err = models.Orm.Table("scene_data").Where("id = ?", dbSceneData.Id).Update(&dbSceneData).Error
	}

	if err != nil {
		Logger.Error("%s", err)
		return
	}

	err = RecordDataHistory(userName, dst, product, source, envType, dbSceneData, taskId)

	return
}

func RunNonStandard(app, rawFilePath, content, logFilePath, product, source string, depOutVars map[string][]interface{}) (result, dst string, err error) {
	header := make(map[string]interface{})

	if len(product) > 0 {
		sceneEnvConfig, errTmp := GetEnvConfig(product, "")
		if errTmp != nil {
			Logger.Warning("%s", errTmp)
		}

		if depOutVars == nil {
			depOutVars = make(map[string][]interface{})
		}

		depOutVars["host"] = append(depOutVars["host"], sceneEnvConfig.Ip)
		depOutVars["protocol"] = append(depOutVars["protocol"], sceneEnvConfig.Protocol)

		if len(sceneEnvConfig.Auth) > 2 {
			err = json.Unmarshal([]byte(sceneEnvConfig.Auth), &header)
			if err != nil {
				Logger.Error("%s", err)
				return "fail", rawFilePath, err
			}

			for k, v := range header {
				depOutVars[k] = append(depOutVars[k], v)
			}
		}

		dbProductList, errTmp := GetProductInfo(product)
		if errTmp != nil {
			Logger.Error("%v", errTmp)
			return "fail", rawFilePath, errTmp
		}
		dbProduct := dbProductList[0]

		privateParameter := dbProduct.GetPrivateParameter()
		for k, v := range privateParameter {
			if _, ok := depOutVars[k]; !ok {
				depOutVars[k] = append(depOutVars[k], v)
			}
		}
	} else if len(app) > 0 {
		envConfig, err := GetEnvConfig("", app)
		if err != nil {
			Logger.Warning("%s", err)
		}

		depOutVars["host"] = append(depOutVars["host"], envConfig.Ip)
		depOutVars["protocol"] = append(depOutVars["protocol"], envConfig.Protocol)

		if len(envConfig.Auth) > 2 {
			err = json.Unmarshal([]byte(envConfig.Auth), &header)
			if err != nil {
				Logger.Error("%s", err)
				return "fail", rawFilePath, err
			}

			for k, v := range header {
				depOutVars[k] = append(depOutVars[k], v)
			}
		}
	}

	lang := GetRequestLangage(header)

	contentStr, notDefVars, falseCount, errTmp := GetIndexStr(lang, content, "", "", depOutVars)
	if falseCount > 0 {
		if errTmp != nil {
			err = fmt.Errorf(T("error.undefined_params_with_err_s"), errTmp, notDefVars)
		} else {
			err = fmt.Errorf(T("error.undefined_params_s"), notDefVars)
		}

		Logger.Error("%s", err)
		return "fail", rawFilePath, err
	}

	// 全部更新脚本的内容
	err2 := ioutil.WriteFile(rawFilePath, []byte(contentStr), 0644)
	if err2 != nil {
		Logger.Error("%s", err2)
		return "fail", rawFilePath, err2
	}

	var runEngine string
	suffix := GetStrSuffix(rawFilePath)
	runEngine, err = GetValueFromMapDef("scriptRunEngine", suffix)
	if err != nil {
		runEngine, err = GetScriptRunEngin(rawFilePath)
		if err != nil {
			return "fail", rawFilePath, err
		}
	}

	var outputStr, resultStr, newFilePath string
	strCommand := fmt.Sprintf("%s %s", runEngine, rawFilePath)
	outputStrTmp, errTmp0 := exec.Command(runEngine, rawFilePath).CombinedOutput()
	outputStr = string(outputStrTmp)
	if errTmp0 != nil {
		Logger.Info("cmd: %s", strCommand)
		Logger.Debug("output: \n%s", outputStr)
		Logger.Error("err: %s", errTmp0)
		if err != nil {
			err = fmt.Errorf("%s;%s%s", err, outputStr, errTmp0)
		} else {
			err = fmt.Errorf("%s%s", outputStr, errTmp0)
		}
	}

	switch source {
	case "historyContinue":
		if len(logFilePath) > 0 {
			dst = logFilePath
		}
	}

	if len(dst) == 0 {
		dstTmp, errTmp1 := GetResultFilePath(rawFilePath)
		if errTmp1 != nil {
			Logger.Error("%s", errTmp1)
			if err != nil {
				err = fmt.Errorf("%s; %s", err, errTmp1)
			} else {
				err = errTmp1
			}
		}
		dst = dstTmp
	}

	var errTmp2 error
	if err != nil {
		resultStrTmp := fmt.Sprintf("cmd: %s\nerr: %s", strCommand, err)
		resultStr = resultStrTmp
		errTmp2 = ioutil.WriteFile(dst, []byte(resultStr), 0644)
	} else {
		errTmp2 = ioutil.WriteFile(dst, []byte(outputStr), 0644)
	}

	if errTmp2 != nil {
		Logger.Debug("dst: %s", dst)
		Logger.Error("%s", errTmp2)
		if err != nil {
			err = fmt.Errorf("%s; %s", err, errTmp2)
		} else {
			err = errTmp2
		}
	}

	if err != nil {
		result = "fail"
	} else {
		result = "pass"
	}

	if source == "data" || source == "playbook" {
		prefix := GetHistoryDataDirName(path.Base(dst))
		suffix := GetStrSuffix(path.Base(dst))
		newFilePath = fmt.Sprintf("%s/%s%s", DataBasePath, prefix, suffix)

		var errTmp error
		if err != nil {
			errTmp = ioutil.WriteFile(newFilePath, []byte(resultStr), 0644) // 执行失败才记录log
		}

		if errTmp != nil {
			Logger.Error("%s", errTmp)
			if err != nil {
				err = fmt.Errorf("%v,%v", err, errTmp)
			} else {
				err = errTmp
			}
		}
	}

	return
}

func (df DataFile) RunStandard(product, filePath, mode, source, dataContent string, depOutVars map[string][]interface{}) (urlStr, headerStr, requestStr, responseStr, outputStr, result, dst string, err error) {
	if depOutVars == nil {
		depOutVars = make(map[string][]interface{})
	}

	//if len(df.Api.PreApi) > 0 && df.IsRunPreApis == "yes" {
	//	for _, preApiFile := range df.Api.PreApi {
	//		preFilePath := fmt.Sprintf("%s/%s", DataBasePath, preApiFile)
	//		Logger.Debug("开始执行前置用例: %v", preFilePath)
	//		result, dst, err = RunStandard(df.Api.App, preFilePath, product, source, depOutVars)
	//		if err != nil {
	//			Logger.Error("%s", err)
	//			return
	//		}
	//		if result == "fail" {
	//			return
	//		}
	//	}
	//}   // 功能待完善

	var envConfig EnvConfig
	//envConfig, _ = GetEnvConfig(df.Api.App, productName, appName"app")
	envConfig, _ = GetEnvConfig(product, df.Api.App)

	depOutVarsTmp, err1 := df.GetDepParams()
	if err1 != nil {
		Logger.Error("%s", err1)
		if err != nil {
			err = fmt.Errorf("%s;%s", err, err1)
		} else {
			err = err1
		}
	}

	for k, v := range depOutVarsTmp {
		if _, ok := depOutVars[k]; !ok {
			depOutVars[k] = v
		}
	}

	if len(product) > 0 {
		//sceneEnvConfig, errTmp := GetEnvConfig(product, "product")
		//if errTmp != nil {
		//	Logger.Warning("%s", errTmp)
		//}
		//envConfig.Ip = sceneEnvConfig.Ip
		//envConfig.Auth = sceneEnvConfig.Auth
		//envConfig.Product = product
		//envConfig.Protocol = sceneEnvConfig.Protocol

		dbProductList, err := GetProductInfo(product)
		dbProduct := dbProductList[0]
		if err != nil {
			Logger.Error("%v", err)
		}
		privateParameter := dbProduct.GetPrivateParameter()
		for k, v := range privateParameter {
			if _, ok := depOutVars[k]; !ok {
				depOutVars[k] = append(depOutVars[k], v)
			}
		}
	}

	dataFileHeader := CopyMapInterface(df.Single.Header)

	header, err := df.GetHeader(envConfig)
	df.Single.Header = header
	if err != nil {
		result = "fail"
		dst = df.writeFailResult(filePath, source, err)
		urlStr, headerStr, requestStr, responseStr, outputStr, _ = df.GetResponseStr()
		return
	}

	lang := GetDataLangage(dataFileHeader, header)

	var querys, bodys []map[string]interface{}
	var bodyList []interface{}
	var urls []string
	var rHeader map[string]interface{}

	if mode == "again" {
		urls = df.Urls
		if df.Api.Method == "get" && len(df.Request) > 0 {
			for _, item := range df.Request {
				queryDict := make(map[string]interface{})
				errTmp := json.Unmarshal([]byte(item), &queryDict)
				if errTmp != nil {
					Logger.Error("%v", errTmp)
				} else {
					querys = append(querys, queryDict)
				}
			}
		} else {
			if df.Single.BodyList != nil {
				errTmp := json.Unmarshal([]byte(df.Request[0]), &bodyList)
				if errTmp != nil {
					Logger.Error("%v", errTmp)
				}
			} else {
				for _, item := range df.Request {
					bodyDict := make(map[string]interface{})
					errTmp := json.Unmarshal([]byte(item), &bodyDict)
					if errTmp != nil {
						Logger.Error("%v", errTmp)
					} else {
						bodys = append(bodys, bodyDict)
					}
				}
			}
		}
	} else {
		_, errTmp := yaml.Marshal(df)
		if errTmp != nil {
			Logger.Error("%v", errTmp)
			err = errTmp
			result = "fail"
			dst = df.writeFailResult(filePath, source, err)
			urlStr, headerStr, requestStr, responseStr, outputStr, _ = df.GetResponseStr()
			return
		}
		contentStr, errTmp := GetAfterContent(lang, dataContent, depOutVars)
		if strings.Contains(contentStr, "is_var_strong_check: \"no\"") {
			Logger.Warning(T("warn.weak_param_check"), filePath)
			errTmp = nil
		}
		if errTmp != nil {
			Logger.Debug("afterContent:\n%s", contentStr)
			err = errTmp
			result = "fail"
			dst = df.writeFailResult(filePath, source, err)
			urlStr, headerStr, requestStr, responseStr, outputStr, _ = df.GetResponseStr()
			return
		}
		if strings.HasSuffix(filePath, ".json") {
			errTmp = json.Unmarshal([]byte(contentStr), &df)
		} else {
			errTmp = yaml.Unmarshal([]byte(contentStr), &df)
		}
		if errTmp != nil {
			Logger.Debug("\nrawContent: %s", dataContent)
			Logger.Debug("\nafterContent: %s", contentStr)
			Logger.Error("%v", errTmp)
			err = errTmp
			result = "fail"
			dst = df.writeFailResult(filePath, source, err)
			urlStr, headerStr, requestStr, responseStr, outputStr, _ = df.GetResponseStr()
			return
		}

		df.Single.Header = header
		urls, errTmp = df.GetUrl(envConfig)
		if errTmp != nil {
			Logger.Debug("fileName: %s", path.Base(filePath))
			Logger.Error("%v", errTmp)
			err = errTmp
			result = "fail"
			dst = df.writeFailResult(filePath, source, err)
			urlStr, headerStr, requestStr, responseStr, outputStr, _ = df.GetResponseStr()
			return
		}
		df.Urls = urls

		querys = df.GetQuery()

		bodys, bodyList = df.GetBody()
		rHeader = df.Single.RespHeader
	}

	// 后续可优化，有依赖和无依赖进行控制
	isOnly := df.IsOnlyGenerateMode() // 任一 action 设 trigger: only 时，只生成文件、不发起请求
	if isOnly {
		_ = df.CreateDataOrderByKey(lang, filePath, depOutVars) // only 模式同步执行，保证文件生成完再返回
	} else {
		go df.CreateDataOrderByKey(lang, filePath, depOutVars) // 无依赖，异步执行生成动作：create_xxx
	}
	_ = df.RecordDataOrderByKey(bodys)          // 有依赖，同步执行记录动作：record_xxx
	_ = df.ModifyFileWithData(lang, bodys)      // 有依赖，同步执行模板动作：modify_file
	err = df.UploadFileAction(lang, depOutVars) // 有依赖，同步执行上传动作：upload_sftp/upload_ftp（失败则终止并返回错误）
	if err == nil {
		err = df.ExecMysqlAction(lang, bodys, depOutVars) // 有依赖，同步执行 MySQL 动作：create_mysql_table/insert_mysql_data/truncate_mysql_table（失败则终止并返回错误）
	}
	_ = df.SetSleepActionByTrigger("before") // 请求前 sleep
	//Logger.Debug("执行请求")
	if err != nil {
		Logger.Error("%s", err)
		result = "fail"
		dst = df.writeFailResult(filePath, source, err)
		urlStr, headerStr, requestStr, responseStr, outputStr, _ = df.GetResponseStr()
		return
	}

	loopInterval, loopCount := df.ParseLoopAction()
	var loopDst string
	if loopCount > 1 {
		loopDst, _ = GetResultFilePath(filePath) // loop 多轮共用一个历史文件
	}
	var allRequest, allResponse, allTestResult, allFailReason []string
	var dstTmp string

	var respHeaderList []map[string]string
	var resList [][]byte
	var errs []error
	for attempt := 1; attempt <= loopCount; attempt++ {
		// 每轮重置，保证相互独立；但汇总到 all* 留存轮询过程
		respHeaderList, resList, errs = nil, nil, nil
		df.Request, df.Response = nil, nil
		df.TestResult, df.FailReason = nil, nil
		if loopCount > 1 {
			Logger.Info(T("info.loop_attempt"), attempt, loopCount)
		}

		if !isOnly {
			tag := 0
			if df.GetIsParallel() { //控制台过来的并发有bug
				wg := sync.WaitGroup{}
				for _, url := range urls {
					if len(querys) > 0 {
						for _, data := range querys {
							dJson, _ := json.Marshal(data)
							if tag == 0 {
								df.Request = []string{string(dJson)}
							} else {
								df.Request = append(df.Request, string(dJson))
							}
							tag++
							wg.Add(1)
							go func(method, url string, data map[string]interface{}, header map[string]interface{}) {
								defer wg.Add(-1)
								respHeader, res, err := RunHttp(method, url, data, header, rHeader)
								resList = append(resList, res)
								respHeaderList = append(respHeaderList, respHeader)
								df.Response = append(df.Response, string(res))
								errs = append(errs, err)
							}(df.Api.Method, url, data, header)
						}
					} else if len(bodys) > 0 || len(bodyList) > 0 {
						if len(bodyList) > 0 {
							if len(bodyList) > 0 {
								var jsonNew = jsoniter.ConfigCompatibleWithStandardLibrary
								readerNew, _ := jsonNew.Marshal(&bodyList)
								df.Request = []string{string(readerNew)}
								res, err := RunHttpJsonList(df.Api.Method, url, bodyList, header)
								if err != nil {
									Logger.Debug("%s", err)
								}
								resList = append(resList, res)
								df.Response = append(df.Response, string(res))
								errs = append(errs, err)
							}
						} else {
							wg.Add(len(bodys)) // 一次把全部需要等待的任务加上
							for _, data := range bodys {
								dJson, _ := json.Marshal(data)
								if tag == 0 {
									df.Request = []string{string(dJson)}
								} else {
									df.Request = append(df.Request, string(dJson))
								}
								tag++
								//wg.Add(1)  // 定时任务执行过程中，会概率性发生panic
								go func(method, url string, data map[string]interface{}, header map[string]interface{}) {
									defer wg.Add(-1)
									respHeader, res, err := RunHttp(method, url, data, header, rHeader)
									respHeaderList = append(respHeaderList, respHeader)
									resList = append(resList, res)
									df.Response = append(df.Response, string(res))
									errs = append(errs, err)
								}(df.Api.Method, url, data, header)
							}
						}
					} else {
						df.Request = []string{} // 没有请求参数，默认置空
						wg.Add(1)
						go func(method, url string, header map[string]interface{}) {
							respHeader, res, err := RunHttp(method, url, nil, header, rHeader)
							respHeaderList = append(respHeaderList, respHeader)
							resList = append(resList, res)
							df.Response = append(df.Response, string(res))
							errs = append(errs, err)
						}(df.Api.Method, url, header)
					}
					wg.Wait()
				}
			} else {
				for _, url := range urls {
					if len(querys) > 0 {
						for _, data := range querys {
							var tUrl string
							dJson, _ := json.Marshal(data)
							if tag == 0 {
								df.Request = []string{string(dJson)}
							} else {
								df.Request = append(df.Request, string(dJson))
							}
							tag++
							if df.Api.Method == "delete" {
								subTag := 0
								for k, v := range data {
									strV := Interface2Str(v)
									if subTag == 0 {
										tUrl = fmt.Sprintf("%s?%s=%s", url, k, strV)
									} else {
										tUrl = fmt.Sprintf("%s&%s=%s", tUrl, k, strV)
									}
									subTag++
								}
								respHeader, res, err := RunHttp(df.Api.Method, tUrl, nil, header, rHeader)
								respHeaderList = append(respHeaderList, respHeader)
								resList = append(resList, res)
								df.Response = append(df.Response, string(res))
								errs = append(errs, err)
							} else {
								respHeader, res, err := RunHttp(df.Api.Method, url, data, header, rHeader)
								respHeaderList = append(respHeaderList, respHeader)
								resList = append(resList, res)
								df.Response = append(df.Response, string(res))
								errs = append(errs, err)
							}
							_ = df.SetSleepActionByTrigger("after")
						}
					} else if len(bodys) > 0 || len(bodyList) > 0 {
						if len(bodyList) > 0 {
							if len(bodyList) > 0 {
								var jsonNew = jsoniter.ConfigCompatibleWithStandardLibrary
								readerNew, _ := jsonNew.Marshal(&bodyList)
								df.Request = []string{string(readerNew)}
								res, err := RunHttpJsonList(df.Api.Method, url, bodyList, header)
								if err != nil {
									Logger.Debug("%s", err)
								}
								resList = append(resList, res)
								df.Response = append(df.Response, string(res))
								errs = append(errs, err)
							}
						} else {
							for _, data := range bodys {
								var dJson []byte
								dJson, errTmp := json.Marshal(data)
								if errTmp != nil {
									var jsonNew = jsoniter.ConfigCompatibleWithStandardLibrary
									dJsonTmp, err2 := jsonNew.Marshal(&data)
									if err2 != nil {
										Logger.Error("%s", err2)
										err = err2
										return
									}
									dJson = dJsonTmp
								}
								if tag == 0 {
									df.Request = []string{string(dJson)}
								} else {
									df.Request = append(df.Request, string(dJson))
								}
								tag++
								respHeader, res, err := RunHttp(df.Api.Method, url, data, header, rHeader)
								respHeaderList = append(respHeaderList, respHeader)
								resList = append(resList, res)
								df.Response = append(df.Response, string(res))
								errs = append(errs, err)
								_ = df.SetSleepActionByTrigger("after")
							}
						}
					} else {
						df.Request = []string{} // 当只有路由时，请求数据默认设置为空
						respHeader, res, err := RunHttp(df.Api.Method, url, nil, header, rHeader)
						if err != nil {
							Logger.Error("%s", err)
						}
						respHeaderList = append(respHeaderList, respHeader)
						resList = append(resList, res)
						df.Response = append(df.Response, string(res))
						errs = append(errs, err)
						_ = df.SetSleepActionByTrigger("after")
					}
				}
			}
		} else {
			//Logger.Info(T("info.only_generate_file"), filePath)
		}

		result, dstTmp, df.Output, err = df.GetResult(source, filePath, product, respHeaderList, resList, depOutVars, errs, loopCount <= 1)

		allRequest = append(allRequest, df.Request...)
		allResponse = append(allResponse, df.Response...)
		allTestResult = append(allTestResult, df.TestResult...)
		allFailReason = append(allFailReason, df.FailReason...)

		if result == "pass" {
			break
		}
		if attempt < loopCount && loopInterval > 0 {
			time.Sleep(time.Duration(loopInterval) * time.Second)
		}
	}

	df.Request, df.Response = allRequest, allResponse
	df.TestResult, df.FailReason = allTestResult, allFailReason

	if loopCount > 1 {
		df.writeResultFile(loopDst, filePath, source)
		dst = loopDst
	} else {
		dst = dstTmp
	}

	if result != "pass" {
		for _, item := range errs {
			if item != nil {
				if err != nil {
					err = fmt.Errorf("%s; %s", err, item)
				} else {
					err = fmt.Errorf("%s", item)
				}
			}
		}
	}

	urlStr, headerStr, requestStr, responseStr, outputStr, _ = df.GetResponseStr()

	return
}

func (dbData CommonDataBase) RunDataFile(filePath, product, source string, depOutVars map[string][]interface{}) (result, dst string, err error) {

	var mode string
	if source == "historyAgain" {
		mode = "again"
	}

	switch dbData.FileType {
	case 2, 3, 4, 5, 99:
		var logFilePath string
		if strings.HasSuffix(filePath, ".log") {
			logFilePath = filePath
		}
		rawFilePath := GetNoStandardFilePath(filePath)
		result, dst, err = RunNonStandard(dbData.App, rawFilePath, dbData.Content, logFilePath, product, source, depOutVars)
	default:
		var df DataFile
		if strings.HasSuffix(filePath, ".json") {
			err = json.Unmarshal([]byte(dbData.Content), &df)
		} else {
			err = yaml.Unmarshal([]byte(dbData.Content), &df)
		}

		if err != nil {
			Logger.Debug("filePath: %s", filePath)
			Logger.Debug("content:\n%s", dbData.Content)
			Logger.Error("%s", err)
			return
		}

		if len(dbData.App) > 0 {
			df.Api.App = dbData.App
		}

		_, _, _, _, _, result, dst, err = df.RunStandard(product, filePath, mode, source, dbData.Content, depOutVars)

	}

	return
}

func RepeatRunDataFile(userName, id, product, source, taskId string) (err error) {
	var concurrentErrors concurrentRunErrors
	dataInfo, appInfo, filePath, err := GetRunTimeData(id, source)
	var envType, maxThreadNum int
	var isThread string
	if len(product) > 0 {
		productList, _ := GetProductInfo(product)
		productTaskInfo := productList[0]
		envType = productTaskInfo.EnvType
		isThread = productTaskInfo.Threading
		maxThreadNum = productTaskInfo.ThreadNumber
	} else {
		envType = 2
		isThread = appInfo.Threading
		maxThreadNum = appInfo.MaxThreadNum
	}

	if err != nil {
		Logger.Error("%s", err)
		return
	}

	// 数据执行为多次性时，自动生成任务，方便管理  //功能先屏蔽
	//if runNum > 10 && mode != "task"{
	//	err = AutoCreateSchedule(id, "data")
	//	return
	//}

	if dataInfo.RunTime == 0 {
		err = fmt.Errorf(T("error.run_time_zero"), dataInfo.RunTime)
		Logger.Warning("%s", err)
		return
	}

	if isThread == "yes" && dataInfo.RunTime > 1 && maxThreadNum > 1 {
		if dataInfo.RunTime > maxThreadNum {
			loopNum := dataInfo.RunTime/maxThreadNum + 1
			count := 1
			Logger.Info(T("info.total_run_count"), dataInfo.RunTime)
			for i := 0; i < loopNum; i++ {
				Logger.Info(T("info.concurrent_mode"), maxThreadNum, loopNum, i+1)
				wg := sync.WaitGroup{}
				for j := 0; j < maxThreadNum; j++ {
					if count > dataInfo.RunTime {
						break
					}
					wg.Add(1)

					go func(dbData DbSceneData, taskId string) {
						defer wg.Done()
						defer func() {
							if recovered := recover(); recovered != nil {
								concurrentErrors.add(fmt.Errorf("data execution panic: %v", recovered))
							}
						}()
						result, dst, err1 := dbData.RunDataFile(filePath, product, source, nil)
						if err1 != nil {
							concurrentErrors.add(err1)
							concurrentErrors.add(WriteSceneDataResult(userName, id, result, dst, product, source, envType, err1, taskId))
							return
						}
						concurrentErrors.add(WriteSceneDataResult(userName, id, result, dst, product, source, envType, err1, taskId))
					}(dataInfo, taskId)
					count++
				}
				wg.Wait()
				err = concurrentErrors.get()
			}
		} else {
			wg := sync.WaitGroup{}
			Logger.Info(T("info.total_run_count"), dataInfo.RunTime)
			for i := 0; i < dataInfo.RunTime; i++ {
				wg.Add(1)
				go func(dbData DbSceneData) {
					defer wg.Done()
					defer func() {
						if recovered := recover(); recovered != nil {
							concurrentErrors.add(fmt.Errorf("data execution panic: %v", recovered))
						}
					}()
					result, dst, err1 := dbData.RunDataFile(filePath, product, source, nil)
					if err1 != nil {
						concurrentErrors.add(err1)
						concurrentErrors.add(WriteSceneDataResult(userName, id, result, dst, product, source, envType, err1, taskId))
						return
					}
					concurrentErrors.add(WriteSceneDataResult(userName, id, result, dst, product, source, envType, err1, taskId))
				}(dataInfo)
			}
			wg.Wait()
			err = concurrentErrors.get()
		}
	} else {
		for i := 0; i < dataInfo.RunTime; i++ {
			if i > 0 {
				Logger.Info(T("info.serial_mode"), i+1)
			}

			result, dst, err1 := dataInfo.RunDataFile(filePath, product, source, nil)
			if err1 != nil {
				Logger.Error("\n%s", err1)
				err = err1
			}

			err2 := WriteSceneDataResult(userName, id, result, dst, product, source, envType, err1, taskId)
			if err2 != nil {
				Logger.Error("%s", err2)
				if err != nil {
					err = fmt.Errorf("%v; %v", err, err2)
				} else {
					err = err2
				}
				return
			}

			if result != "pass" {
				// 保留原始错误（如 401 鉴权失败），仅在无错误时才用执行结果填充
				if err == nil {
					err = fmt.Errorf("test %s", result)
				}
				return
			}
		}

	}

	return
}

func RunSceneDataOnce(userName, id, product, source, taskId string) (err error) {
	dataInfo, _, filePath, err := GetRunTimeData(id, source)
	var envType int
	if len(product) > 0 {
		productList, _ := GetProductInfo(product)
		productTaskInfo := productList[0]
		envType = productTaskInfo.EnvType
	} else {
		envType = 2
	}
	if err != nil {
		Logger.Error("%s", err)
		return
	}

	if dataInfo.RunTime == 0 {
		err = fmt.Errorf(T("error.run_time_zero"), dataInfo.RunTime)
		Logger.Warning("%s", err)
		return
	}
	//app, filePath, err := GetFilePath(id, source)
	//if err != nil {
	//	Logger.Error("%s", err)
	//	return
	//}

	//result, dst, err1 := RunDataFile(app, filePath, product, source, nil)
	result, dst, err1 := dataInfo.RunDataFile(filePath, product, source, nil)
	if err1 != nil {
		Logger.Error("\n%s", err1)
		err = err1
	}
	err = WriteSceneDataResult(userName, id, result, dst, product, source, envType, err1, taskId)
	if err != nil {
		Logger.Error("%s", err)
		return
	}

	if result != "pass" {
		err = fmt.Errorf("test %v", result)
		return
	}

	return
}

func (df DataFile) GetIsParallel() (b bool) {
	if df.IsParallel == "yes" {
		b = true
	} else {
		b = false
	}
	return
}

func (df DataFile) GetIsRunPreApis() (b bool) {
	if value := df.IsRunPreApis; value == "yes" {
		b = true
	} else {
		b = false
	}
	return
}

func (df DataFile) GetIsRunPostApis() (b bool) {
	if value := df.IsRunPostApis; value == "yes" {
		b = true
	} else {
		b = false
	}
	return
}

func GetCommonHeader(envConfig EnvConfig) (header map[string]interface{}, err error) {
	header = make(map[string]interface{})
	if len(envConfig.Auth) != 0 {
		strTmp := GetStrFromHtml(envConfig.Auth)
		err = json.Unmarshal([]byte(strTmp), &header)
		if err != nil {
			Logger.Error(T("error.parse_header_error"), err)
			return
		}
	}

	return
}

func (df DataFile) GetHeader(envConfig EnvConfig) (header map[string]interface{}, err error) {
	header = make(map[string]interface{})
	headerData := CopyMapInterface(df.Single.Header)

	headerEnv, err := GetCommonHeader(envConfig)

	if df.IsUseEnvConfig == "yes" {
		header = headerEnv
		for k, v := range headerData {
			if _, ok := header[k]; !ok {
				header[k] = v
			}

			if k == "Content-Type" {
				header[k] = v
			}
		}
	} else {
		header = headerData
		for k, v := range headerEnv {
			if _, ok := header[k]; !ok {
				header[k] = v
			}
		}
	}

	return
}

func (df DataFile) GetUrl(envConfig EnvConfig) (rawUrls []string, err error) {
	var rawUrl string
	envInfo := []string{envConfig.Protocol, "://", envConfig.Ip, envConfig.Prepath, df.Api.Path}
	sceneInfo := []string{df.Env.Protocol, "://", df.Env.Host, df.Env.Prepath, df.Api.Path}
	tag := 0
	for i := 0; i < 5; i++ {
		if df.IsUseEnvConfig == "no" { //不使用公共环境，自身数据文件配置优先级高
			if len(sceneInfo[i]) > 0 {
				rawUrl = rawUrl + sceneInfo[i]
			} else if len(envInfo[i]) > 0 {
				rawUrl = rawUrl + envInfo[i]
			} else {
				if i != 3 { //允许未设置公共路径
					tag++
				}
			}
		} else { //使用公共环境，公共配置优先级高
			if len(envInfo[i]) > 0 {
				rawUrl = rawUrl + envInfo[i]
			} else if len(sceneInfo[i]) > 0 {
				rawUrl = rawUrl + sceneInfo[i]
			} else {
				if i != 3 { //允许未设置公共路径
					tag++
				}
			}
		}
	}

	if tag != 0 {
		err1 := fmt.Errorf(T("error.env_info_incomplete"), rawUrl)
		Logger.Debug("appEnvWithDataEnv: %v", envInfo)
		Logger.Debug("playbookEnvWithDataEnv: %v", sceneInfo)
		err = err1
		return
	}

	if strings.Contains(rawUrl, "{") {
		if df.Single.Path == nil && df.Multi.Path == nil {
			err = fmt.Errorf(T("error.path_var_undefined"))
			return
		}
		pathVarsReg := regexp.MustCompile(`{[[:alpha:]]+}`)
		var pathVars []string
		pathVars = pathVarsReg.FindAllString(rawUrl, -1)
		for _, v := range pathVars {
			str1 := v[1 : len(v)-1]
			var tag int
			tag = 0
			if value, ok := df.Single.Path[str1]; ok {
				valueStr := Interface2Str(value)
				rawUrl = strings.Replace(rawUrl, v, valueStr, -1)
				tag = tag + 1
			}

			if values, ok := df.Multi.Path[str1]; ok {
				for _, value := range values {
					valueStr := Interface2Str(value)
					rawUrl = strings.Replace(rawUrl, v, valueStr, -1)
				}
				tag = tag + 1
			}

			if tag == 0 {
				err = fmt.Errorf(T("error.path_var_not_found"), v)
				return
			}
		}
		rawUrls = append(rawUrls, rawUrl)
	} else {
		rawUrls = append(rawUrls, rawUrl)
	}

	return
}

func (df DataFile) GetQuery() (querys []map[string]interface{}) {
	var query map[string]interface{}
	query = make(map[string]interface{})

	if len(df.Single.Query) > 0 {
		for k, v := range df.Single.Query {
			query[k] = v
		}
	}

	if len(df.Multi.Query) > 0 {
		minLen := GetSliceMinLen(df.Multi.Query)
		for i := 0; i < minLen; i++ {
			for k, v := range df.Multi.Query {
				query[k] = v[i]
			}
			queryTmp := CopyMap(query)
			querys = append(querys, queryTmp)
		}
	} else {
		if len(query) > 0 {
			querys = append(querys, query)
		}
	}

	return
}

func (df DataFile) GetBody() (bodys []map[string]interface{}, bodyAfterList []interface{}) {
	if df.Api.Method == "get" {
		return
	}

	if df.Single.BodyList != nil { // 当bodyList与body同时有值时，bodyList优先级更高
		bodyAfterList = make([]interface{}, 0, len(df.Single.BodyList))
		bodyAfterList = df.Single.BodyList
	} else {
		var body map[string]interface{}
		if df.Single.Body != nil {
			body = CopyMap(df.Single.Body)
		}
		if len(df.Multi.Body) > 0 {
			minLen := GetSliceMinLen(df.Multi.Body)
			for i := 0; i < minLen; i++ {
				for k, v := range df.Multi.Body {
					body[k] = v[i]
				}
				bodyTmp := CopyMap(body)
				bodys = append(bodys, bodyTmp)
			}
		} else {
			if len(body) > 0 {
				bodys = append(bodys, body)
			}
		}
	}
	return
}

func (df DataFile) CreateActionData() (err error) {
	if len(df.Action) > 0 {
		fileName := ""
		dataCount := 0
		//Logger.Debug("开始生成文件")
		for _, item := range df.Action {
			if item.Type == "create_csv" {
				tmpValue := Interface2Str(item.Value)
				strList := strings.Split(tmpValue, ":")
				if len(strList) == 0 {
					err = fmt.Errorf(T("error.create_csv_undefined"))
					return
				}
				if !strings.Contains(strList[0], ".csv") {
					fileName = fmt.Sprintf("%s.csv", strList[0])
				} else {
					fileName = strList[0]
				}

				if len(strList) >= 2 {
					dataCount, _ = strconv.Atoi(strList[1])
				} else {
					dataCount = 100
				}
				break
			}
		}

		if dataCount > 0 {
			filePath := fmt.Sprintf("%s/%s", UploadBasePath, fileName)
			var keyList []string
			Logger.Debug("dataCount: %v", dataCount)
			for i := 0; i < dataCount; i++ {
				bodys, _ := df.GetBody()
				if i == 0 {
					for index, item := range bodys {
						keyStr := ""
						valueStr := ""
						for k, v := range item {
							keyList = append(keyList, k)
							if len(keyStr) == 0 {
								keyStr = fmt.Sprintf("%v", k)
								valueStr = fmt.Sprintf("%v", v)
							} else {
								keyStr = fmt.Sprintf("%s,%v", keyStr, k)
								valueStr = fmt.Sprintf("%s,%v", valueStr, v)
							}
						}
						if index == 0 {
							_ = WriteDataInCommonFile(filePath, keyStr)
							_ = WriteDataInCommonFile(filePath, valueStr)
						} else {
							_ = WriteDataInCommonFile(filePath, valueStr)
						}

					}
				} else {
					for _, item := range bodys {
						valueStr := ""
						for _, key := range keyList {
							if len(valueStr) == 0 {
								valueStr = fmt.Sprintf("%v", item[key])
							} else {
								valueStr = fmt.Sprintf("%s,%v", valueStr, item[key])
							}
						}
						_ = WriteDataInCommonFile(filePath, valueStr)

					}
				}
			}
		}
	}

	if len(df.Action) > 0 {
		fileName := ""
		dataCount := 0
		for _, item := range df.Action {
			if item.Type == "create_excel" || item.Type == "create_xls" || item.Type == "create_xlsx" {
				tmpValue := Interface2Str(item.Value)
				strList := strings.Split(tmpValue, ":")
				if len(strList) == 0 {
					err = fmt.Errorf(T("error.create_excel_undefined"))
					return
				}
				if !strings.Contains(strList[0], ".xlsx") {
					fileName = fmt.Sprintf("%s.xlsx", strList[0])
				} else {
					fileName = strList[0]
				}

				if len(strList) >= 2 {
					dataCount, _ = strconv.Atoi(strList[1])
				} else {
					dataCount = 100
				}
				break
			}
		}

		if dataCount > 0 {
			filePath := fmt.Sprintf("%s/%s", UploadBasePath, fileName)
			var keyList []string
			Logger.Debug("dataCount: %v", dataCount)
			for i := 0; i < dataCount; i++ {
				bodys, _ := df.GetBody()
				if i == 0 {
					for _, item := range bodys {
						var valueList []string
						for k, v := range item {
							keyList = append(keyList, k)
							vStr := Interface2Str(v)
							valueList = append(valueList, vStr)
						}
						_ = WriteDataInXls(filePath, keyList)
						_ = WriteDataInXls(filePath, valueList)
					}
				} else {
					for _, item := range bodys {
						var valueList []string
						for _, key := range keyList {
							vStr := Interface2Str(item[key])
							valueList = append(valueList, vStr)
						}
						_ = WriteDataInXls(filePath, valueList)
					}
				}
			}
		}
		//Logger.Debug("结束生成文件")
	}

	if len(df.Action) > 0 {
		fileName := ""
		dataCount := 0
		for _, item := range df.Action {
			if item.Type == "create_excel" || item.Type == "create_xls" || item.Type == "create_xlsx" {
				tmpValue := Interface2Str(item.Value)
				strList := strings.Split(tmpValue, ":")
				if len(strList) == 0 {
					err = fmt.Errorf(T("error.create_excel_undefined"))
					return
				}
				if !strings.Contains(strList[0], ".xlsx") {
					fileName = fmt.Sprintf("%s.xlsx", strList[0])
				} else {
					fileName = strList[0]
				}

				if len(strList) >= 2 {
					dataCount, _ = strconv.Atoi(strList[1])
				} else {
					dataCount = 100
				}
				break
			}
		}

		if dataCount > 0 {
			filePath := fmt.Sprintf("%s/%s", UploadBasePath, fileName)
			var keyList []string
			Logger.Debug("dataCount: %v", dataCount)
			for i := 0; i < dataCount; i++ {
				bodys, _ := df.GetBody()
				if i == 0 {
					for _, item := range bodys {
						var valueList []string
						for k, v := range item {
							keyList = append(keyList, k)
							vStr := Interface2Str(v)
							valueList = append(valueList, vStr)
						}
						_ = WriteDataInXls(filePath, keyList)
						_ = WriteDataInXls(filePath, valueList)
					}
				} else {
					for _, item := range bodys {
						var valueList []string
						for _, key := range keyList {
							vStr := Interface2Str(item[key])
							valueList = append(valueList, vStr)
						}
						_ = WriteDataInXls(filePath, valueList)
					}
				}
			}
		}
		//Logger.Debug("结束生成文件")
	}

	return
}

func (df DataFile) GetDepParams() (depOutDict map[string][]interface{}, err error) {
	depOutDict = make(map[string][]interface{})
	var tmpDict map[string][]interface{}
	tmpDict = make(map[string][]interface{})
	var fileNames []string

	fileNames = append(df.Api.ParamApis, df.Api.PreApi...)

	if len(fileNames) > 0 {
		for _, fileName := range fileNames {
			sceneContent, err1 := GetSceneContent(fileName)
			if err1 != nil {
				err = err1
				Logger.Error("%s", err)
				return
			}
			tmpDict = CopyMapList(sceneContent.Output)
			for k, v := range tmpDict {
				depOutDict[k] = v
			}
		}
	} // else {   // 提示信息暂且不展示
	//	Logger.Warning("如需其他API 提供关联参数，请先关联前置API(pre_apis)或关联API参数(para_apis)")
	//}

	return
}

func (df *DataFile) GetResult(source, filePath, product string, respHeaderList []map[string]string, res [][]byte, inOutPutDict map[string][]interface{}, errs []error, writeFile bool) (result, dst string, outputDict map[string][]interface{}, err error) {
	outputDict = make(map[string][]interface{})
	authUpdates := make(map[string]string)
	privateParamUpdates := make(map[string]interface{})
	isPass := 0
	dst, err = GetResultFilePath(filePath)
	if err != nil {
		Logger.Error(T("error.get_target_dir"), err)
		return
	}

	for i := 0; i < len(res); i++ {
		inIsPass := 0
		if i == 0 {
			df.Response = []string{string(res[i])}
			// 请求时有返回 Error 信息，结果设置为失败，不再走后续流程
			if len(errs) > i {
				if errs[i] != nil {
					df.TestResult = []string{"fail"}
					isPass++
					if err != nil {
						err = fmt.Errorf("%v,%v", err, errs[i])
					} else {
						err = errs[i]
					}
					failReasonStr := fmt.Sprintf("%v", err)
					df.FailReason = []string{failReasonStr}
					continue
				}
			}
		} else {
			df.Response = append(df.Response, string(res[i]))
			if len(errs) > i {
				if errs[i] != nil {
					if err != nil {
						err = fmt.Errorf("%v,%v", err, errs[i])
					} else {
						err = errs[i]
					}
					failReason := fmt.Sprintf("%v", err)

					if len(df.TestResult) < i+1 {
						df.TestResult = append(df.TestResult, "fail")
						df.FailReason = append(df.FailReason, failReason)
					} else {
						df.TestResult[i] = "fail"
						df.FailReason[i] = failReason
					}
					isPass++
					continue
				}
			}
		}

		// 未设置断言时，结果设置为成功，不再走后续流程
		if len(df.Assert) == 0 {
			if i == 0 {
				df.TestResult = []string{"pass"}
				df.FailReason = []string{""}
			} else {
				df.TestResult = append(df.TestResult, "pass")
				df.FailReason = append(df.FailReason, "")
			}
			continue
		}

		for _, assert := range df.Assert {
			aType := assert.Type
			// 若返回断言已经失败了，不再进行output动作
			if inIsPass != 0 && (aType == "output" || aType == "output_re" || aType == "output2auth" || aType == "output2env") {
				continue
			}

			if assert.Source == "raw" || assert.Source == "ResponseBody" {
				err1 := assert.AssertValueCompare(string(res[i]))
				if err1 != nil {
					Logger.Error("\n%v", err1)
					if err != nil {
						err = fmt.Errorf("%s\n%s", err, err1)
					} else {
						err = err1
					}
					failReason := fmt.Sprintf("%v", err)
					if len(df.TestResult) < i+1 {
						df.TestResult = append(df.TestResult, "fail")
						df.FailReason = append(df.FailReason, failReason)
					} else {
						df.TestResult[i] = "fail"
						df.FailReason[i] = failReason
					}
					isPass++
					inIsPass++
					continue // 遇到失败，进入下一个断言值的校对
				}
			} else if strings.HasPrefix(assert.Source, "File:") || strings.HasPrefix(assert.Source, "FILE:") {
				targetList, errTmp := assert.GetValueFromFile(df.Response[i])
				if errTmp != nil {
					Logger.Error("%v", errTmp)
					if err != nil {
						err = fmt.Errorf("%v;%v", err, errTmp)
					} else {
						err = errTmp
					}
					failReason := fmt.Sprintf("%v", err)
					if len(df.TestResult) < i+1 {
						df.TestResult = append(df.TestResult, "fail")
						df.FailReason = append(df.FailReason, failReason)
					} else {
						df.TestResult[i] = "fail"
						df.FailReason[i] = failReason
					}
					isPass++
					continue
				}

				switch aType {
				case "output", "output_re", "output2auth", "output2env":
					rawValue := Interface2Str(assert.Value)
					k := rawValue
					if aType == "output2auth" {
						k, _ = ParseOutput2AuthValue(rawValue)
					}
					for _, item := range targetList {
						outputDict[k] = append(outputDict[k], item)
					}
					// output2auth: 从文件提取值后更新 product auth
					if aType == "output2auth" && len(product) > 0 {
						if vals, ok := outputDict[k]; ok && len(vals) > 0 {
							authKey, valueTemplate := ParseOutput2AuthValue(rawValue)
							strValue := Interface2Str(vals[len(vals)-1])
							finalValue := FormatOutput2AuthValue(valueTemplate, authKey, strValue)
							authUpdates[authKey] = finalValue
						}
					}
					// output2env: 从文件提取值后更新产品专用参数
					if aType == "output2env" && len(product) > 0 {
						if vals, ok := outputDict[k]; ok && len(vals) > 0 {
							privateParamUpdates[k] = vals[len(vals)-1]
						}
					}
				default:
					for _, item := range targetList {
						vStr := Interface2Str(item)
						errTmp = assert.AssertValueCompare(vStr)
						if errTmp != nil {
							Logger.Error("\n%v", errTmp)
							if err != nil {
								err = fmt.Errorf("%v;%v", err, errTmp)
							} else {
								err = errTmp
							}
						}
					}

					if err != nil {
						failReason := fmt.Sprintf("%v", err)

						if len(df.TestResult) < i+1 {
							df.TestResult = append(df.TestResult, "fail")
							df.FailReason = append(df.FailReason, failReason)
						} else {
							df.TestResult[i] = "fail"
							if len(df.FailReason) < i+1 {
								df.FailReason = append(df.FailReason, failReason)
							} else {
								df.FailReason[i] = failReason
							}
						}
						isPass++
						continue
					}
				}
			} else if strings.HasPrefix(assert.Source, "ResponseHeader:") {
				tmpList := strings.Split(assert.Source, ":")
				var keyName string
				if len(tmpList) >= 2 {
					if assert.Type == "output_re" {
						var reMatchStr string
						reMatchStr = tmpList[1]
						var assertTmp SceneAssert
						assertTmp.Source = reMatchStr
						assertTmp.Value = assert.Value
						assertTmp.Type = assert.Type
						jsonString, errTmp := json.Marshal(respHeaderList[i])
						if errTmp != nil {
							fmt.Println("Error marshaling map to JSON:", errTmp)
							err = errTmp
							return
						}
						keyName, values, err := assertTmp.GetOutputRe([]byte(jsonString))
						if err != nil {
							Logger.Error("err: %v", err)
						}
						outputDict[keyName] = values
					} else if assert.Type == "output" {
						headerKeyName := tmpList[1]
						keyName = Interface2Str(assert.Value)
						outputDict[keyName] = append(outputDict[keyName], respHeaderList[i][headerKeyName])
					} else if assert.Type == "output2auth" {
						headerKeyName := tmpList[1]
						rawValue := Interface2Str(assert.Value)
						authKey, valueTemplate := ParseOutput2AuthValue(rawValue)
						extractedValue := respHeaderList[i][headerKeyName]
						outputDict[authKey] = append(outputDict[authKey], extractedValue)
						if len(product) > 0 && len(extractedValue) > 0 {
							finalValue := FormatOutput2AuthValue(valueTemplate, authKey, extractedValue)
							authUpdates[authKey] = finalValue
						}
					} else if assert.Type == "output2env" {
						headerKeyName := tmpList[1]
						keyName = Interface2Str(assert.Value)
						extractedValue := respHeaderList[i][headerKeyName]
						outputDict[keyName] = append(outputDict[keyName], extractedValue)
						if len(product) > 0 && len(extractedValue) > 0 {
							privateParamUpdates[keyName] = extractedValue
						}
					} else {
						Logger.Warning(T("warn.unsupported_assert_type"), assert.Type)
					}
				}

			} else {
				//// 加载返回信息Response，若不是标准的 json 格式，则结果设置为失败，不再走后续流程
				var resDict map[string]interface{}
				resDict = make(map[string]interface{})
				var errTmp error

				switch aType {
				case "output":
					// 加载返回信息Response，若不是标准的 json 格式，则结果设置为失败，不再走后续流程
					//var resDict map[string]interface{}
					//resDict = make(map[string]interface{})

					if len(res[i]) == 0 {
						errTmp = fmt.Errorf(T("error.response_empty"))
					} else {
						errTmp = json.Unmarshal(res[i], &resDict)
					}

					if errTmp != nil {
						Logger.Error("err: %v", errTmp)
						if err != nil {
							err = fmt.Errorf("%v,%v", err, errTmp)
						} else {
							err = errTmp
						}
						failReason := fmt.Sprintf("%v", err)

						if len(df.TestResult) < i+1 {
							df.TestResult = append(df.TestResult, "fail")
							df.FailReason = append(df.FailReason, failReason)
						} else {
							df.TestResult[i] = "fail"
							df.FailReason[i] = failReason
						}
						isPass++
						inIsPass++
						continue
					}

					keyName, values, err1 := assert.GetOutput(resDict)
					if err1 != nil {
						if err != nil {
							err = fmt.Errorf("%s, %s", err, err1)
						} else {
							err = err1
						}
						failReason := fmt.Sprintf("%v", err)

						if len(df.TestResult) < i+1 {
							df.TestResult = append(df.TestResult, "fail")
							df.FailReason = append(df.FailReason, failReason)
						} else {
							df.TestResult[i] = "fail"
							df.FailReason[i] = failReason
						}
						isPass++
						inIsPass++
						break
					}

					outputDict[keyName] = append(outputDict[keyName], values...)

				case "output2auth":
					if len(res[i]) == 0 {
						errTmp = fmt.Errorf(T("error.response_empty"))
					} else {
						errTmp = json.Unmarshal(res[i], &resDict)
					}

					if errTmp != nil {
						Logger.Error("err: %v", errTmp)
						if err != nil {
							err = fmt.Errorf("%v,%v", err, errTmp)
						} else {
							err = errTmp
						}
						failReason := fmt.Sprintf("%v", err)
						if len(df.TestResult) < i+1 {
							df.TestResult = append(df.TestResult, "fail")
							df.FailReason = append(df.FailReason, failReason)
						} else {
							df.TestResult[i] = "fail"
							df.FailReason[i] = failReason
						}
						isPass++
						inIsPass++
						continue
					}

					// GetOutput 返回的 keyName = value 字段原始值（含模板语法）
					rawKeyName, values, err1 := assert.GetOutput(resDict)
					if err1 != nil {
						if err != nil {
							err = fmt.Errorf("%s, %s", err, err1)
						} else {
							err = err1
						}
						failReason := fmt.Sprintf("%v", err)
						if len(df.TestResult) < i+1 {
							df.TestResult = append(df.TestResult, "fail")
							df.FailReason = append(df.FailReason, failReason)
						} else {
							df.TestResult[i] = "fail"
							df.FailReason[i] = failReason
						}
						isPass++
						inIsPass++
						break
					}

					// 解析 auth key 和值模板
					authKey, valueTemplate := ParseOutput2AuthValue(rawKeyName)
					outputDict[authKey] = append(outputDict[authKey], values...)

					// 收集 product auth 更新
					if len(values) > 0 && len(product) > 0 {
						extractedValue := Interface2Str(values[0])
						finalValue := FormatOutput2AuthValue(valueTemplate, authKey, extractedValue)
						authUpdates[authKey] = finalValue
					}

				case "output2env":
					if len(res[i]) == 0 {
						errTmp = fmt.Errorf(T("error.response_empty"))
					} else {
						errTmp = json.Unmarshal(res[i], &resDict)
					}

					if errTmp != nil {
						Logger.Error("err: %v", errTmp)
						if err != nil {
							err = fmt.Errorf("%v,%v", err, errTmp)
						} else {
							err = errTmp
						}
						failReason := fmt.Sprintf("%v", err)
						if len(df.TestResult) < i+1 {
							df.TestResult = append(df.TestResult, "fail")
							df.FailReason = append(df.FailReason, failReason)
						} else {
							df.TestResult[i] = "fail"
							df.FailReason[i] = failReason
						}
						isPass++
						inIsPass++
						continue
					}

					keyName, values, err1 := assert.GetOutput(resDict)
					if err1 != nil {
						if err != nil {
							err = fmt.Errorf("%s, %s", err, err1)
						} else {
							err = err1
						}
						failReason := fmt.Sprintf("%v", err)
						if len(df.TestResult) < i+1 {
							df.TestResult = append(df.TestResult, "fail")
							df.FailReason = append(df.FailReason, failReason)
						} else {
							df.TestResult[i] = "fail"
							df.FailReason[i] = failReason
						}
						isPass++
						inIsPass++
						break
					}

					outputDict[keyName] = append(outputDict[keyName], values...)

					// 收集产品专用参数更新（保留原始类型）
					if len(values) > 0 && len(product) > 0 {
						privateParamUpdates[keyName] = values[0]
					}

				case "output_re":
					keyName, values, err1 := assert.GetOutputRe(res[i])
					if err1 != nil {
						Logger.Debug("res[%d]: %s", i, string(res[i]))
						Logger.Error("err1: %v", err1)
						if err != nil {
							err = fmt.Errorf("%s, %s", err, err1)
						} else {
							err = err1
						}
						failReason := fmt.Sprintf("%v", err)

						if len(df.TestResult) < i+1 {
							df.TestResult = append(df.TestResult, "fail")
							df.FailReason = append(df.FailReason, failReason)
						} else {
							df.TestResult[i] = "fail"
							df.FailReason[i] = failReason
						}
						isPass++
						inIsPass++
						break
					}
					outputDict[keyName] = append(outputDict[keyName], values...)
				default:
					if len(res[i]) == 0 {
						errTmp = fmt.Errorf(T("error.response_empty"))
					} else {
						errTmp = json.Unmarshal(res[i], &resDict)
					}

					if errTmp != nil {
						Logger.Error("err: %v", errTmp)
						if err != nil {
							err = fmt.Errorf("%v,%v", err, errTmp)
						} else {
							err = errTmp
						}
						failReason := fmt.Sprintf("%v", err)

						if len(df.TestResult) < i+1 {
							df.TestResult = append(df.TestResult, "fail")
							df.FailReason = append(df.FailReason, failReason)
						} else {
							df.TestResult[i] = "fail"
							df.FailReason[i] = failReason
						}
						isPass++
						inIsPass++
						continue
					}
					_, err1 := assert.AssertResult(resDict, inOutPutDict)
					if err1 != nil {
						Logger.Error("\n%v", err1)
						if err != nil {
							err = fmt.Errorf("%s;\n%s", err, err1)
						} else {
							err = err1
						}
						failReason := fmt.Sprintf("%v", err)
						if len(df.TestResult) < i+1 {
							df.TestResult = append(df.TestResult, "fail")
							df.FailReason = append(df.FailReason, failReason)
						} else {
							df.TestResult[i] = "fail"
							df.FailReason[i] = failReason
						}
						isPass++
						inIsPass++
						break
					}
				}
			}
		}

		if inIsPass > 0 {
			df.TestResult[i] = "fail"
			if len(df.TestResult) < i+1 {
				df.FailReason = append(df.FailReason, T("info.test_failed"))
			}
		} else {
			if len(df.TestResult) < i+1 {
				df.TestResult = append(df.TestResult, "pass")
				df.FailReason = append(df.FailReason, "")
			} else {
				df.TestResult[i] = "pass"
				if len(df.FailReason) < i+1 {
					df.FailReason = append(df.FailReason, "")
				} else {
					df.FailReason[i] = ""
				}

			}
		}
	}

	if isPass != 0 {
		result = "fail"
	} else {
		result = "pass"
		df.FailReason = []string{}
	}
	var dataInfo, dataWithHeader []byte
	var errTmp error

	outputDict, errTmp = df.ChangeOutputValue(outputDict)
	if errTmp != nil {
		Logger.Error("%s", errTmp)
		if err != nil {
			err = fmt.Errorf("%v,%v", err, errTmp)
		} else {
			err = errTmp
		}
	}

	// rsa_encrypt 动作结果并入输出变量，随 df.Output 写回源文件 output: 段供下游引用
	rsaOut, errRsa := df.GetRsaEncryptOutput(inOutPutDict)
	if errRsa != nil {
		Logger.Error("%s", errRsa)
		if err == nil {
			err = errRsa
		}
	} else {
		for k, v := range rsaOut {
			outputDict[k] = append(outputDict[k], v)
		}
	}

	df.Output = outputDict

	if writeFile {
		if strings.HasSuffix(filePath, ".json") {
			dataInfo, errTmp = json.MarshalIndent(df, "", "    ")
		} else {
			dataInfo, errTmp = yaml.Marshal(df)
		}

		if errTmp != nil {
			Logger.Error("%s", errTmp)
			if err != nil {
				err = fmt.Errorf("%v,%v", err, errTmp)
			} else {
				err = errTmp
			}
		}

		if strings.HasSuffix(filePath, ".json") {
			dataWithHeader, errTmp = json.MarshalIndent(df, "", "    ")
		} else {
			dataWithHeader, errTmp = yaml.Marshal(df)
		}

		errTmp = ioutil.WriteFile(dst, dataWithHeader, 0644)

		if errTmp != nil {
			Logger.Error("%s", errTmp)
			if err != nil {
				err = fmt.Errorf("%v,%v", err, errTmp)
			} else {
				err = errTmp
			}
		}

		switch source {
		case "data", "playbook", "ai_data", "ai_playbook":
			errTmp = ioutil.WriteFile(filePath, dataInfo, 0644)
			if errTmp != nil {
				Logger.Error("%s", errTmp)
				if err != nil {
					err = fmt.Errorf("%v,%v", err, errTmp)
				} else {
					err = errTmp
				}
			}

		}
	}

	// 批量更新 product auth，避免并发竞态
	if len(authUpdates) > 0 && len(product) > 0 {
		if errAuth := UpdateProductAuthBatch(product, authUpdates); errAuth != nil {
			Logger.Error("%s", errAuth)
		}
	}

	// 批量更新产品专用参数，避免并发竞态
	if len(privateParamUpdates) > 0 && len(product) > 0 {
		if errParam := UpdateProductPrivateParameterBatch(product, privateParamUpdates); errParam != nil {
			Logger.Error("%s", errParam)
		}
	}

	return
}

// writeResultFile 将 df（含 loop 全部尝试的 test_result/failReason/response/request）写入历史文件与源文件。
// 用于 loop 场景：每轮 GetResult 以 writeFile=false 只评估不落盘，循环结束后统一写一次。
func (df DataFile) writeResultFile(dst, filePath, source string) {
	var data []byte
	var errTmp error
	if strings.HasSuffix(filePath, ".json") {
		data, errTmp = json.MarshalIndent(df, "", "    ")
	} else {
		data, errTmp = yaml.Marshal(df)
	}
	if errTmp != nil {
		Logger.Error("%s", errTmp)
		return
	}
	if errTmp = ioutil.WriteFile(dst, data, 0644); errTmp != nil {
		Logger.Error("%s", errTmp)
	}
	switch source {
	case "data", "playbook", "ai_data", "ai_playbook":
		if errTmp = ioutil.WriteFile(filePath, data, 0644); errTmp != nil {
			Logger.Error("%s", errTmp)
		}
	}
}

// writeFailResult 失败提前返回路径（动作失败/配置解析错误）写带时间戳的历史结果文件并返回历史路径 dst。
// 保证 data_file_list 与 scene_data_test_history 一一对应，任务报告才能正确识别为「失败」而非「未执行」。
func (df DataFile) writeFailResult(filePath, source string, errIn error) (dst string) {
	df.TestResult = []string{"fail"}
	df.FailReason = []string{fmt.Sprintf("%s", errIn)}
	dst, _ = GetResultFilePath(filePath)
	df.writeResultFile(dst, filePath, source)
	return
}

func GetDataByFileName(fileName, source string) (dbData SceneData, err error) {
	baseName := path.Base(fileName)
	if strings.HasPrefix(source, "ai") {
		models.Orm.Table("ai_data").Where("file_name = ?", baseName).Find(&dbData)
	} else if strings.HasPrefix(source, "history") && strings.Contains(fileName, "history") {
		var dbHData HistoryDataDetail
		macthBaseName := fmt.Sprintf("%%%s%%", baseName)
		models.Orm.Table("scene_data_test_history").Where("content like ?", macthBaseName).Find(&dbHData)
		dbData.Name = dbHData.Name
		dbData.FileName = dbHData.Content
		dbData.App = dbHData.App
		dbData.RunTime = 1
		dbData.FileType = dbHData.FileType
		dbData.ApiId = dbHData.ApiId
		content, errTmp := ioutil.ReadFile(fileName)
		if errTmp != nil {
			Logger.Error("err: %v", errTmp)
			err = errTmp
			return
		}
		dbData.Content = string(content)
	} else if source == "cli" {
		content, errTmp := ioutil.ReadFile(fileName)
		if errTmp != nil {
			Logger.Error("err: %v", errTmp)
			err = errTmp
			return
		}
		dbData.FileName = baseName
		dbData.Content = string(content)
		dbData.RunTime = 1
		var df DataFile
		suffix := GetStrSuffix(fileName)
		if suffix == ".yml" || suffix == ".yaml" || suffix == ".json" {
			dbData.FileType = 1 // 标准文件 → RunStandard
		} else {
			dbData.FileType = 2 // 非标准文件 → RunNonStandard
		}
		if suffix == ".json" {
			_ = json.Unmarshal(content, &df)
		} else {
			_ = yaml.Unmarshal(content, &df)
		}
		dbData.App = df.Api.App
		dbData.Name = df.Name
		dbData.ApiId = df.ApiId
	} else {
		models.Orm.Table("scene_data").Where("file_name = ?", baseName).Find(&dbData)
	}

	if len(dbData.FileName) == 0 {
		err = fmt.Errorf(T("error.data_not_found_by_id"), baseName)
		Logger.Error("%s", err)
		return
	}

	return
}

func GetDataFileRawContent(fileName string) (content string, err error) {
	var sceneData SceneData
	baseName := path.Base(fileName)
	models.Orm.Table("scene_data").Where("file_name = ?", baseName).Find(&sceneData)
	if len(sceneData.FileName) == 0 {
		err = fmt.Errorf(T("error.data_not_found_by_id"), baseName)
		Logger.Error("%s", err)
		return
	}

	// 历史数据修正
	if strings.Contains(sceneData.Content, "<pre><code>") {
		sceneData.Content = strings.Replace(sceneData.Content, "<pre><code>", "", -1)
		sceneData.Content = strings.Replace(sceneData.Content, "</code></pre>", "", -1)
	}

	content = sceneData.Content
	return
}

func GetBodyFromRawContent(lang, fileName, content string, depOutVars map[string][]interface{}) (bodys []map[string]interface{}, err error) {
	contentStr, err := GetAfterContent(lang, string(content), depOutVars)
	if err != nil {
		Logger.Debug("rawContent: %s", content)
		Logger.Debug("afterContent: %s", contentStr)
		Logger.Error("%v", err)
		return
	}

	var df DataFile
	if strings.HasSuffix(fileName, ".json") {
		err = json.Unmarshal([]byte(contentStr), &df)
	} else {
		err = yaml.Unmarshal([]byte(contentStr), &df)
	}
	if err != nil {
		Logger.Debug("afterContent%s", contentStr)
		Logger.Error("%s", err)
		return
	}

	bodys, _ = df.GetBody()

	return
}

func RunDataByFile(fileName string, content []byte, product, userName string) (runResp CliDataRunResp, err error) {
	var df DataFile
	contentStr := string(content)
	if strings.HasPrefix(strings.TrimSpace(contentStr), "{") {
		err = json.Unmarshal(content, &df)
	} else {
		err = yaml.Unmarshal(content, &df)
	}
	if err != nil {
		Logger.Error("parse content error: %v", err)
		err = fmt.Errorf(T("error.parse_content_failed"), err)
		return
	}

	if len(df.Name) == 0 {
		df.Name = fmt.Sprintf("cli_%s", GetRandomStr(8, ""))
	}

	//Logger.Debug("CLI dataRun: name=%s, product=%s, app=%s, method=%s, path=%s", df.Name, product, df.Api.App, df.Api.Method, df.Api.Path)

	// 写入请求级唯一临时目录，执行完成后由 defer 统一清理，避免残留 /tmp
	tempDir, err := ioutil.TempDir("", "cli_data_")
	if err != nil {
		Logger.Error("create temp dir error: %v", err)
		return
	}
	defer os.RemoveAll(tempDir)

	tempFilePath := fmt.Sprintf("%s/%s", tempDir, path.Base(fileName))

	err = ioutil.WriteFile(tempFilePath, content, 0644)
	if err != nil {
		Logger.Error("write temp file error: %v", err)
		return
	}
	//Logger.Debug("CLI dataRun: tempFile=%s", tempFilePath)

	_, _, requestStr, responseStr, outputStr, result, dst, err := df.RunStandard(product, tempFilePath, "common", "cli", contentStr, nil)

	runResp.Request = requestStr
	runResp.Response = responseStr
	runResp.Output = outputStr
	runResp.TestResult = result

	Logger.Debug("CLI dataRun: result=%s, dst=%s", result, dst)

	if err != nil || result != "pass" {
		runResp.TestResult = "fail"
		if err != nil {
			runResp.FailReason = fmt.Sprintf("%v", err)
		}
	}

	envType := GetEnvTypeByName(product)
	err = WriteDataResultByFile(userName, tempFilePath, result, dst, product, "cli", envType, err, "")
	if err != nil {
		Logger.Error("write history error: %v", err)
	}
	//Logger.Debug("CLI dataRun: history saved, envType=%d", envType)

	return
}
