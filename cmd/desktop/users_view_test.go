package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mancha/pkg/dto"
)

func usersFixture(perms ...string) *app {
	a := fixtureApp()
	a.perms.Set(append(a.perms.Peek(), perms...))
	a.userID.Set(1)
	a.userName.Set("陈场长")
	a.userRole.Set("boss")
	accounts := []dto.User{
		{ID: 1, Username: "boss", DisplayName: "陈场长", Role: "boss", Active: true, CreatedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)},
		{ID: 2, Username: "supervisor", DisplayName: "林主管", Role: "supervisor", Active: true, CreatedAt: time.Date(2026, 12, 1, 9, 5, 0, 0, time.Local)},
		{ID: 3, Username: "worker", DisplayName: "阿明", Role: "worker", Active: true, CreatedAt: time.Date(2026, 12, 1, 9, 10, 0, 0, time.Local)},
		{ID: 4, Username: "inspector", DisplayName: "小周", Role: "inspector", Active: false, CreatedAt: time.Date(2026, 12, 1, 9, 15, 0, 0, time.Local)},
	}
	a.accounts.Set(accounts)
	a.nuRole.Set("worker")
	a.auUser.Set("3")
	a.auRole.Set("supervisor")
	return a
}

func TestUsersPageView(t *testing.T) {
	a := usersFixture("user:manage")
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("账号管理"); err != nil {
		t.Fatalf("click 账号管理: %v", err)
	}
	for _, want := range []string{
		"账号管理", "运营增强 · 账号启停、角色调整与密码维护（仅场长/老板可管理账号）",
		"账号总数", "4", "启用账号", "3", "我的账号", "陈场长（场长/老板）", "角色数量", "8",
		"修改我的密码", "所有角色可用；需校验原密码，新密码至少 8 位", "原密码", "新密码", "确认新密码", "更新密码",
		"新建账号", "用户名", "姓名", "角色", "初始密码", "创建账号",
		"账号维护", "目标账号", "新角色", "调整角色", "重置密码",
		"账号列表", "停用后该账号令牌立即失效；角色变更立即生效",
	} {
		if !tt.HasText(want) {
			t.Fatalf("账号管理页缺少文本 %q", want)
		}
	}
	tt.Scroll(ui.Point{X: 1020, Y: 300}, 0, 700)
	tt.Frame()
	for _, want := range []string{
		"boss", "supervisor", "worker", "inspector",
		"林主管", "阿明", "小周", "场长/老板", "生产主管", "检查员",
		"当前登录", "启用", "停用", "2026-12-01 09:00", "2026-12-01 09:15",
	} {
		if !tt.HasText(want) {
			t.Fatalf("滚动后账号管理页缺少文本 %q", want)
		}
	}
	if tt.HasText("账号管理需要 user:manage 权限") {
		t.Fatal("具 user:manage 时不应显示只读提示")
	}
}

func TestUsersPageViewReadOnly(t *testing.T) {
	a := usersFixture()
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("账号管理"); err != nil {
		t.Fatalf("click 账号管理: %v", err)
	}
	for _, want := range []string{
		"账号管理", "修改我的密码", "更新密码", "账号管理需要 user:manage 权限", "当前账号仅可修改自己的密码",
	} {
		if !tt.HasText(want) {
			t.Fatalf("只读账号管理页缺少文本 %q", want)
		}
	}
	for _, hidden := range []string{"新建账号", "创建账号", "账号维护", "调整角色", "账号列表", "创建账号"} {
		if tt.HasText(hidden) {
			t.Fatalf("无 user:manage 不应渲染 %q", hidden)
		}
	}
}

func TestAccountLabels(t *testing.T) {
	a := usersFixture("user:manage")
	if got := accountRoleLabel(""); got != "请选择角色" {
		t.Fatalf("空角色标签 = %q", got)
	}
	if got := accountRoleLabel("warehouse"); got != "仓管" {
		t.Fatalf("角色标签 = %q", got)
	}
	if got := a.accountUserLabel(""); got != "请选择账号" {
		t.Fatalf("空账号标签 = %q", got)
	}
	if got := a.accountUserLabel("3"); got != "阿明（分区责任人）" {
		t.Fatalf("账号标签 = %q", got)
	}
	if got := a.accountUserLabel("4"); got != "小周（检查员） · 已停用" {
		t.Fatalf("停用账号标签 = %q", got)
	}
	if got := a.accountUserLabel("99"); got != "账号 #99" {
		t.Fatalf("未知账号标签 = %q", got)
	}
	if n := activeUserCount(a.accounts.Peek()); n != 3 {
		t.Fatalf("启用账号数 = %d", n)
	}
	// ensureUserDefaults 在未选择时预选非当前登录账号。
	b := usersFixture("user:manage")
	b.auUser.Set("")
	b.ensureUserDefaults(b.users.Peek())
	if got := b.auUser.Peek(); got != "2" {
		t.Fatalf("默认目标账号 = %q", got)
	}
}
