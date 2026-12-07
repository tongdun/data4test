package biz

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// mysqlConnCfg 目标 MySQL（被测环境）连接信息，由动作 value 冒号分隔解析而来。
type mysqlConnCfg struct {
	host      string
	port      string
	username  string
	password  string
	dbname    string
	tablename string
}

// mysqlTypeMap 数据定义处声明的类型名 → MySQL 列类型映射（键不区分大小写）。
// 支持 Go 类型名/常用简写：string/int/int8/int16/int32/int64/uint*/float32/float64/bool/date/datetime/time/text/decimal/blob。
var mysqlTypeMap = map[string]string{
	"string":   "VARCHAR(255)",
	"text":     "TEXT",
	"longtext": "LONGTEXT",
	"int":      "INT",
	"int8":     "TINYINT",
	"int16":    "SMALLINT",
	"int32":    "INT",
	"int64":    "BIGINT",
	"uint":     "INT UNSIGNED",
	"uint8":    "TINYINT UNSIGNED",
	"uint16":   "SMALLINT UNSIGNED",
	"uint32":   "INT UNSIGNED",
	"uint64":   "BIGINT UNSIGNED",
	"float32":  "FLOAT",
	"float64":  "DOUBLE",
	"bool":     "TINYINT(1)",
	"boolean":  "TINYINT(1)",
	"date":     "DATE",
	"datetime": "DATETIME",
	"time":     "TIME",
	"decimal":  "DECIMAL(18,6)",
	"blob":     "BLOB",
}

