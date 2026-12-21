package task

import (
	"math"
	"testing"
	"time"

	"farm-platform/internal/platform"
)

func TestValidateQuantity(t *testing.T) {
	if v, err := validateQuantity(0); err != nil || v != 0 {
		t.Fatalf("0 应为合法数量：v=%v err=%v", v, err)
	}
	if v, err := validateQuantity(12.345); err != nil || v != 12.35 {
		t.Fatalf("应四舍五入到两位小数：v=%v err=%v", v, err)
	}
	for _, bad := range []float64{-1, math.NaN(), math.Inf(1), 1000001} {
		if _, err := validateQuantity(bad); err == nil {
			t.Fatalf("数量 %v 应被拒绝", bad)
		}
	}
}

func TestNormalizeBatchCode(t *testing.T) {
	if code, err := normalizeBatchCode("  "); err != nil || code != "" {
		t.Fatalf("空批次码应允许（自动生成）：%q %v", code, err)
	}
	if code, err := normalizeBatchCode(" SC-KXC-20261219-01 "); err != nil || code != "SC-KXC-20261219-01" {
		t.Fatalf("合法批次码处理异常：%q %v", code, err)
	}
	if _, err := normalizeBatchCode("SC 01"); err == nil {
		t.Fatal("含空格批次码应被拒绝")
	}
	if _, err := normalizeBatchCode("SC/01"); err == nil {
		t.Fatal("含斜杠批次码应被拒绝")
	}
	long := ""
	for i := 0; i < 41; i++ {
		long += "A"
	}
	if _, err := normalizeBatchCode(long); err == nil {
		t.Fatal("超过 40 字批次码应被拒绝")
	}
}

func TestResolveWorkDate(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	d, err := resolveWorkDate("")
	if err != nil || d.Format("2006-01-02") != today {
		t.Fatalf("空日期应取今天：%v %v", d, err)
	}
	if _, err := resolveWorkDate(time.Now().AddDate(0, 0, 1).Format("2006-01-02")); err == nil {
		t.Fatal("未来日期应被拒绝")
	}
	if _, err := resolveWorkDate("2026/01/01"); err == nil {
		t.Fatal("非法格式应被拒绝")
	}
	if _, err := resolveWorkDate(time.Now().AddDate(0, 0, -3).Format("2006-01-02")); err != nil {
		t.Fatalf("历史日期应允许：%v", err)
	}
}

func TestEncodePhotos(t *testing.T) {
	if got := encodePhotos(nil); got != "[]" {
		t.Fatalf("空照片应编码为 []，实际 %q", got)
	}
	if got := encodePhotos([]string{"/uploads/a.jpg"}); got != `["/uploads/a.jpg"]` {
		t.Fatalf("照片编码异常：%q", got)
	}
}

func TestValidateText(t *testing.T) {
	if v, err := validateText("投入品", " 复合肥 2kg ", 200); err != nil || v != "复合肥 2kg" {
		t.Fatalf("文本修剪失败：%q %v", v, err)
	}
	if _, err := validateText("异常说明", string(make([]rune, 501)), 500); err == nil {
		t.Fatal("超长文本应被拒绝")
	}
}

func TestCanOperate(t *testing.T) {
	worker := platform.Claims{UserID: 3, Role: platform.RoleWorker}
	if !canOperate(worker, 3) {
		t.Fatal("责任人应可操作自己的任务")
	}
	if canOperate(worker, 2) {
		t.Fatal("普通责任人不应操作他人任务")
	}
	supervisor := platform.Claims{UserID: 2, Role: platform.RoleSupervisor}
	if !canOperate(supervisor, 3) {
		t.Fatal("生产主管应可代为操作任意任务")
	}
	boss := platform.Claims{UserID: 1, Role: platform.RoleBoss}
	if !canOperate(boss, 3) {
		t.Fatal("场长应可操作任意任务")
	}
}

func TestRoleExecutionPerms(t *testing.T) {
	for _, role := range []string{platform.RoleBoss, platform.RoleSupervisor, platform.RoleWorker, platform.RoleEmployee} {
		for _, perm := range []string{platform.PermExecView, platform.PermExecCreate, platform.PermTaskExecute} {
			if !platform.HasPerm(role, perm) {
				t.Fatalf("角色 %s 应拥有权限 %s", role, perm)
			}
		}
	}
	if platform.HasPerm(platform.RoleInspector, platform.PermExecCreate) {
		t.Fatal("检查员不应拥有 exec:create")
	}
	if platform.HasPerm(platform.RoleWorker, platform.PermExecManage) {
		t.Fatal("分区责任人不应拥有 exec:manage")
	}
	if !platform.HasPerm(platform.RoleSupervisor, platform.PermExecManage) {
		t.Fatal("生产主管应拥有 exec:manage")
	}
}
