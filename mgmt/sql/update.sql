# 更新SQL维护
# 2024年1月19日
alter table playbook modify scene_type enum('1', '2', '3', '4', '5') default '1' null comment '场景类型，1:串行中断，2:串行比较，3:串行继续，4:普通并发, 5:并发比较';
alter table scene_test_history modify scene_type enum('1', '2', '3', '4', '5') default '1' null comment '场景类型，1:串行中断，2:串行比较，3:串行继续，4:普通并发, 5:并发比较';

# 2024年2月25日
alter table scene_data
    add file_type ENUM ('1', '2', '3', '4', '5', '99') default '1' comment '文件类型，1:标准数据，2:Python脚本，3:Shell脚本，4:Bat脚本，5:Jmeter脚本，99:其他脚本' after file_name;

# 2024年4月15日
update api_definition set auto='1' where auto='是';
update api_definition set auto='0' where auto='否';
alter table api_definition change auto is_need_auto enum('1', '0') default '1' null comment '是否需自动化';
alter table api_definition
    add is_auto enum('1', '0') default '0' null comment '是否已自动化';
alter table api_definition modify api_status enum('1', '2', '3', '4') default '1' null comment '接口状态, 1:新增,2:被删除,3:被修改,4:保持原样';
alter table api_definition modify is_auto enum('1', '0') default '0' null comment '是否已自动化';
alter table api_definition modify is_auto enum('1', '-1') default '-1' null comment '是否已自动化,1:已自动化，-1:未自动化';
alter table api_definition modify is_need_auto enum('1', '-1') default '-1' null comment '是否需自动化,1:需自动化，-1:无需自动化';

# 2025年2月6日
alter table api_definition modify api_status enum('1', '2', '3', '4', '30', '31', '32', '33', '34') default '1' null comment '接口状态, 1:新增,2:被删除,3:被修改,4:保持原样,30:Header被修改，31:Path被修改，32:Query被修改，33:Body被修改，34:Resp被修改';

# 2025年4月1日
# 智能用例
CREATE TABLE IF NOT EXISTS ai_case
(
    id            int auto_increment comment '自增主键'
        primary key,
    case_number   varchar(255)                                   not null comment '用例编号',
    case_name     varchar(255)                                   not null comment '用例名称',
    case_type     varchar(16)                                    null comment '用例类型',
    priority      varchar(6)                                     null comment '优先级',
    pre_condition text                                           null comment '前置条件',
    test_range    text                                           null comment '测试范围',
    test_steps    text                                           null comment '测试步骤',
    expect_result text                                           null comment '预期结果',
    auto          enum ('0', '1', '2') default '1'               null comment '是否自动化，0:否, 1:是, 2:部分是',
    module        varchar(255)                                   null comment '所属模块',
    intro_version varchar(64)                                    null comment '引入版本',
    case_version  int                  default 1                 null comment '用例版本',
    product       varchar(64)                                    null comment '关联产品',
    source        varchar(16)                                    null comment '生成来源: DeepSeek/OpenAi/Kimi等',
    use_status    enum ('1', '2', '3') default '1'               null comment '取用状态, 1:初始, 2:取用, 3:废弃',
    modify_status enum ('1', '2', '3') default '1'               null comment '改造状态, 1:初始, 2:人工改造, 3:自动改造',
    create_user   varchar(100)                                   null comment '创建人',
    created_at    timestamp            default CURRENT_TIMESTAMP not null comment '创建时间',
    updated_at    timestamp            ON UPDATE CURRENT_TIMESTAMP  null comment '更新时间',
    deleted_at    timestamp                                      null comment '删除时间',
    constraint case_number_case_name_source_product
        unique (case_number, case_name, source, product)
)
    ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='智能用例';


