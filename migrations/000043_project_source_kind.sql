-- 000041_project_source_kind.sql
-- 项目来源（source_kind）维度进入数据分析（PM 快照协议 schema 2）
--
-- 背景：项目管理系统把 /internal/v1/dashboard/projects/snapshot 的
-- header.schema_version 从 1 升到 2，并在每个 type=project 行始终输出
-- source_kind（取值 CONTRACT/NATIVE/HISTORICAL，非空）。数据分析侧只校验、
-- 落库与查询该维度，不重新推断来源，也不改写空值。
--
-- 兼容性：
--   * schema 1（旧 PM）不带该键：解析侧按“未采集”接受并落空串，历史行不回填，
--     滚动发布期间旧 PM 仍可发布。
--   * schema 2 行缺失、空串或词表外取值：整轮 fail-closed 拒收，不半量发布。
--   * 两表同名列同义：project_projection_stage 是不可见投影暂存，dim_project 是
--     发布维表；发布走 INSERT INTO dim_project (...) SELECT ... 同一列清单，
--     因此两表必须同时具备该列。
--   * 只加列，不删除、不改写既有行；DDL 中断但版本未登记时按列存在性重入，
--     已存在则执行 SELECT 1 而不重复 ALTER。
--
-- 顺序：DA 先迁移、后二进制；旧 PM（schema 1）在滚动发布期间仍可发布。
-- 回滚：回退二进制后列可保留（schema 1 写入空串，既有读路径不读该列）。
--
-- 人工回滚（受控执行，需要 DBA 批准；正常发布流程不执行）：
-- ALTER TABLE dim_project DROP COLUMN source_kind;
-- ALTER TABLE project_projection_stage DROP COLUMN source_kind;

SET @project_projection_stage_source_kind_ddl = IF(
  (SELECT COUNT(*) FROM information_schema.columns
   WHERE table_schema=DATABASE() AND table_name='project_projection_stage'
     AND column_name='source_kind')=0,
  'ALTER TABLE project_projection_stage ADD COLUMN source_kind VARCHAR(16) NOT NULL DEFAULT '''' AFTER report_stage',
  'SELECT 1'
);
PREPARE project_projection_stage_source_kind_stmt FROM @project_projection_stage_source_kind_ddl;
EXECUTE project_projection_stage_source_kind_stmt;
DEALLOCATE PREPARE project_projection_stage_source_kind_stmt;

SET @dim_project_source_kind_ddl = IF(
  (SELECT COUNT(*) FROM information_schema.columns
   WHERE table_schema=DATABASE() AND table_name='dim_project'
     AND column_name='source_kind')=0,
  'ALTER TABLE dim_project ADD COLUMN source_kind VARCHAR(16) NOT NULL DEFAULT '''' AFTER report_stage',
  'SELECT 1'
);
PREPARE dim_project_source_kind_stmt FROM @dim_project_source_kind_ddl;
EXECUTE dim_project_source_kind_stmt;
DEALLOCATE PREPARE dim_project_source_kind_stmt;
