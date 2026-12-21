package performance

import (
	"strings"
	"testing"

	"farm-platform/pkg/dto"
)

func TestDimSpecsCoverage(t *testing.T) {
	if len(dimSpecs) != 3 {
		t.Fatalf("应有 3 个绩效维度：%d", len(dimSpecs))
	}
	want := []string{"by_user", "by_plot", "by_variety"}
	for i, spec := range dimSpecs {
		if spec.key != want[i] {
			t.Fatalf("维度顺序异常：%s != %s", spec.key, want[i])
		}
		if spec.group == "" || spec.rectGroup == "" {
			t.Fatalf("维度 %s 缺少分组表达式", spec.key)
		}
	}
}

func TestTaskAggQuerySQL(t *testing.T) {
	userSQL := taskAggQuery(dimSpecs[0])
	for _, frag := range []string{"t.assignee_id AS dim_id", "COALESCE(u.display_name, '') AS dim_name", "er2.quantity_kg", "FROM tasks t"} {
		if !strings.Contains(userSQL, frag) {
			t.Fatalf("人维度任务 SQL 缺少 %q：%s", frag, userSQL)
		}
	}
	// 人维度无需 join planting_plans。
	if strings.Contains(userSQL, "planting_plans") {
		t.Fatalf("人维度不应 join 计划表：%s", userSQL)
	}
	plotSQL := taskAggQuery(dimSpecs[1])
	if !strings.Contains(plotSQL, "pp.plot_id AS dim_id") || !strings.Contains(plotSQL, "LEFT JOIN planting_plans pp") {
		t.Fatalf("地块维度 SQL 异常：%s", plotSQL)
	}
	varietySQL := taskAggQuery(dimSpecs[2])
	if !strings.Contains(varietySQL, "pp.variety_id AS dim_id") {
		t.Fatalf("品种维度 SQL 异常：%s", varietySQL)
	}
}

func TestRectAggQueries(t *testing.T) {
	userSQL := rectAggQuery(dimSpecs[0])
	for _, frag := range []string{"r.assignee_id AS dim_id", "r.reviewed_at::date <= r.due_date", "rect_on_time"} {
		if !strings.Contains(userSQL, frag) {
			t.Fatalf("整改按期销项 SQL 缺少 %q：%s", frag, userSQL)
		}
	}
	varietySQL := rectAggQuery(dimSpecs[2])
	if !strings.Contains(varietySQL, "rp.variety_id") || !strings.Contains(varietySQL, "planting_plans rp") {
		t.Fatalf("品种维度整改 SQL 应经任务→计划关联：%s", varietySQL)
	}
}

func TestDetailRowToDTO(t *testing.T) {
	// 无完成/无销项时比率保持 0，不产生 NaN 或除零。
	zero := detailRow{DimID: 1, DimName: "甲", Total: 3}.toDTO()
	if zero.TaskOnTimeRate != 0 || zero.ExecRecordRate != 0 || zero.RectOnTimeRate != 0 {
		t.Fatalf("零分母应保持 0 比率：%+v", zero)
	}
	row := detailRow{DimID: 2, DimName: "乙", Total: 4, Done: 2, OnTime: 1, WithExec: 2, RectClosed: 4, RectOnTime: 3}.toDTO()
	if row.TaskOnTimeRate != 0.5 || row.ExecRecordRate != 1 || row.RectOnTimeRate != 0.75 {
		t.Fatalf("比率计算异常：%+v", row)
	}
}

func TestSortDetails(t *testing.T) {
	list := []dto.PerformanceDetail{{DimID: 3}, {DimID: 1}, {DimID: 2}}
	sortDetails(list)
	for i, d := range list {
		if int(d.DimID) != i+1 {
			t.Fatalf("排序异常：%v", list)
		}
	}
}
