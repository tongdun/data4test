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
```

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
- [TXT类型](../../../upload/record_template.txt)
- [YAML类型](../../../upload/record_template.yml)

##### 后续
- 可以根据需要进行更多动作的开发