// mysqlRawTypeRe 合法 MySQL 原始列类型白名单，用于 VARCHAR(100)/DECIMAL(18,2)/INT UNSIGNED 等透传（防注入）。
var mysqlRawTypeRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\s*\([0-9\s,]*\))?(\s+unsigned)?$`)

// ExecMysqlAction 遍历 df.Action，处理 MySQL 相关动作：
// create_mysql_table（建表）/ insert_mysql_data（灌数据）/ truncate_mysql_table（清表）。
// value 格式：host:port:username:password:dbname:tablename，端口可空(默认3306)，各字段支持 {变量} 占位符。
// 同步执行，任一动作失败即返回错误终止用例。
func (df DataFile) ExecMysqlAction(lang string, bodys []map[string]interface{}, depOutVars map[string][]interface{}) (err error) {
	if len(df.Action) == 0 {
		return
	}

	for _, item := range df.Action {
		var actType string
		switch item.Type {
		case "create_mysql_table", "insert_mysql_data", "truncate_mysql_table":
			actType = item.Type
		default:
			if strings.Contains(strings.ToLower(item.Type), "mysql") {
				err = E("error.mysql_action_unknown", item.Type)
				Logger.Error("%s", err)
				return
			}
			continue
		}

		cfg, errTmp := parseMysqlConn(lang, Interface2Str(item.Value), depOutVars)
		if errTmp != nil {
			return errTmp
		}

		db, errTmp := openMysql(cfg)
		if errTmp != nil {
			return errTmp
		}

		err = runMysqlAction(db, cfg, actType, bodys)
		db.Close()
		if err != nil {
			return
		}
	}

	return
}

// parseMysqlConn 解析动作 value 为连接信息，字段中的 {变量} 占位符从 depOutVars 解析。
func parseMysqlConn(lang, raw string, depOutVars map[string][]interface{}) (cfg mysqlConnCfg, err error) {
	parts := strings.Split(raw, ":")
	if len(parts) < 6 {
		err = E("error.mysql_value_invalid")
		Logger.Error("%s", err)
		return
	}

	cfg.host = resolveUploadField(lang, parts[0], depOutVars)
	cfg.port = resolveUploadField(lang, parts[1], depOutVars)
	cfg.username = resolveUploadField(lang, parts[2], depOutVars)
	cfg.password = resolveUploadField(lang, parts[3], depOutVars)
	cfg.dbname = resolveUploadField(lang, parts[4], depOutVars)
	cfg.tablename = resolveUploadField(lang, parts[5], depOutVars)

	if len(cfg.port) == 0 {
		cfg.port = "3306"
	}
	if len(cfg.host) == 0 || len(cfg.username) == 0 || len(cfg.dbname) == 0 || len(cfg.tablename) == 0 {
		err = E("error.mysql_value_invalid")
		Logger.Error("%s", err)
		return
	}

	return
}

// openMysql 建立到目标 MySQL 的连接（使用 mysql.Config 规范转义密码等特殊字符）。
func openMysql(cfg mysqlConnCfg) (db *sql.DB, err error) {
	mc := mysql.NewConfig()
	mc.User = cfg.username
	mc.Passwd = cfg.password
	mc.Net = "tcp"
	mc.Addr = net.JoinHostPort(cfg.host, cfg.port)
	mc.DBName = cfg.dbname
	mc.Params = map[string]string{"charset": "utf8mb4"}

	db, errTmp := sql.Open("mysql", mc.FormatDSN())
	if errTmp != nil {
		err = E("error.mysql_connect_failed", cfg.host)
		Logger.Error("%s: %s", err, errTmp)
		return
	}
	if errTmp = db.Ping(); errTmp != nil {
		db.Close()
		err = E("error.mysql_connect_failed", cfg.host)
		Logger.Error("%s: %s", err, errTmp)
		return
	}
	return
}

// runMysqlAction 执行单个 MySQL 动作。
func runMysqlAction(db *sql.DB, cfg mysqlConnCfg, actType string, bodys []map[string]interface{}) (err error) {
	if actType == "truncate_mysql_table" {
		sqlStr := fmt.Sprintf("TRUNCATE TABLE `%s`.`%s`", escapeMysqlIdent(cfg.dbname), escapeMysqlIdent(cfg.tablename))
		if _, errTmp := db.Exec(sqlStr); errTmp != nil {
			err = E("error.mysql_exec_failed", errTmp)
			Logger.Error("%s", err)
			return
		}
		Logger.Info(T("info.mysql_table_truncated"), cfg.dbname, cfg.tablename)
		return
	}

	if len(bodys) == 0 {
		err = E("error.mysql_no_body")
		Logger.Error("%s", err)
		return
	}

	switch actType {
	case "create_mysql_table":
		// body 中键=列名、值=类型[:备注[:约束]]（如 id: int64::auto,pk），据此建表（不推测）
		defs, errTmp := mysqlColumnsFromBody(bodys)
		if errTmp != nil {
			return errTmp
		}
		sqlStr := buildCreateTableSQL(cfg, defs)
		if _, errTmp := db.Exec(sqlStr); errTmp != nil {
			err = E("error.mysql_exec_failed", errTmp)
			Logger.Error("%s", err)
			return
		}
		Logger.Info(T("info.mysql_table_created"), cfg.dbname, cfg.tablename)

	case "insert_mysql_data":
		cols := mysqlColumns(bodys)
		if err = insertMysqlData(db, cfg, cols, bodys); err != nil {
			return
		}
		Logger.Info(T("info.mysql_data_inserted"), len(bodys), cfg.tablename)
	}

	return
}

// mysqlColumns 返回 body 所有行字段的并集，按字母序排序，保证建表与灌数据列序一致。
func mysqlColumns(bodys []map[string]interface{}) []string {
	set := make(map[string]struct{})
	for _, body := range bodys {
		for k := range body {
			set[k] = struct{}{}
		}
	}
	cols := make([]string, 0, len(set))
	for k := range set {
		cols = append(cols, k)
	}
	sort.Strings(cols)
	return cols
}

// mysqlColumnDef 建表列定义：列名、解析后的 MySQL 类型、备注、约束(auto/pk/unique)。
type mysqlColumnDef struct {
	name    string
	colType string
	comment string
	flags   []string // 元素 ∈ {auto, pk, unique}
}

// mysqlColumnsFromBody 从 body 解析建表 schema：键=列名、值=类型[:备注[:约束]]，列名按字母序排序。
// 约束为逗号组合的 auto(自增)/pk(主键)/unique(唯一键)。create_mysql_table 动作据此建表（不推测）。
func mysqlColumnsFromBody(bodys []map[string]interface{}) (defs []mysqlColumnDef, err error) {
	byName := make(map[string]mysqlColumnDef)
	for _, body := range bodys {
		for col, v := range body {
			if _, ok := byName[col]; ok {
				continue
			}
			colType, comment, flags, errTmp := parseMysqlColumnValue(col, Interface2Str(v))
			if errTmp != nil {
				return nil, errTmp
			}
			byName[col] = mysqlColumnDef{name: col, colType: colType, comment: comment, flags: flags}
		}
	}

	// 校验约束合法性
	autoCount, pkCount := 0, 0
	for _, d := range byName {
		if hasMysqlFlag(d.flags, "auto") {
			autoCount++
			if !isMysqlIntType(d.colType) {
				err = E("error.mysql_auto_not_int", d.name)
				Logger.Error("%s", err)
				return
			}
		}
		if hasMysqlFlag(d.flags, "pk") {
			pkCount++
			if hasMysqlFlag(d.flags, "unique") {
				err = E("error.mysql_pk_conflict", d.name)
				Logger.Error("%s", err)
				return
			}
		}
	}
	if autoCount > 1 {
		err = E("error.mysql_auto_duplicate")
		Logger.Error("%s", err)
		return
	}
	if pkCount > 1 {
		err = E("error.mysql_pk_duplicate")
		Logger.Error("%s", err)
		return
	}

	defs = make([]mysqlColumnDef, 0, len(byName))
	for _, d := range byName {
		defs = append(defs, d)
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].name < defs[j].name })
	return
}

// parseMysqlColumnValue 解析建表 body 值：类型[:备注[:约束]]，约束为逗号组合的 auto/pk/unique。
func parseMysqlColumnValue(col, raw string) (colType, comment string, flags []string, err error) {
	parts := strings.SplitN(raw, ":", 3)

	colType = mysqlColumnType(parts[0])
	if len(colType) == 0 {
		err = E("error.mysql_type_invalid", col, parts[0])
		Logger.Error("%s", err)
		return
	}

	if len(parts) >= 2 {
		comment = strings.TrimSpace(parts[1])
	}
	if len(parts) == 3 {
		for _, f := range strings.Split(parts[2], ",") {
			f = strings.ToLower(strings.TrimSpace(f))
			switch f {
			case "":
				// 忽略空段（如末尾多余逗号）
			case "auto", "pk", "unique":
				if !hasMysqlFlag(flags, f) {
					flags = append(flags, f)
				}
			default:
				err = E("error.mysql_flag_invalid", f)
				Logger.Error("%s", err)
				return
			}
		}
	}
	return
}

// hasMysqlFlag 判断约束列表是否包含指定约束。
func hasMysqlFlag(flags []string, f string) bool {
	for _, x := range flags {
		if x == f {
			return true
		}
	}
	return false
}

// isMysqlIntType 判断解析后的 MySQL 列类型是否为整型（用于校验 auto 只能用于整型列）。
func isMysqlIntType(t string) bool {
	for _, p := range []string{"TINYINT", "SMALLINT", "MEDIUMINT", "INT", "BIGINT"} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}

// mysqlColumnType 将声明处的类型名解析为 MySQL 列类型：
// 命中 mysqlTypeMap（不区分大小写）直接映射；否则若匹配 mysqlRawTypeRe 则按原始 MySQL 类型透传（转大写）；
// 均不命中返回空串，由调用方报错。
func mysqlColumnType(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	if typ, ok := mysqlTypeMap[key]; ok {
		return typ
	}
	if mysqlRawTypeRe.MatchString(key) {
		return strings.ToUpper(key)
	}
	return ""
}

// buildCreateTableSQL 生成建表 SQL：列定义含类型/约束(auto→AUTO_INCREMENT+UNIQUE 兜底、pk→PRIMARY KEY、unique→UNIQUE)/备注，
// 标识符反引号包裹、IF NOT EXISTS 保证幂等。
func buildCreateTableSQL(cfg mysqlConnCfg, defs []mysqlColumnDef) string {
	lines := make([]string, 0, len(defs))
	for _, d := range defs {
		line := fmt.Sprintf("  `%s` %s", escapeMysqlIdent(d.name), d.colType)
		if hasMysqlFlag(d.flags, "auto") {
			line += " AUTO_INCREMENT"
		}
		if hasMysqlFlag(d.flags, "pk") {
			line += " PRIMARY KEY"
		} else if hasMysqlFlag(d.flags, "unique") || hasMysqlFlag(d.flags, "auto") {
			line += " UNIQUE"
		}
		if d.comment != "" {
			line += " COMMENT '" + escapeMysqlString(d.comment) + "'"
		}
		lines = append(lines, line)
	}
	return fmt.Sprintf("CREATE TABLE IF NOT EXISTS `%s`.`%s` (\n%s\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",
		escapeMysqlIdent(cfg.dbname), escapeMysqlIdent(cfg.tablename), strings.Join(lines, ",\n"))
}

// insertMysqlData 在事务中批量灌入 body 数据，值用 ? 参数化占位符写入。
func insertMysqlData(db *sql.DB, cfg mysqlConnCfg, cols []string, bodys []map[string]interface{}) (err error) {
	colNames := make([]string, len(cols))
	placeholders := make([]string, len(cols))
	for i, col := range cols {
		colNames[i] = fmt.Sprintf("`%s`", escapeMysqlIdent(col))
		placeholders[i] = "?"
	}
	sqlStr := fmt.Sprintf("INSERT INTO `%s`.`%s` (%s) VALUES (%s)",
		escapeMysqlIdent(cfg.dbname), escapeMysqlIdent(cfg.tablename),
		strings.Join(colNames, ", "), strings.Join(placeholders, ", "))

	tx, errTmp := db.Begin()
	if errTmp != nil {
		err = E("error.mysql_exec_failed", errTmp)
		Logger.Error("%s", err)
		return
	}
	defer tx.Rollback()

	stmt, errTmp := tx.Prepare(sqlStr)
	if errTmp != nil {
		err = E("error.mysql_exec_failed", errTmp)
		Logger.Error("%s", err)
		return
	}
	defer stmt.Close()

	for _, body := range bodys {
		args := make([]interface{}, len(cols))
		for i, col := range cols {
			args[i] = mysqlInsertValue(body[col])
		}
		if _, errTmp = stmt.Exec(args...); errTmp != nil {
			err = E("error.mysql_exec_failed", errTmp)
			Logger.Error("%s", err)
			return
		}
	}

	if errTmp = tx.Commit(); errTmp != nil {
		err = E("error.mysql_exec_failed", errTmp)
		Logger.Error("%s", err)
		return
	}
	return
}

// mysqlInsertValue 将 body 值转为可写入数据库的值：标量原样返回，复杂类型序列化为 JSON 字符串。
func mysqlInsertValue(v interface{}) interface{} {
	switch v.(type) {
	case nil, string, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return v
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

// escapeMysqlIdent 转义 MySQL 标识符（反引号加倍），配合外层反引号包裹防 SQL 注入。
func escapeMysqlIdent(s string) string {
	return strings.ReplaceAll(s, "`", "``")
}

// escapeMysqlString 转义 MySQL 字符串字面量中的反斜杠与单引号，配合外层单引号包裹防注入。
func escapeMysqlString(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "'", "''")
	return s
}
