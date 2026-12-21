package platform

import (
	"testing"
	"time"
)

func TestWeekOfAndRange(t *testing.T) {
	// 2026-12-21 是周一，属 2026 年第 52 周（ISO 8601）
	d := time.Date(2026, 12, 21, 10, 30, 0, 0, time.Local)
	if got := WeekOf(d); got != "2026-W52" {
		t.Fatalf("WeekOf=%s, want 2026-W52", got)
	}
	start, end, err := WeekRange("2026-W52")
	if err != nil {
		t.Fatal(err)
	}
	if start.Format("2006-01-02") != "2026-12-21" || end.Format("2006-01-02") != "2026-12-28" {
		t.Fatalf("WeekRange=%s..%s", start, end)
	}
	if _, _, err := WeekRange("2026-52"); err == nil {
		t.Fatalf("非法周格式应报错")
	}
	if _, _, err := WeekRange("2026-W99"); err == nil {
		t.Fatalf("越界周应报错")
	}
}

func TestRBAC(t *testing.T) {
	if !HasPerm(RoleSupervisor, PermTaskCreate) {
		t.Errorf("生产主管应有任务创建权限")
	}
	if HasPerm(RoleWorker, PermTaskCreate) {
		t.Errorf("分区责任人不应有任务创建权限")
	}
	if HasPerm(RoleEmployee, PermDashboardView) {
		t.Errorf("普通员工不应看绩效看板")
	}
	if !HasPerm(RoleBoss, PermAuditView) {
		t.Errorf("场长应有审计查看权限")
	}
	if !HasPerm(RoleSales, PermDemandManage) || HasPerm(RoleWorker, PermDemandManage) {
		t.Errorf("需求管理权限分配不符合预期")
	}
	if !HasPerm(RoleWorker, PermDemandView) {
		t.Errorf("分区责任人应可查看需求汇总")
	}
}

func TestTokenRoundTrip(t *testing.T) {
	tm := NewTokenManager("unit-test-secret", time.Hour)
	tok, _, err := tm.Issue(User{ID: 7, Username: "boss", Role: RoleBoss})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tm.Parse(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != 7 || claims.Role != RoleBoss {
		t.Fatalf("claims=%+v", claims)
	}
	if _, err := NewTokenManager("other-secret", time.Hour).Parse(tok); err == nil {
		t.Fatalf("错误密钥应校验失败")
	}
}