# 智能数据
CREATE TABLE IF NOT EXISTS ai_data (
                                       id INT AUTO_INCREMENT PRIMARY KEY comment '自增主键',
                                       data_desc varchar(255) not null comment '数据描述',
                                       api_id varchar(255) not null comment '接口ID',
                                       app varchar(64) null comment '所属应用',
                                       source varchar(16) DEFAULT NULL COMMENT '生成来源: DeepSeek/OpenAi/Kimi等',
                                       file_name varchar(255) COMMENT '文件名称',
                                       file_type ENUM ('1', '2', '3', '4', '5', '99') default '1' comment '文件类型，1:标准数据，2:Python脚本，3:Shell脚本，4:Bat脚本，5:Jmeter脚本，99:其他脚本',
                                       file_content TEXT COMMENT '文件内容',
                                       result varchar(5) DEFAULT NULL COMMENT '测试结果',
                                       fail_reason TEXT COMMENT '失败原因',
                                       use_status ENUM('1', '2', '3') DEFAULT '1' COMMENT '取用状态, 1:初始, 2:取用, 3:废弃',
                                       modify_status ENUM('1', '2', '3') DEFAULT '1' COMMENT '改造状态, 1:初始, 2:人工改造, 3:自动改造',
                                       create_user varchar(100) DEFAULT NULL COMMENT '创建人',
                                       created_at timestamp default CURRENT_TIMESTAMP not null comment '创建时间',
                                       updated_at timestamp null comment '更新时间',
                                       deleted_at timestamp null comment '删除时间',
                                       INDEX data_desc_app (data_desc, app),
                                       UNIQUE KEY `api_id_app_data_desc` (`api_id`, `app`, `data_desc`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '智能数据';

# 智能场景
CREATE TABLE IF NOT EXISTS ai_playbook
(
    id         int unsigned auto_increment
        primary key comment '自增主键',
    playbook_desc       varchar(255)  not null comment '场景描述',
    data_file_list      text                         null comment '数据文件列表',
    playbook_type enum('1', '2', '3', '4', '5') default '1' null comment '场景类型，1:串行中断，2:串行比较，3:串行继续，4:普通并发, 5:并发比较',
    priority int(11) DEFAULT NULL COMMENT '优先级',
    source    varchar(16) DEFAULT NULL COMMENT '生成来源: DeepSeek/OpenAi/Kimi等',
    use_status ENUM('1','2','3')   DEFAULT '1' COMMENT '取用状态, 1:初始, 2:取用, 3:废弃',
    modify_status   ENUM('1','2','3')   DEFAULT '1' COMMENT '改造状态, 1:初始, 2:人工改造, 3:自动改造',
    result varchar(5)  DEFAULT NULL COMMENT '测试结果',
    fail_reason TEXT COMMENT '失败原因',
    product    varchar(64)                         null comment '所属产品',
    create_user varchar(100)  DEFAULT NULL COMMENT '创建人',
    created_at timestamp default CURRENT_TIMESTAMP not null comment '创建时间',
    updated_at timestamp                           null comment '更新时间',
    deleted_at timestamp                           null comment '删除时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='智能场景';

# 智能任务
CREATE TABLE IF NOT EXISTS ai_task
(
    id         int unsigned auto_increment
        primary key comment '自增主键',
    task_name varchar(255) NOT NULL COMMENT '任务名称',
    task_mode enum('once')  NOT NULL DEFAULT 'once' COMMENT '任务模式',
    task_type enum('data','playbook')  DEFAULT 'playbook' COMMENT '任务类型',
    source    varchar(16) DEFAULT NULL COMMENT '生成来源: DeepSeek/OpenAi/Kimi等',
    task_status enum('running','stopped','finished','not_started')  DEFAULT 'not_started' COMMENT '任务状态',
    data_list text  COMMENT '关联数据',
    playbook_list text COMMENT '关联场景',
    use_status ENUM('1','2','3')   DEFAULT '1' COMMENT '取用状态, 1:初始, 2:取用, 3:废弃',
    modify_status   ENUM('1','2','3')   DEFAULT '1' COMMENT '改造状态, 1:初始, 2:人工改造, 3:自动改造',
    product    varchar(64) null comment '所属产品',
    create_user varchar(100)  DEFAULT NULL COMMENT '创建人',
    created_at timestamp default CURRENT_TIMESTAMP not null comment '创建时间',
    updated_at timestamp                           null comment '更新时间',
    deleted_at timestamp                           null comment '删除时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='智能任务';

# 智能分析
CREATE TABLE IF NOT EXISTS ai_issue (
                                        id                  INT AUTO_INCREMENT PRIMARY KEY COMMENT '自增主键',
                                        issue_name          VARCHAR(255)                        NOT NULL COMMENT '问题名称',
                                        issue_level         VARCHAR(16)   NULL  COMMENT '问题级别: P0~P4或严重/轻微等',
                                        issue_source        ENUM('1','2','3')   NULL COMMENT '问题来源: 1:数据, 2:场景, 3:手动录入',
                                        source_name         VARCHAR(255)                      NULL COMMENT '来源名称: 数据名称/场景名称',
                                        request_data        TEXT                          NOT NULL COMMENT '请求数据: url, header, request等',
                                        response_data       TEXT                                NULL COMMENT '返回数据: response',
                                        issue_detail        TEXT                                NULL COMMENT '问题详情:可含预期结果，复现步骤等',
                                        confirm_status      ENUM('1','2','3')           DEFAULT '1' COMMENT '确认状态: 1:BUG, 2:优化, 3:误判',
                                        root_cause          TEXT                     NULL COMMENT '问题原因推测',
                                        impact_scope_analysis    TEXT                        NULL COMMENT '影响范围分析',
                                        impact_playbook  TEXT  NULL COMMENT '受影响的场景推测',
                                        impact_data  TEXT  NULL COMMENT '受影响的数据推测',
                                        resolution_status   ENUM('1','2','3','4') DEFAULT '1' COMMENT '解决状态, 1:创建, 2:解决中, 3:修复完成, 4:验证完成',
                                        again_test_result   ENUM('0','1', '2')   DEFAULT '2' COMMENT '回归测试结果, 0:失败，1:成功，2:未知',
                                        impact_test_result   ENUM('0','1', '2')   DEFAULT '2' COMMENT '受影响模块回归测试结果, 0:失败，1:成功，2:未知',
                                        product_list    TEXT null comment '关联产品， 可多产品环境回归执行',
                                        create_user varchar(100)  DEFAULT NULL COMMENT '创建人',
                                        modify_user varchar(100)  DEFAULT NULL COMMENT '修改人',
                                        created_at          TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL COMMENT '创建时间',
                                        updated_at          TIMESTAMP                           NULL ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
                                        deleted_at          TIMESTAMP                           NULL COMMENT '删除时间',
                                        INDEX idx_tracking (issue_source, source_name),
                                        UNIQUE KEY uk_issue_identity (issue_name, source_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='智能问题跟踪表';


# 智能模板
CREATE TABLE IF NOT EXISTS ai_template
(
    id         int unsigned auto_increment
        primary key comment '自增主键',
    template_name       varchar(255)  not null comment '模板名称',
    template_type enum('1', '2', '3', '4', '5', '6') default '1' null comment '模板类型，1:用例，2:数据，3:场景，4:任务, 5:Issue, 6: 报告',
    template_content text null comment '模板内容',
    use_status enum('apply', 'edit') default 'edit' null  COMMENT '生效状态: 启用/编辑',
    applicable_platform varchar(64)  NULL DEFAULT '通用' COMMENT '适用平台',
    create_user varchar(100)  DEFAULT NULL COMMENT '创建人',
    modify_user varchar(100)  DEFAULT NULL COMMENT '修改人',
    created_at timestamp default CURRENT_TIMESTAMP not null comment '创建时间',
    updated_at timestamp                           null comment '更新时间',
    deleted_at timestamp                           null comment '删除时间',
    UNIQUE KEY `template_name_template_type_applicable_platform` (`template_name`,`template_type`, `applicable_platform`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='智能模板';

# 智能报告
CREATE TABLE IF NOT EXISTS ai_report
(
    id         int unsigned auto_increment
        primary key comment '自增主键',
    report_name       varchar(255)  not null comment '报告名称',
    demand       text  not null comment '报告需求',
    `source`   varchar(16) DEFAULT NULL COMMENT '生成来源: DeepSeek/OpenAi/Kimi等',
    use_status ENUM('1','2','3')   DEFAULT '1' COMMENT '取用状态, 1:初始, 2:取用, 3:废弃',
    modify_status   ENUM('1','2','3')   DEFAULT '1' COMMENT '改造状态, 1:初始, 2:人工改造, 3:自动改造',
    report_link     varchar(255)   null comment '报告详情：超链形式',
    create_user varchar(100)  DEFAULT NULL COMMENT '创建人',
    modify_user varchar(100)  DEFAULT NULL COMMENT '修改人',
    created_at timestamp default CURRENT_TIMESTAMP not null comment '创建时间',
    updated_at timestamp                           null comment '更新时间',
    deleted_at timestamp                           null comment '删除时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='智能报告';


# 智能生成
CREATE TABLE IF NOT EXISTS ai_create
(
    id         int unsigned auto_increment
        primary key comment '自增主键',
    create_desc        text  not null comment '生成指令',
    create_user varchar(100)  DEFAULT NULL COMMENT '创建人',
    created_at timestamp default CURRENT_TIMESTAMP not null comment '创建时间',
    updated_at timestamp                           null comment '更新时间',
    deleted_at timestamp                           null comment '删除时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='生成指令';


# 智能优化
CREATE TABLE IF NOT EXISTS ai_optimize
(
    id         int unsigned auto_increment
        primary key comment '自增主键',
    optimize_desc       text not null comment '优化指令',
    create_user varchar(100)  DEFAULT NULL COMMENT '创建人',
    created_at timestamp default CURRENT_TIMESTAMP not null comment '创建时间',
    updated_at timestamp                           null comment '更新时间',
    deleted_at timestamp                           null comment '删除时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='优化指令';

alter table ai_template
    add template_content text null comment '模板内容';
alter table ai_template modify template_content text null comment '模板内容' after template_type;
# alter table ai_case
#     add pre_condition text null comment '前置条件' after priority;
# alter table ai_case
#     add test_range text null comment '测试范围' after pre_condition;
# alter table ai_case
#     add test_steps text null comment '测试步骤' after test_range;
# alter table ai_case
#     add expect_result text null comment '预期结果' after test_steps;

alter table test_case modify auto enum('0', '1', '2') default '1' null comment '是否自动化: 0:否,1:是,2:部分是';
alter table test_case
    add intro_version varchar(64) null comment '引入版本' after module;

alter table test_case modify updated_at timestamp null ON UPDATE CURRENT_TIMESTAMP comment '更新时间';
alter table test_case modify test_time timestamp null comment '测试时间';

alter table ai_template
    add append_conversion TEXT null comment '追加对话' after template_content;

alter table ai_data change data_desc name varchar(255) not null comment '数据描述';
alter table ai_playbook
    add last_file varchar(255) null comment '最近数据文件' after data_file_list;
alter table ai_data drop column file_content;

alter table ai_template modify template_type enum('1', '2', '3', '4', '5', '6', '7') default '1' null comment '模板类型，1:用例，2:数据，3:场景，4:任务, 5:Issue, 6: 报告， 7: 分析';

alter table ai_issue
    add `source` varchar(16) DEFAULT NULL COMMENT '生成来源: DeepSeek/OpenAi/Kimi等' after source_name;
alter table ai_data modify content longtext null comment '文件内容';
alter table ai_data modify file_name text null comment '文件名称';
alter table ai_issue modify request_data longtext not null comment '请求数据: url, header, request等';
alter table ai_issue modify response_data longtext null comment '返回数据: response';
alter table ai_issue modify resolution_status enum('1', '2', '3', '4', '5') default '1' null comment '解决状态, 1:创建, 2:解决中, 3:修复完成, 4:验证完成, 5:不处理';

# 2025年6月17日
alter table scene_data_test_history
    add file_type enum('1', '2', '3', '4', '5', '99') null comment '环境类型' after env_type;

# 2025年7月25日
alter table playbook change api_list data_file_list text null comment '数据文件列表';
alter table scene_test_history change api_list data_file_list text null comment '数据文件列表';
alter table ai_playbook change playbook_desc name varchar(255) not null comment '场景描述';
alter table ai_playbook change playbook_type scene_type enum('1', '2', '3', '4', '5') default '1' null comment '场景类型，1:串行中断，2:串行比较，3:串行继续，4:普通并发, 5:并发比较';

# 2026年4月20日
alter table scene_data_test_history
    add user_name varchar(100) null comment '创建人' after product;
alter table scene_test_history
    add user_name varchar(100) null comment '创建人' after product;

# 2026年4月21日
alter table product
    add private_app_prefix longtext null comment '专用应用前缀' after env_type;

# 2026年7月9日 兼容英文输入，放宽字段长度
alter table schedule modify task_name varchar(255) not null comment '任务名称';
alter table playbook modify name varchar(255) not null comment '场景描述';
alter table scene_data modify name varchar(255) not null comment '数据描述';
alter table scene_data_test_history modify name varchar(255) not null comment '数据描述';
alter table scene_test_history modify name varchar(255) not null comment '场景描述';

# 2026年7月15日 执行报告管理 - 任务ID关联 & 报告汇总表

# scene_test_history 增加 task_id 字段，关联到定时任务的某次执行
alter table scene_test_history
    add task_id varchar(100) null comment '任务执行ID: scheduleId_执行时间' after id;

# scene_data_test_history 增加 task_id 字段
alter table scene_data_test_history
    add task_id varchar(100) null comment '任务执行ID: scheduleId_执行时间' after id;

# 创建索引便于按task_id查询
alter table scene_test_history
    add index idx_task_id (task_id);
alter table scene_data_test_history
    add index idx_task_id (task_id);

# 执行报告汇总表
CREATE TABLE IF NOT EXISTS `dashboard` (
    `id` INT AUTO_INCREMENT PRIMARY KEY COMMENT '自增主键',
    `report_name` VARCHAR(255) NOT NULL COMMENT '报告名称',
    `report_type` VARCHAR(20) NOT NULL COMMENT '报告类型: global/product/app/task',
    `related_task_ids` TEXT COMMENT '关联任务ID列表(逗号分隔)',
    `related_products` TEXT COMMENT '关联产品名称列表(逗号分隔)',
    `related_apps` TEXT COMMENT '关联应用名称列表(逗号分隔)',
    `time_range_start` DATETIME COMMENT '统计时间范围开始',
    `time_range_end` DATETIME COMMENT '统计时间范围结束',
    `status` VARCHAR(20) DEFAULT 'generating' COMMENT '生成状态: generating/finished/failed',
    `creator` VARCHAR(100) COMMENT '创建人',
    `remark` TEXT COMMENT '备注',
    `report_data` LONGTEXT COMMENT '统计数据JSON',
    `created_at` DATETIME DEFAULT CURRENT_TIMESTAMP,
    `updated_at` DATETIME ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at` DATETIME,
    INDEX idx_report_type (report_type),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='执行报告汇总表';

# 2026年8月31日
alter table test_case
    add test_process longtext null comment '测试过程截图' after intro_version;
alter table test_case
    add ext_info longtext null comment '扩展信息(YAML)' after test_process;

# 2026年9月6日 用例统计
CREATE TABLE IF NOT EXISTS `case_statistics` (
    `id` INT AUTO_INCREMENT PRIMARY KEY COMMENT '自增主键',
    `name` VARCHAR(255) NOT NULL COMMENT '统计定义名称',
    `definition` LONGTEXT COMMENT 'YAML定义(ext_info + tree)',
    `intro_versions` VARCHAR(255) DEFAULT '' COMMENT '引入版多选(逗号分隔)',
    `status` VARCHAR(32) DEFAULT 'none' COMMENT '状态: none/generating/finished/failed',
    `creator` VARCHAR(64) COMMENT '创建人',
    `remark` VARCHAR(255) COMMENT '备注',
    `created_at` DATETIME DEFAULT CURRENT_TIMESTAMP,
    `updated_at` DATETIME ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at` DATETIME
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='用例统计定义表';

# 用例报告列表
CREATE TABLE IF NOT EXISTS `case_statistics_report` (
    `id` INT AUTO_INCREMENT PRIMARY KEY COMMENT '自增主键',
    `name` VARCHAR(255) NOT NULL COMMENT '报告名称',
    `related_stat_id` INT DEFAULT 0 COMMENT '关联统计定义ID(case_statistics.id)',
    `intro_versions` VARCHAR(255) DEFAULT '' COMMENT '关联引入版本(逗号分隔)',
    `stat_start_time` VARCHAR(32) DEFAULT '' COMMENT '统计开始时间(最早测试时间)',
    `stat_end_time` VARCHAR(32) DEFAULT '' COMMENT '统计结束时间(最晚测试时间)',
    `status` VARCHAR(32) DEFAULT 'finished' COMMENT '状态: generating/finished/failed',
    `creator` VARCHAR(100) COMMENT '创建人',
    `report_data` LONGTEXT COMMENT '统计数据JSON',
    `remark` VARCHAR(255) COMMENT '备注',
    `created_at` DATETIME DEFAULT CURRENT_TIMESTAMP,
    `updated_at` DATETIME ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at` DATETIME,
    INDEX idx_related_stat_id (related_stat_id),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='用例报告列表';

# 2026年9月8日 用例导出Excel模板定义(sys_parameter)
# 模板名 = JSON key；columns 数组顺序即 Excel 列顺序；
# field 支持：系统列名(case_number/case_name/module/priority/...) / test_process / ext_info.<key> / ext_info
insert into sys_parameter (name, value_list, remark) values ('testCaseExportTemplates', '{
	"标准测试用例模板": {
		"columns": [{
				"title": "用例编号",
				"field": "case_number"
			},
			{
				"title": "用例标题",
				"field": "case_name"
			},
			{
				"title": "所属模块",
				"field": "module"
			},
			{
				"title": "优先级",
				"field": "priority"
			},
			{
				"title": "前置条件",
				"field": "pre_condition"
			},
			{
				"title": "测试步骤",
				"field": "test_steps"
			},
			{
				"title": "预期结果",
				"field": "expect_result"
			},
			{
				"title": "测试过程",
				"field": "test_process"
			},
			{
				"title": "扩展-金额",
				"field": "ext_info.amount"
			},
			{
				"title": "扩展-备注",
				"field": "ext_info.note"
			}
		]
	},
	"全量模板": {
      "columns": [
        {"title": "用例编号", "field": "case_number"},
        {"title": "所属模块", "field": "module"},
        {"title": "用例标题", "field": "case_name"},
        {"title": "用例类型", "field": "case_type"},
        {"title": "优先级", "field": "priority"},
        {"title": "前置条件", "field": "pre_condition"},
        {"title": "测试范围", "field": "test_range"},
        {"title": "测试步骤", "field": "test_steps"},
        {"title": "预期结果", "field": "expect_result"},
        {"title": "是否自动化", "field": "auto"},
        {"title": "关联场景", "field": "scene"},
        {"title": "功能开发者", "field": "fun_developer"},
        {"title": "用例设计者", "field": "case_designer"},
        {"title": "用例执行者", "field": "case_executor"},
        {"title": "测试时间", "field": "test_time"},
        {"title": "测试结果", "field": "test_result"},
        {"title": "引入版本", "field": "intro_version"},
        {"title": "产品线", "field": "product"},
        {"title": "备注", "field": "remark"},
        {"title": "需求编号", "field": "ext_info.req_id"},
        {"title": "所属应用", "field": "ext_info.application"},
        {"title": "测试过程", "field": "test_process"}
      ]
    },
	"评审模板": {
		"columns": [{
				"title": "编号",
				"field": "case_number"
			},
			{
				"title": "标题",
				"field": "case_name"
			},
			{
				"title": "结论",
				"field": "test_result"
			}
		]
	}
}', '用例导出Excel模板定义：key=模板名，columns=列定义(title=表头, field=字段映射)');

alter table test_case
    add result_history longtext null comment '测试结果历史: 每行 序号|结果|执行人|时间' after test_time;

# 2026年9月8日 修复测试时间字段长度不足(Data too long)，放宽为 varchar(20)
alter table test_case modify test_time varchar(20) null comment '测试时间';
alter table test_case modify remark text null comment '备注';
alter table test_case modify case_designer varchar(64) null comment '用例设计者';
alter table test_case modify fun_developer varchar(64) null comment '功能开发者';
alter table test_case modify case_executor varchar(64) null comment '用例执行者';

alter table case_statistics_report modify intro_versions varchar(255) null comment '关联产品线';
alter table case_statistics_report
    add stat_start_time DATETIME null comment '测试时间开始时间' after remark;
alter table case_statistics_report
    add stat_end_time DATETIME null comment '测试时间结束时间' after stat_start_time;

# 2026年9月9日 用例统计增加关联产品线
alter table case_statistics
    add product varchar(255) default '' comment '关联产品线(逗号分隔)' after intro_versions;
alter table case_statistics_report
    add product varchar(255) default '' comment '关联产品线(逗号分隔)' after intro_versions;

insert into sys_parameter (name, value_list, remark) values ('supportLanguages', ' {"zh-CN": "中文", "en-US": "English"}', '');
insert into sys_parameter (name, value_list, remark) values ('caseProduct', '产品线A,产品线B', '');

# 2026年10月27日
-- AI 自动翻译（i18n 同步）
-- 1) 扩展 ai_template.template_type 枚举，加入「8: 翻译」
alter table ai_template modify template_type enum('1','2','3','4','5','6','7','8') CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci DEFAULT '1' NULL COMMENT '模板类型，1:用例，2:数据，3:场景，4:任务, 5:Issue, 6: 报告， 7: 分析, 8: 翻译';

-- 2) 默认翻译模板（幂等：按唯一键 (template_name, template_type, applicable_platform) 去重）
insert into ai_template
(template_name, template_type, template_content, append_conversion, use_status, applicable_platform, create_user)
values
    ('i18n语料翻译', '8', '你是一名专业的软件界面与业务术语翻译专家。请将下方 JSON 中每个字符串类型的"值"翻译成{目标语种}语言，并输出翻译后的 JSON。\r\n\r\n要求：\r\n1. 只翻译每个字段的值，所有键（key）保持原样不翻译；\r\n2. JSON 结构必须与输入完全一致，输出必须是合法 JSON；\r\n3. 保留占位符与特殊内容原样不译：%s、{}、{{}}、$、<...>、数字、日期、URL、接口路径、代码、变量名、产品名、字段名、模块名；\r\n4. 专有名词、品牌、系统名（如 Data4Test、GoAdmin 等）不翻译；\r\n5. 不要输出任何解释、说明或多余文字，不要使用 Markdown 代码块，只输出一个纯 JSON。\r\n\r\n待翻译内容如下：\r\n{待翻译内容}', ' ', 'apply', '通用', 'admin')
on duplicate key update
                     template_content = values(template_content),
                     use_status = 'apply';

# 2026年10月28日 用例统计增加计划排期（计划 vs 实际进度）
alter table case_statistics
    add plan longtext null comment '计划排期(YAML)：start_date/end_date/daily_count/rest_mode/holidays/workdays' after definition;

# 2026年11月5日 新增任务编排
CREATE TABLE IF NOT EXISTS `task_orchestration` (
  `id` int unsigned NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `orchestration_name` varchar(255) NOT NULL COMMENT '编排名称',
  `task_list` longtext COMMENT '关联任务名称，换行分隔，行序即步骤顺序',
  `product_list` varchar(64) DEFAULT NULL COMMENT '编排级产品(逗号分隔)，非空时覆盖所有步骤任务的产品',
  `orchestration_status` enum('running','stopped','finished','not_started') NOT NULL DEFAULT 'not_started' COMMENT '编排状态',
  `orchestration_mode` enum('cron','once','day','week') NOT NULL DEFAULT 'once' COMMENT '预留：编排模式(本期仅手动立即执行)',
  `crontab` varchar(64) DEFAULT NULL COMMENT '预留：cron表达式',
  `week` varchar(64) DEFAULT NULL COMMENT '预留：每周几',
  `time4week` varchar(64) DEFAULT NULL COMMENT '预留：每周执行小时',
  `time4day` varchar(64) DEFAULT NULL COMMENT '预留：每天执行小时',
  `remark` longtext COMMENT '备注',
  `last_at` datetime DEFAULT NULL COMMENT '上次执行时间',
  `next_at` datetime DEFAULT NULL COMMENT '预留：下次执行时间',
  `user_name` varchar(100) DEFAULT NULL COMMENT '创建人',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime DEFAULT NULL,
  `deleted_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_orchestration_name` (`orchestration_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='任务编排';

INSERT IGNORE INTO `goadmin_menu` (`id`,`parent_id`,`type`,`order`,`title`,`icon`,`uri`,`header`,`plugin_name`,`uuid`,`created_at`,`updated_at`) VALUES
(2765,203,1,20,'任务编排','fa-tasks','/info/task_orchestration','','',NULL,NOW(),NOW());

INSERT IGNORE INTO `goadmin_permissions` (`id`,`name`,`slug`,`http_method`,`http_path`,`created_at`,`updated_at`) VALUES
(301,'task_orchestration 查询','task_orchestration_query','GET','/info/task_orchestration',NOW(),NOW()),
(302,'task_orchestration 新建页面','task_orchestration_new','GET','/info/task_orchestration/new',NOW(),NOW()),
(303,'task_orchestration 编辑页面','task_orchestration_edit','GET','/info/task_orchestration/edit',NOW(),NOW()),
(304,'task_orchestration 新建','task_orchestration_insert','POST','/new/task_orchestration',NOW(),NOW()),
(305,'task_orchestration 编辑','task_orchestration_update','POST','/edit/task_orchestration',NOW(),NOW()),
(306,'task_orchestration 删除','task_orchestration_delete','POST','/delete/task_orchestration',NOW(),NOW()),
(307,'task_orchestration 导出','task_orchestration_export','POST','/export/task_orchestration',NOW(),NOW()),
(308,'task_orchestration 报告','task_orchestration_report','GET','/orchestration_dashboard',NOW(),NOW());

INSERT IGNORE INTO `goadmin_role_permissions` (`role_id`,`permission_id`,`created_at`,`updated_at`) VALUES
(1,301,NOW(),NOW()),(1,302,NOW(),NOW()),(1,303,NOW(),NOW()),(1,304,NOW(),NOW()),
(1,305,NOW(),NOW()),(1,306,NOW(),NOW()),(1,307,NOW(),NOW()),(1,308,NOW(),NOW());

-- 任务编排：导入页权限 + 角色菜单（role_menu 需显式授权，菜单才会出现在角色侧）
INSERT IGNORE INTO `goadmin_permissions` (`id`,`name`,`slug`,`http_method`,`http_path`,`created_at`,`updated_at`) VALUES
(309,'task_orchestration 导入页','task_orchestration_import','GET','/task_orchestration_import',NOW(),NOW());

INSERT IGNORE INTO `goadmin_role_permissions` (`role_id`,`permission_id`,`created_at`,`updated_at`) VALUES
(1,309,NOW(),NOW());

INSERT IGNORE INTO `goadmin_role_menu` (`role_id`,`menu_id`,`created_at`,`updated_at`) VALUES
(1,2765,NOW(),NOW());


-- 2026年12月2日
-- 用例模板：测试用例导入/导出模板独立维护（从系统参数拆出）
CREATE TABLE IF NOT EXISTS `test_case_template` (
  `id` int unsigned NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `name` varchar(255) NOT NULL COMMENT '模板名',
  `columns` text COMMENT '列定义 YAML：每行「Excel列名: 系统字段名」，从上到下',
  `remark` longtext COMMENT '备注',
  `create_user` varchar(255) DEFAULT NULL COMMENT '创建人',
  `update_user` varchar(255) DEFAULT NULL COMMENT '更新人',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime DEFAULT NULL,
  `deleted_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='测试用例导入/导出模板';

INSERT IGNORE INTO `goadmin_menu` (`id`,`parent_id`,`type`,`order`,`title`,`icon`,`uri`,`header`,`plugin_name`,`uuid`,`created_at`,`updated_at`) VALUES
(2766,216,1,13,'测试用例模板','fa-table','/info/test_case_template','','',NULL,NOW(),NOW());

INSERT IGNORE INTO `goadmin_permissions` (`id`,`name`,`slug`,`http_method`,`http_path`,`created_at`,`updated_at`) VALUES
(310,'test_case_template 查询','test_case_template_query','GET','/info/test_case_template',NOW(),NOW()),
(311,'test_case_template 新建页面','test_case_template_new','GET','/info/test_case_template/new',NOW(),NOW()),
(312,'test_case_template 编辑页面','test_case_template_edit','GET','/info/test_case_template/edit',NOW(),NOW()),
(313,'test_case_template 新建','test_case_template_insert','POST','/new/test_case_template',NOW(),NOW()),
(314,'test_case_template 编辑','test_case_template_update','POST','/edit/test_case_template',NOW(),NOW()),
(315,'test_case_template 删除','test_case_template_delete','POST','/delete/test_case_template',NOW(),NOW()),
(316,'test_case_template 导出','test_case_template_export','POST','/export/test_case_template',NOW(),NOW());

INSERT IGNORE INTO `goadmin_role_permissions` (`role_id`,`permission_id`,`created_at`,`updated_at`) VALUES
(1,310,NOW(),NOW()),(1,311,NOW(),NOW()),(1,312,NOW(),NOW()),(1,313,NOW(),NOW()),
(1,314,NOW(),NOW()),(1,315,NOW(),NOW()),(1,316,NOW(),NOW());

INSERT IGNORE INTO `goadmin_role_menu` (`role_id`,`menu_id`,`created_at`,`updated_at`) VALUES
(1,2766,NOW(),NOW());

# 2026年12月4日 任务编排新增编排状态（人工维护：编排中/编排完成/验证通过）
alter table task_orchestration
    add column `orchestration_phase` enum('orchestrating','completed','validated') NOT NULL DEFAULT 'orchestrating' COMMENT '编排状态：编排中/编排完成/验证通过' after `orchestration_status`;
