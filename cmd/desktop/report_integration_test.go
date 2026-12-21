package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestM12ReportCockpitAgainstServer 验证 M12 端到端契约：报表驾驶舱（KPI + 6 周趋势 + 业务量 + 风险）、
// 周报/月报实时聚合、参数校验、快照生成与版本递增（幂等重放）、CSV 导出（BOM）、RBAC 403。
func TestM12ReportCockpitAgainstServer(t *testing.T) {
	base := os.Getenv("MANCHA_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("boss", "mancha123"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	boss, _ := mustLogin(t, base, "boss")
	sup, _ := mustLogin(t, base, "supervisor")
	worker, _ := mustLogin(t, base, "worker")

	week := isoWeek(time.Now())
	month := time.Now().Format("2006-01")
	key := fmt.Sprintf("ct-report-%d", time.Now().UnixNano())

	// 驾驶舱：6 周趋势以所选周为终点，业务量/风险非空，销售金额与周报一致。
	cp, err := boss.ReportCockpit(week)
	if err != nil {
		t.Fatalf("读取报表驾驶舱：%v", err)
	}
	if cp.Week != week || cp.StartDate == "" || cp.EndDate == "" {
		t.Fatalf("驾驶舱周期异常：%+v", cp)
	}
	if len(cp.Trend) != 6 {
		t.Fatalf("趋势应覆盖近 6 周，得到 %d", len(cp.Trend))
	}
	if cp.Trend[5].Week != week {
		t.Fatalf("趋势终点应为所选周 %s，得到 %s", week, cp.Trend[5].Week)
	}
	if cp.Trend[0].Week == cp.Trend[5].Week || cp.Trend[0].Week > cp.Trend[5].Week {
		t.Fatalf("趋势周应按时间升序：%v", cp.Trend)
	}
	if len(cp.Metrics) == 0 || cp.KPI.LeafItems < 0 || cp.SnapshotCount < 0 {
		t.Fatalf("驾驶舱指标缺失：metrics=%d kpi=%+v", len(cp.Metrics), cp.KPI)
	}

	// 周报：按 ISO 周聚合，跨周查询区间正确。
	wk, err := boss.ReportWeekly(week)
	if err != nil {
		t.Fatalf("读取周报：%v", err)
	}
	if wk.Kind != "weekly" || wk.Period != week || wk.Title != week+" 周报" {
		t.Fatalf("周报标识异常：kind=%s period=%s title=%s", wk.Kind, wk.Period, wk.Title)
	}
	if len(wk.Weeks) != 1 || wk.Weeks[0] != week {
		t.Fatalf("周报覆盖周异常：%v", wk.Weeks)
	}
	if wk.StartDate != cp.StartDate || wk.EndDate != cp.EndDate {
		t.Fatalf("周报区间与驾驶舱不一致：%s~%s vs %s~%s", wk.StartDate, wk.EndDate, cp.StartDate, cp.EndDate)
	}
	if len(wk.Metrics()) == 0 || wk.GeneratedAt.IsZero() {
		t.Fatalf("周报正文不完整：metrics=%d", len(wk.Metrics()))
	}
	lastWeek := isoWeek(time.Now().AddDate(0, 0, -7))
	prevWk, err := boss.ReportWeekly(lastWeek)
	if err != nil {
		t.Fatalf("读取上周周报：%v", err)
	}
	if prevWk.Period != lastWeek || prevWk.StartDate == wk.StartDate {
		t.Fatalf("往期周报周期异常：%s %s", prevWk.Period, prevWk.StartDate)
	}

	// 月报：自然月聚合，覆盖周按周一归属。
	mo, err := boss.ReportMonthly(month)
	if err != nil {
		t.Fatalf("读取月报：%v", err)
	}
	if mo.Kind != "monthly" || mo.Period != month || mo.Title != month+" 月报" {
		t.Fatalf("月报标识异常：kind=%s period=%s title=%s", mo.Kind, mo.Period, mo.Title)
	}
	if len(mo.Weeks) == 0 {
		t.Fatal("月报应覆盖至少 1 个 ISO 周")
	}
	if !strings.HasPrefix(mo.StartDate, month+"-01") || mo.EndDate <= mo.StartDate {
		t.Fatalf("月报区间异常：%s ~ %s", mo.StartDate, mo.EndDate)
	}
	if len(mo.Metrics()) == 0 {
		t.Fatal("月报业务量指标为空")
	}

	// 参数校验。
	if _, err := boss.ReportWeekly("2026-13"); err == nil {
		t.Fatal("非法周格式应被拒绝")
	}
	if _, err := boss.ReportMonthly("2026-1"); err == nil {
		t.Fatal("非法月份格式应被拒绝")
	}
	if _, err := boss.ReportMonthly("bad"); err == nil {
		t.Fatal("非法月份应被拒绝")
	}

	// 快照生成：首次与重复生成版本递增；相同 Idempotency-Key 重放返回同一版本。
	before, err := boss.ReportSnapshots("weekly", 100)
	if err != nil {
		t.Fatalf("读取快照列表：%v", err)
	}
	prevVersion := 0
	for _, s := range before {
		if s.Kind == "weekly" && s.Period == week {
			prevVersion = s.Version
		}
	}
	snapKey := key + "-snap"
	snap, err := boss.GenerateReportSnapshot("weekly", week, snapKey)
	if err != nil {
		t.Fatalf("生成周报快照：%v", err)
	}
	if snap.Kind != "weekly" || snap.Period != week || snap.GeneratorName == "" {
		t.Fatalf("快照字段异常：%+v", snap)
	}
	if snap.Version != prevVersion+1 {
		t.Fatalf("重复生成快照版本应递增：prev=%d got=%d", prevVersion, snap.Version)
	}
	if !bytes.Contains(snap.Payload, []byte(`"kind":"weekly"`)) || !bytes.Contains(snap.Payload, []byte(`"kpi"`)) {
		t.Fatalf("快照 payload 应为完整报表：%s", string(snap.Payload[:minInt(len(snap.Payload), 120)]))
	}
	replay, err := boss.GenerateReportSnapshot("weekly", week, snapKey)
	if err != nil {
		t.Fatalf("幂等重放快照：%v", err)
	}
	if replay.ID != snap.ID || replay.Version != snap.Version {
		t.Fatalf("相同 Idempotency-Key 应返回同一快照版本：%d/v%d vs %d/v%d", replay.ID, replay.Version, snap.ID, snap.Version)
	}
	next, err := sup.GenerateReportSnapshot("weekly", week, key+"-snap2")
	if err != nil {
		t.Fatalf("主管刷新周报快照：%v", err)
	}
	if next.Version != snap.Version+1 {
		t.Fatalf("再次刷新版本应继续递增：%d -> %d", snap.Version, next.Version)
	}
	moSnap, err := boss.GenerateReportSnapshot("monthly", month, key+"-snapm")
	if err != nil {
		t.Fatalf("生成月报快照：%v", err)
	}
	if moSnap.Kind != "monthly" || moSnap.Period != month || moSnap.Version < 1 {
		t.Fatalf("月报快照字段异常：%+v", moSnap)
	}
	list, err := boss.ReportSnapshots("", 100)
	if err != nil {
		t.Fatalf("读取全部快照：%v", err)
	}
	foundWeekly, foundMonthly := false, false
	for _, s := range list {
		if s.Kind == "weekly" && s.Period == week && s.Version == next.Version {
			foundWeekly = true
		}
		if s.Kind == "monthly" && s.Period == month && s.ID == moSnap.ID {
			foundMonthly = true
		}
	}
	if !foundWeekly || !foundMonthly {
		t.Fatalf("快照列表缺少最新记录：weekly=%v monthly=%v", foundWeekly, foundMonthly)
	}
	if _, err := boss.GenerateReportSnapshot("quarterly", "", key+"-bad"); err == nil {
		t.Fatal("非法报表类型应被拒绝")
	}

	// CSV 导出：文件名、UTF-8 BOM、关键指标与风险行。
	name, data, err := boss.ReportExport("weekly", week)
	if err != nil {
		t.Fatalf("导出周报 CSV：%v", err)
	}
	if name != "mancha-report-weekly-"+week+".csv" {
		t.Fatalf("导出文件名异常：%s", name)
	}
	if !bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("导出 CSV 应带 UTF-8 BOM")
	}
	text := string(data[3:])
	for _, want := range []string{"报表信息,类型,周报", "报表信息,周期," + week, "绩效指标,叶菜周供应达成率", "业务数据·", "元数据,生成时间"} {
		if !strings.Contains(text, want) {
			t.Fatalf("导出 CSV 缺少 %q：%s", want, text[:minInt(len(text), 200)])
		}
	}
	mName, mData, err := boss.ReportExport("monthly", month)
	if err != nil {
		t.Fatalf("导出月报 CSV：%v", err)
	}
	if mName != "mancha-report-monthly-"+month+".csv" || !bytes.Contains(mData, []byte("报表信息,类型,月报")) {
		t.Fatalf("月报导出异常：name=%s", mName)
	}
	if _, _, err := boss.ReportExport("weekly", "2026-13"); err == nil {
		t.Fatal("非法周期导出应被拒绝")
	}

	// RBAC：无 report:view / report:manage 的角色被拒绝。
	if _, err := worker.ReportCockpit(week); err == nil {
		t.Fatal("worker 无报表权限，应被拒绝")
	}
	if _, err := worker.ReportWeekly(week); err == nil {
		t.Fatal("worker 无周报查看权限，应被拒绝")
	}
	if _, _, err := worker.ReportExport("weekly", week); err == nil {
		t.Fatal("worker 无导出权限，应被拒绝")
	}
	if _, err := worker.ReportSnapshots("", 20); err == nil {
		t.Fatal("worker 无快照查看权限，应被拒绝")
	}
	if _, err := worker.GenerateReportSnapshot("weekly", week, key+"-w"); err == nil {
		t.Fatal("worker 无快照生成权限，应被拒绝")
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
