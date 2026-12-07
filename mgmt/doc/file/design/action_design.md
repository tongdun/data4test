##### 动作类型：
- sleep       // 执行后进行sleep动作
- create_csv
- create_xls / create_excel / create_xlsx  动作相同，生成excel形式的批量数据
- create_hive_table_sql  生成Hive创建表单，字段数据类型待完善
- record_csv    记录当前的请求数据为CSV文件
- record_xls / record_excel / record_xlsx   动作相同，记录当前的请求数据为EXCEL文件
- modify_file   根据模板文件内容生成新的带请求数据的文件
- change_output  通过查询接口获取到数据，针对获取到的数据值进行一定的变化再输出
- rsa_encrypt  使用RSA公钥对明文做加密
- upload_sftp   连接SFTP服务器上传本地文件
- upload_ftp    连接FTP服务器上传本地文件
- loop      // 循环请求接口直到断言通过
- create_mysql_table   // 连接 MySQL，按 body 值写的「类型[:备注[:约束]]」建表（IF NOT EXISTS），约束支持 auto/pk/unique
- insert_mysql_data    // 连接 MySQL，把生成的 body 数据批量灌入表（追加，不清表）
- truncate_mysql_table   // 连接 MySQL，清空表（TRUNCATE TABLE）

##### 使用示例：
```action:
- type: sleep
  value: 1    // 表示等待1秒种，时间可根据需要自动设置，单位为秒
- type: create_csv
  value: all_type_data_10w:100000    // 冒号前是文件名称，冒号后是数据数量，数量不写默认生成100条
- type: create_xls
  value: all_type_data_10w:100000    // 冒号前是文件名称，冒号后是数据数量，数量不写默认生成100条
- type: create_hive_table_sql
  value: name.sql   // 生成表单的存储文件名
- type: record_csv
  value: name.csv   // 把当前请求的body数据记录到name.csv中
- type: record_xls
  value: name.xls   // 把当前请求的body数据记录到name.xls中
- type: modify_file
  value: record_template.json:record_template_{phoneno}.json   // 冒号前为模板文件，需要替换的字段用占位符，冒号后为替换数据后保存的文件，{certid}为取请求数据中certid变量的值，区分生成的数据和记录
- type: modify_file
  value: record_template.yml:record_template_{certid}.xml  // 模板文件名称:生成文件名称；生成文件名用的占位符取值最好是唯一的，否则数据会发生覆盖
- type: change_output
  value: parameter_name:old:new:num  // 输出参数名称:替换前的字符串:替换后的字符串:替换范围  ，替换范围无或为-1表示全局替换，为正整数，表示替换前N个匹配到的字符串。 todo: old可以是正则表达式，需要替换的用()匹配出来
- type: rsa_encrypt:明文:结果变量名   // 类型:明文:结果变量名，加密串写入 output 段，下游用例用 {结果变量名} 引用
  trigger: only    // 只做加密、不发送HTTP请求
  value: |         // RSA公钥PEM（多行内联），也可写 {pubKey} 引用产品私有参数（变量值需含真实换行）
    -----BEGIN PUBLIC KEY-----
    MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA...
    -----END PUBLIC KEY-----
- type: upload_sftp
  value: host:port:username:password:local_file:remote_path  // SFTP上传本地文件；端口可空(默认22)，各字段支持{变量}占位符，remote_path为远端目录(不存在会自动创建)并自动拼本地文件名
- type: upload_ftp
  value: host:port:username:password:local_file:remote_path  // FTP上传本地文件；端口可空(默认21)，各字段支持{变量}占位符，remote_path为远端目录(不存在会自动创建)并自动拼本地文件名
- type: loop
  value: 5:10    // 冒号前是间隔秒数，冒号后是循环次数，循环次数不写默认3次。每隔5秒请求一次接口，断言通过即退出循环，共最多循环10次；若最后一次断言仍失败则判失败。多轮请求的结果逐次追加到 test_result/failReason/response/request
- type: create_mysql_table
  value: 192.168.X.X:3306:userName:password:dbName:tableName   // host:port:账号:密码:库名:表名；端口可空(默认3306)，各字段支持{变量}占位符；按 body 值写的「类型[:备注[:约束]]」建表（不推测），约束 auto/pk/unique 可逗号组合
- type: insert_mysql_data
  value: 192.168.X.X:3306:userName:password:dbName:tableName   // 把生成的 body 数据批量灌入表（追加不清表）；需要先清后灌时，在其前编排 truncate_mysql_table
- type: truncate_mysql_table
  value: 192.168.X.X:3306:userName:password:dbName:tableName   // 清空表（TRUNCATE TABLE）
```

##### create_mysql_table / insert_mysql_data 类型声明（不推测，分文件维护）
- 建表列定义在数据定义处显式声明，**写在 `create_mysql_table` 动作所在文件的 body**：键=列名、值=`类型[:备注[:约束]]`。
- 第 1 段类型（不区分大小写），第 2 段备注（生成 COMMENT），第 3 段约束（逗号组合 auto/pk/unique）：
```single:
  body:
    id: int64::auto,pk            // BIGINT AUTO_INCREMENT PRIMARY KEY（自增主键）
    order_no: string:订单号:pk     // VARCHAR(255) PRIMARY KEY COMMENT '订单号'（非自增主键）
    username: string:用户名:unique // VARCHAR(255) UNIQUE COMMENT '用户名'（唯一键）
    age: int:年龄                 // INT COMMENT '年龄'（仅备注）
    amount: float64               // DOUBLE（兼容旧写法，仅类型）
```
- 约束语义：`auto`=自增（未指定键时默认补 UNIQUE）、`pk`=主键、`unique`=唯一键，三者独立可逗号组合（auto,pk=自增主键）。
- 校验：auto 仅限整数类型；单表最多一个 auto、一个 pk；pk 与 unique 冲突；备注不能含冒号 `:`。
- 支持类型名 string/int/int8/int16/int32/int64/uint*/float32/float64/bool/date/datetime/time/text/decimal/blob，也可写合法 MySQL 原始类型（如 VARCHAR(100)、DECIMAL(18,2)、INT UNSIGNED）。
- 灌数据**另建一个数据文件**，`insert_mysql_data` 动作所在文件的 body 写真实数据，按字段名对应列（如 body: {name: 张三, age: 8, amount: 54.10}）。

##### 动作执行时机（trigger）
- 每个 action 可定义 trigger 字段，取值 before / after / only：
  - before：在发送 HTTP 请求前执行
  - after：在发送 HTTP 请求后执行（默认）
  - only：仅执行该动作、不发送 HTTP 请求（如 rsa_encrypt 仅加密、仅生成文件）
- 任一 action 设置 trigger: only 时，整个执行跳过 HTTP 请求，只执行动作
- 动作支持仅生成文件（如 create_csv / create_xls / modify_file 等），不依赖真实接口返回

#### modify_file动作模板文件示例
- [JSON类型](../../../upload/record_template.json)
- [XML类型](../../../upload/record_template.xml)
- [YAML类型](../../../upload/record_template.yml)

- [TXT类型](../../../upload/record_template.txt)
- [YAML类型](../../../upload/record_template.yml)

##### 后续
- 可以根据需要进行更多动作的开发