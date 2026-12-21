package platform

import (
	"strings"
	"testing"

	"mancha/pkg/dto"
)

func TestNormalizeUsername(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"  lin_01 ", "lin_01", true},
		{"a.b-c", "a.b-c", true},
		{"ab", "ab", true},
		{"a", "", false},
		{"has space", "", false},
		{"中文名", "", false},
		{"user@farm", "", false},
		{strings.Repeat("a", 33), "", false},
	}
	for _, tc := range cases {
		got, err := normalizeUsername(tc.in)
		if tc.ok != (err == nil) {
			t.Fatalf("normalizeUsername(%q) err=%v want ok=%v", tc.in, err, tc.ok)
		}
		if got != tc.want {
			t.Fatalf("normalizeUsername(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeDisplayName(t *testing.T) {
	if got, err := normalizeDisplayName("  阿明  "); err != nil || got != "阿明" {
		t.Fatalf("got %q err %v", got, err)
	}
	if _, err := normalizeDisplayName("   "); err == nil {
		t.Fatal("空姓名应报错")
	}
	if _, err := normalizeDisplayName(strings.Repeat("名", 41)); err == nil {
		t.Fatal("超过 40 字符应报错")
	}
}

func TestValidatePassword(t *testing.T) {
	if err := validatePassword("密码", "12345678"); err != nil {
		t.Fatalf("8 位应通过: %v", err)
	}
	if err := validatePassword("密码", "1234567"); err == nil {
		t.Fatal("7 位应报错")
	}
	if err := validatePassword("密码", strings.Repeat("a", 73)); err == nil {
		t.Fatal("超过 72 字节应报错")
	}
}

func TestValidateAssignableRole(t *testing.T) {
	for _, role := range assignableRoles {
		if err := validateAssignableRole(role); err != nil {
			t.Fatalf("角色 %q 应合法: %v", role, err)
		}
	}
	if err := validateAssignableRole("admin"); err == nil {
		t.Fatal("未知角色应报错")
	}
}

func TestSelfChangeError(t *testing.T) {
	falseVal := false
	if err := selfChangeError(1, 1, dto.UpdateUserRequest{Active: &falseVal}); err == nil {
		t.Fatal("不能停用当前登录账号")
	}
	role := RoleSupervisor
	if err := selfChangeError(1, 1, dto.UpdateUserRequest{Role: &role}); err == nil {
		t.Fatal("不能修改当前登录账号的角色")
	}
	name := "新名字"
	if err := selfChangeError(1, 1, dto.UpdateUserRequest{DisplayName: &name}); err != nil {
		t.Fatalf("允许修改自己的姓名: %v", err)
	}
	if err := selfChangeError(2, 1, dto.UpdateUserRequest{Active: &falseVal}); err != nil {
		t.Fatalf("允许停用其他账号: %v", err)
	}
}

func TestLastBossError(t *testing.T) {
	boss := User{ID: 1, Role: RoleBoss, Active: true}
	falseVal := false
	role := RoleSupervisor
	if err := lastBossError(boss, nil, &falseVal, 0); err == nil {
		t.Fatal("唯一启用的老板不能被停用")
	}
	if err := lastBossError(boss, &role, nil, 0); err == nil {
		t.Fatal("唯一启用的老板不能被降级")
	}
	if err := lastBossError(boss, nil, &falseVal, 1); err != nil {
		t.Fatalf("还有别的启用老板时可停用: %v", err)
	}
	if err := lastBossError(boss, nil, nil, 0); err != nil {
		t.Fatalf("不改变角色/启停时不触发保护: %v", err)
	}
	other := User{ID: 2, Role: RoleSupervisor, Active: true}
	if err := lastBossError(other, nil, &falseVal, 0); err != nil {
		t.Fatalf("非老板账号不受保护: %v", err)
	}
}
