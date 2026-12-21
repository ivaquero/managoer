package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mancha/pkg/dto"
)

func auditFixture(perms ...string) *app {
	a := fixtureApp()
	a.perms.Set(append(a.perms.Peek(), perms...))
	uid := int64(1)
	a.auditFacets.Set(&dto.AuditFacets{
		Actions:   []string{"auth.login", "demand.create", "dining.reservation.create", "plan.publish"},
		Entities:  []string{"demand_entry", "dining_reservation", "plan_week", "user"},
		Users:     []dto.AuditUserOption{{ID: 1, Name: "陈场长", Role: "boss"}, {ID: 2, Name: "林主管", Role: "supervisor"}},
		HasSystem: true,
	})
	a.auditLogs.Set([]dto.AuditLogDTO{
		{ID: 103, UserID: &uid, UserName: "陈场长", UserRole: "boss", Action: "dining.reservation.create",
			Entity: "dining_reservation", EntityID: "57", Detail: json.RawMessage(`{"customer_name":"王先生","party_size":4}`),
			CreatedAt: time.Date(2026, 12, 21, 17, 30, 0, 0, time.Local)},
		{ID: 102, UserID: nil, UserName: "系统", Action: "plan.publish",
			Entity: "plan_week", EntityID: "2026-W52", Detail: json.RawMessage(`{}`),
			CreatedAt: time.Date(2026, 12, 21, 17, 28, 0, 0, time.Local)},
		{ID: 101, UserID: &uid, UserName: "陈场长", UserRole: "boss", Action: "auth.login",
			Entity: "user", EntityID: "1", Detail: json.RawMessage(`{"username":"boss"}`),
			CreatedAt: time.Date(2026, 12, 21, 17, 25, 0, 0, time.Local)},
	})
	a.auditTotal.Set(1353)
	a.auditPages.Set(68)
	a.auditPage.Set(1)
	return a
}

func TestAuditPageView(t *testing.T) {
	a := auditFixture("audit:view")
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("审计日志"); err != nil {
		t.Fatalf("click 审计日志: %v", err)
	}
	for _, want := range []string{
		"审计日志", "运营增强 · 关键写操作留痕查询（只读；不记录密码明文）",
		"当前筛选日志数", "1353", "第 1 / 68 页 · 每页 20 条",
		"操作用户", "3", "有留痕的账号数（含系统写入）",
		"动作种类", "4", "实体种类", "4",
		"操作人", "全部操作人", "动作", "全部动作", "实体", "全部实体",
		"起始日期", "结束日期", "关键词", "查询", "重置", "导出 CSV", "上一页", "下一页",
		"操作流水", "按时间倒序；详情为操作时写入的 JSON",
		"2026-12-21 17:30:00", "dining.reservation.create", "dining_reservation", "57",
		`{"customer_name":"王先生","party_size":4}`, "场长/老板",
		"系统", "plan.publish", "2026-W52", "—",
		"auth.login", "2026-12-21 17:25:00",
	} {
		if !tt.HasText(want) {
			t.Fatalf("审计日志页缺少文本 %q", want)
		}
	}
}

func TestAuditPageEmptyView(t *testing.T) {
	a := fixtureApp()
	a.perms.Set(append(a.perms.Peek(), "audit:view"))
	a.auditFacets.Set(&dto.AuditFacets{})
	a.auditLogs.Set(nil)
	a.auditTotal.Set(0)
	a.auditPages.Set(0)
	a.auditPage.Set(1)
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("审计日志"); err != nil {
		t.Fatalf("click 审计日志: %v", err)
	}
	for _, want := range []string{"当前筛选日志数", "0", "第 1 / 1 页 · 每页 20 条", "暂无符合条件的审计日志"} {
		if !tt.HasText(want) {
			t.Fatalf("空审计页缺少文本 %q", want)
		}
	}
}

func TestAuditDetailText(t *testing.T) {
	if got := auditDetailText(json.RawMessage(`{}`)); got != "—" {
		t.Fatalf("空详情应显示 —，得到 %q", got)
	}
	if got := auditDetailText(json.RawMessage(`{"username":"boss"}`)); got != `{"username":"boss"}` {
		t.Fatalf("短详情应原样显示，得到 %q", got)
	}
	long := `{"note":"` + strings.Repeat("长", 120) + `"}`
	got := auditDetailText(json.RawMessage(long))
	if !strings.HasSuffix(got, "…") || len([]rune(got)) != 97 {
		t.Fatalf("长详情应截断为 96 字符加省略号，得到 %d 字符", len([]rune(got)))
	}
}

func TestAuditOptionLabels(t *testing.T) {
	a := auditFixture("audit:view")
	if got := a.auditUserLabel(""); got != "全部操作人" {
		t.Fatalf("空用户应显示全部操作人，得到 %q", got)
	}
	if got := a.auditUserLabel("0"); got != "系统" {
		t.Fatalf("0 应显示系统，得到 %q", got)
	}
	if got := a.auditUserLabel("2"); got != "林主管（生产主管）" {
		t.Fatalf("用户标签异常：%q", got)
	}
	if got := a.auditUserLabel("9"); got != "用户#9" {
		t.Fatalf("未知用户应回退 ID，得到 %q", got)
	}
	if got := a.auditActionLabel(""); got != "全部动作" {
		t.Fatalf("空动作应显示全部动作，得到 %q", got)
	}
	if got := a.auditEntityLabel(""); got != "全部实体" {
		t.Fatalf("空实体应显示全部实体，得到 %q", got)
	}
	if got := auditRoleText(""); got != "—" {
		t.Fatalf("空角色应显示 —，得到 %q", got)
	}
	opts := a.auditUserOptions()
	if len(opts) != 4 || opts[0] != "" || opts[1] != "1" || opts[2] != "2" || opts[3] != "0" {
		t.Fatalf("用户选项异常：%v", opts)
	}
}
