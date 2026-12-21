package inspection

import (
	"strings"
	"testing"
	"time"

	"farm-platform/internal/platform"
)

func TestResolveCheckDate(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	d, err := resolveCheckDate("")
	if err != nil || d.Format("2006-01-02") != today {
		t.Fatalf("空检查日期应默认当天：%v %v", d, err)
	}
	if _, err := resolveCheckDate(today); err != nil {
		t.Fatalf("当天检查日期应允许：%v", err)
	}
	if _, err := resolveCheckDate(time.Now().AddDate(0, 0, -1).Format("2006-01-02")); err != nil {
		t.Fatalf("历史检查日期应允许：%v", err)
	}
	if _, err := resolveCheckDate(time.Now().AddDate(0, 0, 1).Format("2006-01-02")); err == nil || !strings.Contains(err.Error(), "不能晚于今天") {
		t.Fatalf("未来检查日期应被拒绝：%v", err)
	}
	if _, err := resolveCheckDate("2026/12/01"); err == nil {
		t.Fatal("非法日期格式应被拒绝")
	}
}

func TestResolveDueDate(t *testing.T) {
	if _, err := resolveDueDate(""); err == nil || !strings.Contains(err.Error(), "整改期限") {
		t.Fatalf("空整改期限应被拒绝：%v", err)
	}
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	if _, err := resolveDueDate(yesterday); err == nil || !strings.Contains(err.Error(), "不能早于今天") {
		t.Fatalf("早于今天的整改期限应被拒绝：%v", err)
	}
	today := time.Now().Format("2006-01-02")
	if d, err := resolveDueDate(today); err != nil || d.Format("2006-01-02") != today {
		t.Fatalf("当天整改期限应允许：%v %v", d, err)
	}
	if _, err := resolveDueDate("not-a-date"); err == nil {
		t.Fatal("非法整改期限格式应被拒绝")
	}
}

func TestValidateTextAndPhotosCodec(t *testing.T) {
	v, err := validateText("检查主题", "  追肥检查  ", 120)
	if err != nil || v != "追肥检查" {
		t.Fatalf("应去除首尾空白：%q %v", v, err)
	}
	if _, err := validateText("检查主题", strings.Repeat("字", 121), 120); err == nil || !strings.Contains(err.Error(), "不能超过 120 字") {
		t.Fatalf("超长文本应被拒绝：%v", err)
	}
	if got := encodePhotos(nil); got != "[]" {
		t.Fatalf("nil 照片应编码为空数组：%q", got)
	}
	raw := encodePhotos([]string{"/uploads/a.jpg", "/uploads/b.png"})
	got := decodePhotos(raw)
	if len(got) != 2 || got[0] != "/uploads/a.jpg" || got[1] != "/uploads/b.png" {
		t.Fatalf("照片编解码不一致：%v", got)
	}
	if got := decodePhotos("not-json"); len(got) != 0 {
		t.Fatalf("非法 JSON 应返回空切片：%v", got)
	}
}

func TestEnumAndLabelHelpers(t *testing.T) {
	if len(CheckTypes) != 2 || CheckTypes[0] != "daily" || CheckTypes[1] != "weekly" {
		t.Fatalf("检查类型定义异常：%v", CheckTypes)
	}
	if len(ItemResults) != 3 || len(RectStatuses) != 3 {
		t.Fatalf("枚举定义异常：%v %v", ItemResults, RectStatuses)
	}
	if checkTypeLabel("weekly") != "周检" || checkTypeLabel("daily") != "日检" {
		t.Fatal("检查类型标签异常")
	}
	if rectStatusLabel("pending") != "待整改" || rectStatusLabel("submitted") != "待复查" || rectStatusLabel("closed") != "已销项" {
		t.Fatal("整改单状态标签异常")
	}
}

func TestWorkerScopeExcludesPlotOwnership(t *testing.T) {
	// 分区责任人可见范围不得仅凭地块归属扩张，否则同地块上与其无关的检查单会泄露。
	if strings.Contains(workerScope, "plots") || strings.Contains(workerScope, "owner_user_id") {
		t.Fatalf("workerScope 不应按地块归属过滤：%s", workerScope)
	}
	// 必须保留：被检查人、本人整改单、本人任务三条路径。
	for _, frag := range []string{"i.target_user_id = ?", "r.assignee_id = ?", "t2.assignee_id = ?"} {
		if !strings.Contains(workerScope, frag) {
			t.Fatalf("workerScope 缺少可见路径 %q：%s", frag, workerScope)
		}
	}
}

func TestRoleInspectRectPerms(t *testing.T) {
	has := func(role, perm string) bool { return platform.HasPerm(role, perm) }
	// 场长拥有全部检查整改权限
	for _, p := range []string{
		platform.PermInspectView, platform.PermInspectManage, platform.PermRectView,
		platform.PermRectManage, platform.PermRectRectify, platform.PermRectReview, platform.PermRectEscalate,
	} {
		if !has(platform.RoleBoss, p) {
			t.Fatalf("boss 应拥有 %s", p)
		}
	}
	// 生产主管：检查、整改督办、复查与升级
	for _, p := range []string{
		platform.PermInspectView, platform.PermInspectManage, platform.PermRectView,
		platform.PermRectManage, platform.PermRectRectify, platform.PermRectReview, platform.PermRectEscalate,
	} {
		if !has(platform.RoleSupervisor, p) {
			t.Fatalf("supervisor 应拥有 %s", p)
		}
	}
	// 检查员：检查表、问题登记、复查销项；不负责整改提交与升级督办
	for _, p := range []string{platform.PermInspectView, platform.PermInspectManage, platform.PermRectView, platform.PermRectManage, platform.PermRectReview} {
		if !has(platform.RoleInspector, p) {
			t.Fatalf("inspector 应拥有 %s", p)
		}
	}
	for _, p := range []string{platform.PermRectRectify, platform.PermRectEscalate} {
		if has(platform.RoleInspector, p) {
			t.Fatalf("inspector 不应拥有 %s", p)
		}
	}
	// 分区责任人：查看与提交本人整改，不可下发/复查/升级
	for _, p := range []string{platform.PermInspectView, platform.PermRectView, platform.PermRectRectify} {
		if !has(platform.RoleWorker, p) {
			t.Fatalf("worker 应拥有 %s", p)
		}
	}
	for _, p := range []string{platform.PermInspectManage, platform.PermRectManage, platform.PermRectReview, platform.PermRectEscalate} {
		if has(platform.RoleWorker, p) {
			t.Fatalf("worker 不应拥有 %s", p)
		}
	}
	// 普通员工、仓管、销售、加工不参与检查整改
	for _, role := range []string{platform.RoleEmployee, platform.RoleWarehouse, platform.RoleSales, platform.RoleProcessor} {
		for _, p := range []string{platform.PermInspectView, platform.PermInspectManage, platform.PermRectView, platform.PermRectManage, platform.PermRectRectify, platform.PermRectReview, platform.PermRectEscalate} {
			if has(role, p) {
				t.Fatalf("%s 不应拥有 %s", role, p)
			}
		}
	}
	// 检查员可上传问题照片（上传接口放行 inspect:manage），普通员工可通过 exec:create 上传执行照片
	if !has(platform.RoleInspector, platform.PermInspectManage) || !has(platform.RoleEmployee, platform.PermExecCreate) {
		t.Fatal("上传放行权限组合异常")
	}
}
