package migration

import (
	"strings"
	"testing"

	"github.com/unified-identity-auth-platform/data-analysis/migrations"
)

// TestEmbeddedMigrationAddsProjectSourceKind 验证 source_kind 增量迁移的编号、
// 加列语义与安全边界：投影暂存与发布维表同步加列、默认空串表示未采集，
// 任何删列、历史回填与 schema_version 改写都不允许。
func TestEmbeddedMigrationAddsProjectSourceKind(t *testing.T) {
	t.Parallel()

	items, err := Load(migrations.Files)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	const name = "project_source_kind"
	var (
		sourceKind    string
		foundVersion  uint64
		previousItems []Item
	)
	for _, item := range items {
		if item.Name == name {
			sourceKind, foundVersion = item.SQL, item.Version
			break
		}
		previousItems = append(previousItems, item)
	}
	if sourceKind == "" {
		t.Fatalf("embedded migrations do not contain a %s migration", name)
	}
	// 版本必须紧接在既有历史（000042 指标事实代次）之后；Load 已校验 000001..N 连续。
	if foundVersion != 43 {
		t.Fatalf("migration version = %d, want 43", foundVersion)
	}
	if len(previousItems) != 42 || previousItems[len(previousItems)-1].Name != "metric_fact_generations" {
		t.Fatalf("source kind 迁移没有接在既有历史之后：%d 个前置迁移", len(previousItems))
	}

	for _, fragment := range []string{
		// 投影暂存与发布维表必须同列：发布是 INSERT ... SELECT 同一列清单。
		// 源码里 '''' 是 MySQL 字符串字面量对空串 '' 的转义，EXECUTE 后为 DEFAULT ''。
		"ALTER TABLE project_projection_stage ADD COLUMN source_kind VARCHAR(16) NOT NULL DEFAULT '''' AFTER report_stage",
		"ALTER TABLE dim_project ADD COLUMN source_kind VARCHAR(16) NOT NULL DEFAULT '''' AFTER report_stage",
		// 可重入守卫：列存在时不再 ALTER，DDL 中断后重跑安全。
		"information_schema.columns",
		"table_name='project_projection_stage'",
		"table_name='dim_project'",
		"column_name='source_kind'",
		"PREPARE project_projection_stage_source_kind_stmt FROM @project_projection_stage_source_kind_ddl",
		"PREPARE dim_project_source_kind_stmt FROM @dim_project_source_kind_ddl",
		"DEALLOCATE PREPARE project_projection_stage_source_kind_stmt",
		"DEALLOCATE PREPARE dim_project_source_kind_stmt",
	} {
		if !strings.Contains(sourceKind, fragment) {
			t.Errorf("source kind migration missing %q", fragment)
		}
	}

	// 破坏性语句与历史回填一条都不允许（回滚 DDL 只作为注释块提供）。
	// 同时确认可执行语句不触碰快照 schema_version（版本升级属于协议，不是 DDL）。
	for _, line := range strings.Split(sourceKind, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		if strings.Contains(strings.ToLower(trimmed), "schema_version") {
			t.Errorf("source kind migration executes schema_version change: %s", trimmed)
		}
		for _, forbidden := range []string{"DROP TABLE", "DROP COLUMN", "TRUNCATE", "DELETE FROM", "UPDATE DIM_PROJECT", "UPDATE PROJECT_PROJECTION_STAGE"} {
			if strings.Contains(strings.ToUpper(trimmed), forbidden) {
				t.Errorf("source kind migration executes destructive/backfill statement %q: %s", forbidden, trimmed)
			}
		}
	}

	// 对称人工回滚 DDL：注释块给出逆序删列，供受控回滚使用。
	for _, fragment := range []string{
		"-- ALTER TABLE dim_project DROP COLUMN source_kind",
		"-- ALTER TABLE project_projection_stage DROP COLUMN source_kind",
	} {
		if !strings.Contains(sourceKind, fragment) {
			t.Errorf("source kind migration missing rollback hint %q", fragment)
		}
	}
}
