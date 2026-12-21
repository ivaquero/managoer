package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"mancha/pkg/dto"
)

// TestUsersManagementAgainstServer 验证运营增强 · 账号管理端到端契约：
// 新建（校验/去重）、登录、角色调整即时生效、自助改密、管理员重置、停用令牌失效与 RBAC。
func TestUsersManagementAgainstServer(t *testing.T) {
	base := os.Getenv("MANCHA_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("boss", "mancha123"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	boss, login := mustLogin(t, base, "boss")
	worker, _ := mustLogin(t, base, "worker")

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	username := "ct_u" + suffix[len(suffix)-9:]
	initialPass := "init-pass-1"
	created, err := boss.CreateUser(dto.CreateUserRequest{
		Username: username, DisplayName: "契约测试员", Role: "worker", Password: initialPass,
	})
	if err != nil {
		t.Fatalf("新建账号失败：%v", err)
	}
	if created.ID <= 0 || created.Username != username || created.Role != "worker" || !created.Active {
		t.Fatalf("新建账号响应异常：%+v", created)
	}
	if !containsString(created.Perms, "demand:view") || containsString(created.Perms, "user:manage") {
		t.Fatalf("worker 权限集合异常：%v", created.Perms)
	}

	// 校验与唯一性。
	if _, err := boss.CreateUser(dto.CreateUserRequest{Username: username, DisplayName: "重复", Role: "worker", Password: initialPass}); err == nil {
		t.Fatal("重复用户名应失败")
	}
	for _, bad := range []dto.CreateUserRequest{
		{Username: "ct_bad_role_" + suffix[len(suffix)-4:], DisplayName: "x", Role: "admin", Password: initialPass},
		{Username: "ct_short_pw_" + suffix[len(suffix)-4:], DisplayName: "x", Role: "worker", Password: "short"},
		{Username: "bad name", DisplayName: "x", Role: "worker", Password: initialPass},
	} {
		if _, err := boss.CreateUser(bad); err == nil {
			t.Fatalf("非法参数应失败：%+v", bad)
		}
	}

	// 新账号可登录；worker 不可访问报表驾驶舱，也不可管理账号。
	res, err := newAPIClient(base).Login(username, initialPass)
	if err != nil {
		t.Fatalf("新账号登录失败：%v", err)
	}
	userCl := newAPIClient(base).withToken(res.Token)
	if _, err := userCl.ReportCockpit(""); err == nil {
		t.Fatal("worker 不应访问报表驾驶舱")
	}
	if _, err := worker.CreateUser(dto.CreateUserRequest{Username: "ct_no_" + suffix[len(suffix)-6:], DisplayName: "x", Role: "worker", Password: initialPass}); err == nil {
		t.Fatal("worker 不应能新建账号")
	}
	if _, err := worker.UpdateUser(created.ID, dto.UpdateUserRequest{Active: ptrBool(false)}); err == nil {
		t.Fatal("worker 不应能修改账号")
	}
	if err := worker.ResetUserPassword(created.ID, "whatever123"); err == nil {
		t.Fatal("worker 不应能重置密码")
	}

	// 角色调整立即生效（旧令牌无需重登即可获得新权限），并更新姓名。
	sup := "supervisor"
	name := "契约主管"
	updated, err := boss.UpdateUser(created.ID, dto.UpdateUserRequest{Role: &sup, DisplayName: &name})
	if err != nil {
		t.Fatalf("调整角色失败：%v", err)
	}
	if updated.Role != "supervisor" || updated.DisplayName != name || !containsString(updated.Perms, "report:view") {
		t.Fatalf("调整后账号响应异常：%+v", updated)
	}
	if _, err := userCl.ReportCockpit(""); err != nil {
		t.Fatalf("角色调整应立即生效，旧令牌被拒绝：%v", err)
	}

	// 自我保护与不存在账号。
	if _, err := boss.UpdateUser(login.User.ID, dto.UpdateUserRequest{Active: ptrBool(false)}); err == nil {
		t.Fatal("不能停用当前登录账号")
	}
	if _, err := boss.UpdateUser(login.User.ID, dto.UpdateUserRequest{Role: &sup}); err == nil {
		t.Fatal("不能修改当前登录账号的角色")
	}
	if _, err := boss.UpdateUser(99999999, dto.UpdateUserRequest{DisplayName: &name}); err == nil {
		t.Fatal("不存在的账号应失败")
	}

	// 管理员重置密码：旧密码失效，新密码可登录。
	if err := boss.ResetUserPassword(created.ID, "reset-pass-2"); err != nil {
		t.Fatalf("重置密码失败：%v", err)
	}
	if _, err := newAPIClient(base).Login(username, initialPass); err == nil {
		t.Fatal("重置后旧密码不应可登录")
	}
	res2, err := newAPIClient(base).Login(username, "reset-pass-2")
	if err != nil {
		t.Fatalf("重置后新密码登录失败：%v", err)
	}
	userCl2 := newAPIClient(base).withToken(res2.Token)

	// 自助改密：校验原密码与重复密码，成功后新密码生效。
	if err := userCl2.ChangePassword("bad-old-pass", "final-pass-3"); err == nil {
		t.Fatal("原密码错误应失败")
	}
	if err := userCl2.ChangePassword("reset-pass-2", "reset-pass-2"); err == nil {
		t.Fatal("新旧密码相同应失败")
	}
	if err := userCl2.ChangePassword("reset-pass-2", "short"); err == nil {
		t.Fatal("新密码过短应失败")
	}
	if err := userCl2.ChangePassword("reset-pass-2", "final-pass-3"); err != nil {
		t.Fatalf("自助改密失败：%v", err)
	}
	if _, err := newAPIClient(base).Login(username, "reset-pass-2"); err == nil {
		t.Fatal("改密后旧密码不应可登录")
	}
	res3, err := newAPIClient(base).Login(username, "final-pass-3")
	if err != nil {
		t.Fatalf("改密后新密码登录失败：%v", err)
	}
	userCl3 := newAPIClient(base).withToken(res3.Token)

	// 停用后令牌立即失效且不可再登录。
	updated, err = boss.UpdateUser(created.ID, dto.UpdateUserRequest{Active: ptrBool(false)})
	if err != nil {
		t.Fatalf("停用账号失败：%v", err)
	}
	if updated.Active {
		t.Fatal("停用后 active 应为 false")
	}
	if _, err := userCl3.ReportCockpit(""); err == nil {
		t.Fatal("停用后旧令牌应立即失效")
	}
	if _, err := newAPIClient(base).Login(username, "final-pass-3"); err == nil {
		t.Fatal("停用后不应可登录")
	}

	// 默认用户列表仅返回启用账号；账号管理列表包含已停用账号。
	active, err := boss.Users()
	if err != nil {
		t.Fatalf("查询启用账号失败：%v", err)
	}
	for _, u := range active {
		if u.ID == created.ID {
			t.Fatal("默认用户列表不应包含已停用账号")
		}
		if !u.Active {
			t.Fatalf("默认用户列表应仅含启用账号：%+v", u)
		}
	}
	all, err := boss.UsersAll()
	if err != nil {
		t.Fatalf("查询全部账号失败：%v", err)
	}
	found := false
	for _, u := range all {
		if u.ID == created.ID {
			found = true
			if u.Active {
				t.Fatalf("账号管理列表中该账号应为停用状态：%+v", u)
			}
		}
	}
	if !found {
		t.Fatal("包含已停用的账号列表应返回该账号")
	}

	// 审计留痕：不记录密码明文。
	logs, err := boss.AuditLogs("user.create", "user", "", "", "", username, 1, 10)
	if err != nil {
		t.Fatalf("查询账号审计失败：%v", err)
	}
	if logs.Total < 1 || len(logs.Items) == 0 {
		t.Fatal("应存在 user.create 审计记录")
	}
	if strings.Contains(string(logs.Items[0].Detail), initialPass) {
		t.Fatalf("审计详情不应包含密码明文：%s", logs.Items[0].Detail)
	}
	upd, err := boss.AuditLogs("user.update", "user", "", "", "", username, 1, 10)
	if err != nil || upd.Total < 1 {
		t.Fatalf("应存在 user.update 审计记录：total=%d err=%v", upd.Total, err)
	}
	cpw, err := boss.AuditLogs("auth.change_password", "user", "", "", "", username, 1, 10)
	if err != nil || cpw.Total < 1 {
		t.Fatalf("应存在 auth.change_password 审计记录：total=%d err=%v", cpw.Total, err)
	}
}

func ptrBool(v bool) *bool { return &v }
