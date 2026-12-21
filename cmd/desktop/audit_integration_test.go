package main

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestAuditLogAgainstServer 验证运营增强 · 审计日志端到端契约：
// 分页倒序、操作人/动作/实体/日期/关键词过滤、筛选项、参数校验、CSV 导出（BOM）与 RBAC。
func TestAuditLogAgainstServer(t *testing.T) {
	base := os.Getenv("MANCHA_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("boss", "mancha123"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	boss, login := mustLogin(t, base, "boss")
	sup, _ := mustLogin(t, base, "supervisor")
	worker, _ := mustLogin(t, base, "worker")
	emp, _ := mustLogin(t, base, "employee")
	bossID := login.User.ID

	// 默认分页与倒序。
	p1, err := boss.AuditLogs("", "", "", "", "", "", 1, 10)
	if err != nil {
		t.Fatalf("查询审计日志失败：%v", err)
	}
	if p1.Page != 1 || p1.PageSize != 10 || len(p1.Items) == 0 || p1.Total < int64(len(p1.Items)) {
		t.Fatalf("分页信息异常：page=%d size=%d items=%d total=%d", p1.Page, p1.PageSize, len(p1.Items), p1.Total)
	}
	wantPages := int((p1.Total + 9) / 10)
	if p1.Pages != wantPages {
		t.Fatalf("总页数应为 %d，得到 %d", wantPages, p1.Pages)
	}
	for i, it := range p1.Items {
		if it.ID <= 0 || it.Action == "" || it.CreatedAt.IsZero() {
			t.Fatalf("日志字段缺失：%+v", it)
		}
		if it.UserID != nil && it.UserName == "" {
			t.Fatalf("日志应带操作人姓名：%+v", it)
		}
		if len(it.Detail) == 0 {
			t.Fatalf("日志详情应为 JSON 对象：%+v", it)
		}
		if i > 0 && it.CreatedAt.After(p1.Items[i-1].CreatedAt) {
			t.Fatalf("日志应按时间倒序：%v 晚于 %v", it.CreatedAt, p1.Items[i-1].CreatedAt)
		}
	}
	if p1.Pages > 1 {
		p2, err := boss.AuditLogs("", "", "", "", "", "", 2, 10)
		if err != nil {
			t.Fatalf("查询第二页失败：%v", err)
		}
		if len(p2.Items) == 0 || p2.Items[0].ID == p1.Items[0].ID {
			t.Fatal("第二页应与第一页内容不同")
		}
	}

	// 动作 / 实体过滤。
	byAction, err := boss.AuditLogs("auth.login", "", "", "", "", "", 1, 20)
	if err != nil {
		t.Fatalf("按动作过滤失败：%v", err)
	}
	if byAction.Total == 0 || len(byAction.Items) == 0 {
		t.Fatal("auth.login 应存在日志")
	}
	for _, it := range byAction.Items {
		if it.Action != "auth.login" {
			t.Fatalf("动作过滤不纯：%s", it.Action)
		}
	}
	byEntity, err := boss.AuditLogs("", "user", "", "", "", "", 1, 20)
	if err != nil {
		t.Fatalf("按实体过滤失败：%v", err)
	}
	if byEntity.Total == 0 {
		t.Fatal("entity=user 应存在日志")
	}
	for _, it := range byEntity.Items {
		if it.Entity != "user" {
			t.Fatalf("实体过滤不纯：%s", it.Entity)
		}
	}

	// 操作人过滤：正整数用户 ID；0 表示系统（user_id 为空）。
	byUser, err := boss.AuditLogs("", "", fmt.Sprint(bossID), "", "", "", 1, 20)
	if err != nil {
		t.Fatalf("按操作人过滤失败：%v", err)
	}
	if byUser.Total == 0 {
		t.Fatal("场长应有操作日志")
	}
	for _, it := range byUser.Items {
		if it.UserID == nil || *it.UserID != bossID {
			t.Fatalf("操作人过滤不纯：%+v", it)
		}
	}
	sys, err := boss.AuditLogs("", "", "0", "", "", "", 1, 20)
	if err != nil {
		t.Fatalf("按系统过滤失败：%v", err)
	}
	for _, it := range sys.Items {
		if it.UserID != nil {
			t.Fatalf("系统过滤应仅返回 user_id 为空的日志：%+v", it)
		}
	}

	// 关键词匹配详情与动作；不记录密码。
	q, err := boss.AuditLogs("auth.login", "", "", "", "", "boss", 1, 10)
	if err != nil {
		t.Fatalf("关键词过滤失败：%v", err)
	}
	if q.Total == 0 {
		t.Fatal("关键词 boss 应命中登录详情")
	}
	for _, it := range q.Items {
		if it.Action != "auth.login" || !strings.Contains(string(it.Detail), "boss") {
			t.Fatalf("关键词过滤不纯：%+v", it)
		}
	}
	pw, err := boss.AuditLogs("", "", "", "", "", "mancha123", 1, 10)
	if err != nil {
		t.Fatalf("密码关键词查询失败：%v", err)
	}
	if pw.Total != 0 {
		t.Fatalf("审计日志不应记录密码明文，命中 %d 条", pw.Total)
	}

	// 日期过滤：今日含首含尾；未来日期无结果。
	today := time.Now().Format("2006-01-02")
	day, err := boss.AuditLogs("auth.login", "", "", today, today, "", 1, 5)
	if err != nil {
		t.Fatalf("按日期过滤失败：%v", err)
	}
	if day.Total == 0 {
		t.Fatal("今日应有登录审计")
	}
	future, err := boss.AuditLogs("", "", "", "2099-01-01", "2099-01-31", "", 1, 5)
	if err != nil {
		t.Fatalf("未来日期查询失败：%v", err)
	}
	if future.Total != 0 || len(future.Items) != 0 || future.Pages != 0 {
		t.Fatalf("未来日期应无日志：%+v", future)
	}

	// 参数校验。
	if _, err := boss.AuditLogs("", "", "", "2026-13-01", "", "", 1, 20); err == nil {
		t.Fatal("非法起始日期应被拒绝")
	}
	if _, err := boss.AuditLogs("", "", "", "2026-12-22", "2026-12-21", "", 1, 20); err == nil {
		t.Fatal("起始日期晚于结束日期应被拒绝")
	}
	if _, err := boss.AuditLogs("", "", "", "", "", "", 1, 101); err == nil {
		t.Fatal("page_size 超过 100 应被拒绝")
	}
	if err := boss.do(http.MethodGet, "/api/v1/audit-logs?page=0", nil, nil, ""); err == nil {
		t.Fatal("page=0 应被拒绝")
	}
	if err := boss.do(http.MethodGet, "/api/v1/audit-logs?user_id=-1", nil, nil, ""); err == nil {
		t.Fatal("负数 user_id 应被拒绝")
	}

	// 筛选项。
	facets, err := boss.AuditFacets()
	if err != nil {
		t.Fatalf("查询审计筛选项失败：%v", err)
	}
	if len(facets.Actions) == 0 || len(facets.Entities) == 0 || len(facets.Users) == 0 {
		t.Fatalf("筛选项不应为空：%+v", facets)
	}
	if !containsString(facets.Actions, "auth.login") || !containsString(facets.Entities, "user") {
		t.Fatalf("筛选项缺少基础动作/实体：%+v", facets)
	}
	hitUser := false
	for _, u := range facets.Users {
		if u.ID == bossID && u.Name != "" {
			hitUser = true
		}
	}
	if !hitUser {
		t.Fatalf("筛选项应包含场长：%+v", facets.Users)
	}

	// CSV 导出：BOM、表头、行内容与文件名。
	name, data, err := boss.AuditExport("auth.login", "", "", "", "", "boss")
	if err != nil {
		t.Fatalf("导出审计日志失败：%v", err)
	}
	if !strings.HasPrefix(name, "mancha-audit-") || !strings.HasSuffix(name, ".csv") {
		t.Fatalf("导出文件名异常：%s", name)
	}
	if len(data) < 3 || string(data[:3]) != "\xEF\xBB\xBF" {
		t.Fatal("导出的 CSV 应带 UTF-8 BOM")
	}
	recs, err := csv.NewReader(strings.NewReader(string(data[3:]))).ReadAll()
	if err != nil {
		t.Fatalf("解析导出 CSV 失败：%v", err)
	}
	if len(recs) < 2 {
		t.Fatalf("导出应包含表头与至少一行数据：%d 行", len(recs))
	}
	wantHeader := []string{"日志ID", "时间", "操作人", "角色", "动作", "实体", "实体ID", "详情"}
	for i, h := range wantHeader {
		if recs[0][i] != h {
			t.Fatalf("CSV 表头第 %d 列应为 %q，得到 %q", i, h, recs[0][i])
		}
	}
	for _, rec := range recs[1:] {
		if rec[4] != "auth.login" || rec[2] != "陈场长" || !strings.Contains(rec[7], "boss") {
			t.Fatalf("导出记录与过滤条件不符：%v", rec)
		}
	}

	// RBAC：仅场长拥有 audit:view；主管、员工均 403。
	for _, tc := range []struct {
		name string
		cl   apiClient
	}{
		{"supervisor", sup}, {"worker", worker}, {"employee", emp},
	} {
		if _, err := tc.cl.AuditLogs("", "", "", "", "", "", 1, 20); err == nil {
			t.Fatalf("%s 不应可查询审计日志", tc.name)
		}
		if _, err := tc.cl.AuditFacets(); err == nil {
			t.Fatalf("%s 不应可查询审计筛选项", tc.name)
		}
		if _, _, err := tc.cl.AuditExport("", "", "", "", "", ""); err == nil {
			t.Fatalf("%s 不应可导出审计日志", tc.name)
		}
	}
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
