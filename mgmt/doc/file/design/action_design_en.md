##### Action Types:
- sleep
- create_csv
- create_xls / create_excel / create_xlsx (Same action, generates batch data in Excel format)
- create_hive_table_sql (Generates Hive create table statements, field data types need refinement)
- record_csv (Records the current request data as a CSV file)
- record_xls / record_excel / record_xlsx (Same action, records the current request data as an Excel file)
- modify_file (Generates a new file with request data based on the template file)
- rsa_encrypt (Encrypts plaintext with an RSA public key using PKCS1_v1_5 padding, JSEncrypt-compatible, and outputs the Base64 result as a variable for downstream cases)
- upload_sftp (Uploads a local file to an SFTP server)
- upload_ftp (Uploads a local file to an FTP server)
- loop (Retries the HTTP request until the assertion passes)
- create_mysql_table (Connects to MySQL and creates a table using "type[:comment[:constraint]]" declared in the body; IF NOT EXISTS, not inferred; constraints: auto/pk/unique)
- insert_mysql_data (Connects to MySQL and batch-inserts the generated body data into the table; appends, does not clear)
- truncate_mysql_table (Connects to MySQL and clears the table via TRUNCATE TABLE)

##### Usage Examples:
```action:
- type: sleep
  value: 1    // Represents a 1-second wait, time can be automatically set according to needs, unit is in seconds
- type: create_csv
  value: all_type_data_10w:100000    // Before the colon is the file name, after the colon is the data quantity. If not specified, defaults to generating 100 records.
- type: create_xls
  value: all_type_data_10w:100000    // Before the colon is the file name, after the colon is the data quantity. If not specified, defaults to generating 100 records.
- type: create_hive_table_sql
  value: name.sql   // Generates a storage file name for the table form
- type: record_csv
  value: name.csv   // Records the current request body data to name.csv
- type: record_xls
  value: name.xls   // Records the current request body data to name.xls
- type: modify_file
  value: record_template.json:record_template_{phoneno}.json   // Before the colon is the template file, placeholders for the fields to be replaced. After the colon is the file to save after replacing data. {certid} takes the value of the certid variable in the request data.
- type: modify_file
  value: record_template.yml:record_template_{certid}.xml  // Template file name: Generated file name; It is best to make the placeholders used in the generated file name unique, otherwise data may be overwritten.
- type: change_output
  value: parameter_name:old:new:num  // Output parameter names:String to be replaced:Replacement string:Replacement scope, If the replacement scope is empty or -1, it indicates a global replacement; If the replacement scope is a positive integer, it means replacing the first N matched strings; TODO: The "old" parameter can be a regular expression, and the parts to be replaced should be matched using parentheses.
- type: rsa_encrypt:plaintext:outputVar   // Type:plaintext:output variable name; encrypted string written to the output section, referenced downstream via {outputVar}
  trigger: only    // Encrypt only, no HTTP request is sent
  value: |         // RSA public key PEM (multi-line inline, or {pubKey} referencing a product private parameter whose value contains real newlines)
    -----BEGIN PUBLIC KEY-----
    MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA...
    -----END PUBLIC KEY-----
- type: upload_sftp
  value: host:port:username:password:local_file:remote_path  // Uploads a local file via SFTP; port optional (default 22); every field supports {var} placeholders; remote_path is the remote directory (auto-created if missing) and the local file name is appended automatically
- type: upload_ftp
  value: host:port:username:password:local_file:remote_path  // Uploads a local file via FTP; port optional (default 21); every field supports {var} placeholders; remote_path is the remote directory (auto-created if missing) and the local file name is appended automatically
- type: loop
  value: 5:10    // Before the colon is the interval in seconds, after the colon is the number of attempts (defaults to 3). Request the interface every 5 seconds; exit as soon as the assertion passes; retry up to 10 times. If the last attempt still fails, the result is a failure. Results of each attempt are appended to test_result/failReason/response/request.
- type: create_mysql_table
  value: 192.168.X.X:3306:userName:password:dbName:tableName   // host:port:username:password:dbname:tablename; port optional (default 3306); every field supports {var} placeholders; column "type[:comment[:constraint]]" comes from the body (not inferred), constraints auto/pk/unique combinable
- type: insert_mysql_data
  value: 192.168.X.X:3306:userName:password:dbName:tableName   // batch-inserts the generated body data into the table (appends, does not clear); to clear first, place truncate_mysql_table before it
- type: truncate_mysql_table
  value: 192.168.X.X:3306:userName:password:dbName:tableName   // clears the table (TRUNCATE TABLE)
```

##### create_mysql_table / insert_mysql_data Type Declaration (not inferred; separate files)
- Table column definitions are declared explicitly in the data definition: in the **body of the file carrying the `create_mysql_table` action**, key = column, value = `type[:comment[:constraint]]`.
- Segment 1 type (case-insensitive), segment 2 comment (emits COMMENT), segment 3 constraint (comma-combined auto/pk/unique):
```single:
  body:
    id: int64::auto,pk            // BIGINT AUTO_INCREMENT PRIMARY KEY
    order_no: string:order_no:pk  // VARCHAR(255) PRIMARY KEY COMMENT 'order_no'
    username: string:username:unique // VARCHAR(255) UNIQUE COMMENT 'username'
    age: int:age                  // INT COMMENT 'age'
    amount: float64               // DOUBLE (type only, backward compatible)
```
- Constraint semantics: auto = AUTO_INCREMENT (defaults to UNIQUE when no key set), pk = PRIMARY KEY, unique = UNIQUE; independent and combinable (auto,pk = auto-increment primary key).
- Validation: auto only for integer types; at most one auto and one pk per table; pk and unique conflict; comment cannot contain a colon `:`.
- Supported type names: string/int/int8/int16/int32/int64/uint*/float32/float64/bool/date/datetime/time/text/decimal/blob, as well as valid raw MySQL types (e.g. VARCHAR(100), DECIMAL(18,2), INT UNSIGNED).
- insert_mysql_data is maintained in a **separate data file**: its body holds real data, keyed by field name (e.g. body: {name: 张三, age: 8, amount: 54.10}).

##### Action Execution Timing (trigger)
- Each action can define a `trigger` field with values `before` / `after` / `only`:
  - `before`: execute before sending the HTTP request.
  - `after`: execute after sending the HTTP request (default).
  - `only`: execute only this action without sending an HTTP request (e.g., rsa_encrypt only encrypts, or only generates a file).
- When any action sets `trigger: only`, the entire execution skips the HTTP request and only runs the actions.
- Actions support file-generation-only usage (e.g., create_csv / create_xls / modify_file) without depending on a real API response.

##### Example of modify_file Action Template Files
- [JSON type](../../../upload/record_template.json)
- [XML type](../../../upload/record_template.xml)
- [TXT type](../../../upload/record_template.txt)
- [YAML type](../../../upload/record_template.yml)

##### Next Steps
- Further actions can be developed based on needs.