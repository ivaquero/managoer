package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"farm-platform/pkg/dto"
)

func TestParseInspectForm(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	passItems := []inspectItemInput{
		{Name: "田间卫生与杂草", Result: "pass"},
		{Name: "灌溉与排水", Result: "pass"},
		{Name: "病虫害情况", Result: "pass"},
		{Name: "农事操作规范", Result: "pass"},
		{Name: "安全防护与工具", Result: "pass"},
	}
	req, err := parseInspectForm("daily", today, "  A1 地块日检  ", " 整体良好 ", []string{"/uploads/a.jpg", "/uploads/a.jpg", "/uploads/b.png"}, passItems)
	if err != nil {
		t.Fatalf("合法检查单应通过：%v", err)
	}
	if req.CheckType != "daily" || req.Title != "A1 地块日检" || req.Note != "整体良好" || len(req.Items) != 5 {
		t.Fatalf("检查单解析异常：%+v", req)
	}
	if len(req.Photos) != 2 || req.Photos[0] != "/uploads/a.jpg" || req.Photos[1] != "/uploads/b.png" {
		t.Fatalf("照片应去重保留顺序：%v", req.Photos)
	}
	if _, err := parseInspectForm("monthly", today, "x", "", nil, passItems); err == nil || !strings.Contains(err.Error(), "检查类型不合法") {
		t.Fatalf("非法检查类型应被拒绝：%v", err)
	}
	if _, err := parseInspectForm("daily", "2099-01-01", "x", "", nil, passItems); err == nil || !strings.Contains(err.Error(), "不能晚于今天") {
		t.Fatalf("未来检查日期应被拒绝：%v", err)
	}
	if _, err := parseInspectForm("daily", today, "  ", "", nil, passItems); err == nil || !strings.Contains(err.Error(), "请填写检查主题") {
		t.Fatalf("检查主题必填：%v", err)
	}
	if _, err := parseInspectForm("daily", today, "x", "", nil, nil); err == nil || !strings.Contains(err.Error(), "至少填写一个检查项") {
		t.Fatalf("检查项必填：%v", err)
	}
	failNoRemark := []inspectItemInput{{Name: "病虫害情况", Result: "fail"}}
	if _, err := parseInspectForm("daily", today, "x", "", nil, failNoRemark); err == nil || !strings.Contains(err.Error(), "须填写问题说明") {
		t.Fatalf("异常项缺少说明应被拒绝：%v", err)
	}
	badResult := []inspectItemInput{{Name: "病虫害情况", Result: "bad"}}
	if _, err := parseInspectForm("daily", today, "x", "", nil, badResult); err == nil || !strings.Contains(err.Error(), "结果不合法") {
		t.Fatalf("非法检查结果应被拒绝：%v", err)
	}
	tooMany := make([]string, 0, 10)
	for i := 0; i < 10; i++ {
		tooMany = append(tooMany, "/uploads/p"+strings.Repeat("x", i+1)+".jpg")
	}
	if _, err := parseInspectForm("daily", today, "x", "", tooMany, passItems); err == nil || !strings.Contains(err.Error(), "最多上传 9 张照片") {
		t.Fatalf("超过 9 张照片应被拒绝：%v", err)
	}
	weekly, err := parseInspectForm("weekly", today, "周检", "", nil, []inspectItemInput{{Name: "计划执行进度", Result: "na"}})
	if err != nil || weekly.CheckType != "weekly" || weekly.Items[0].Result != "na" {
		t.Fatalf("周检应通过：%v %+v", err, weekly)
	}
}

func TestParseRectForm(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	req, err := parseRectForm(5, "13", "  病虫害情况整改 ", " 发现蚜虫 ", " 3 日内防治 ", today)
	if err != nil {
		t.Fatalf("合法整改单应通过：%v", err)
	}
	if req.InspectionID != 5 || req.ItemID == nil || *req.ItemID != 13 || req.Title != "病虫害情况整改" || req.DueDate != today {
		t.Fatalf("整改单解析异常：%+v", req)
	}
	noItem, err := parseRectForm(5, "", "整单整改", "", "", today)
	if err != nil || noItem.ItemID != nil {
		t.Fatalf("未指定检查项应允许：%v %+v", err, noItem)
	}
	if _, err := parseRectForm(0, "", "x", "", "", today); err == nil || !strings.Contains(err.Error(), "请先选择检查单") {
		t.Fatalf("未选择检查单应被拒绝：%v", err)
	}
	if _, err := parseRectForm(5, "", " ", "", "", today); err == nil || !strings.Contains(err.Error(), "请填写整改事项") {
		t.Fatalf("整改事项必填：%v", err)
	}
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	if _, err := parseRectForm(5, "", "x", "", "", yesterday); err == nil || !strings.Contains(err.Error(), "不能早于今天") {
		t.Fatalf("整改期限早于今天应被拒绝：%v", err)
	}
	if _, err := parseRectForm(5, "", "x", "", "", "2026/12/01"); err == nil || !strings.Contains(err.Error(), "格式应为 YYYY-MM-DD") {
		t.Fatalf("非法整改期限格式应被拒绝：%v", err)
	}
	badItem, err := parseRectForm(5, "abc", "x", "", "", today)
	if err != nil || badItem.ItemID != nil {
		t.Fatalf("非法检查项 ID 应忽略：%v %+v", err, badItem)
	}
}

func fixtureInspection(a *app, id int64) (dto.InspectionDTO, bool) {
	for _, x := range a.inspections.Peek() {
		if x.ID == id {
			return x, true
		}
	}
	return dto.InspectionDTO{}, false
}

func TestInspectPageRenderAndValidation(t *testing.T) {
	a := fixtureApp()
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("检查整改"); err != nil {
		t.Fatalf("click 检查整改: %v", err)
	}
	for _, want := range []string{
		"检查整改", "新建检查单", "当前：日检（预设 5 个检查项，异常项须填写问题说明）",
		"田间卫生与杂草", "病虫害情况", "保存检查单",
		"2026-W52 · 检查单 3 张（待销项 2）· 整改单 3 张（待整改 1 / 待复查 1 / 已销项 1 / 逾期 0）",
		"检查单（3）", "整改单（3）", "待整改 1 · 待复查 1 · 已销项 1 · 逾期 0 · 已升级 0",
		"A1 叶菜区日常检查", "待销项", "已闭环", "小周",
	} {
		if !tt.HasText(want) {
			t.Fatalf("检查整改页缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}

	// 1) 检查主题为空
	a.submitInspection()
	if !tt.HasText("请填写检查主题") {
		t.Fatalf("空检查主题未校验，texts=%v", tt.Texts())
	}
	// 2) 异常项未填写问题说明
	a.ifTitle.Set("A3 地块日检")
	a.ifResults[2].Set("fail")
	a.submitInspection()
	if !tt.HasText("异常检查项「病虫害情况」须填写问题说明") {
		t.Fatalf("异常项说明未校验，texts=%v", tt.Texts())
	}
	// 3) 未来检查日期
	a.ifRemarks[2].Set("叶片有蚜虫")
	a.ifDate.Set("2099-01-01")
	a.submitInspection()
	if !tt.HasText("检查日期不能晚于今天") {
		t.Fatalf("未来检查日期未校验，texts=%v", tt.Texts())
	}
	// 4) 合法表单 → 离线拦截
	a.ifDate.Set(time.Now().Format("2006-01-02"))
	a.submitInspection()
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("合法检查单离线提交未提示，texts=%v", tt.Texts())
	}
	// 5) 周检切换预设检查项
	a.ifType.Set("weekly")
	if !tt.HasText("当前：周检（预设 5 个检查项，异常项须填写问题说明）") || !tt.HasText("计划执行进度") {
		t.Fatalf("切换周检后未更新预设检查项，texts=%v", tt.Texts())
	}
	a.ifType.Set("daily")

	// 6) 检查单详情：未关联整改单的异常项可下发整改
	a.ifSelIns.Set(3)
	for _, want := range []string{
		"C1 茄子地块日检", "地块 A2 叶菜二区", "被检查人 阿明", "发现少量虫害，待下发整改",
		"茄子叶片有红蜘蛛", "下发整改", "整单下发整改", "删除检查单",
	} {
		if !tt.HasText(want) {
			t.Fatalf("检查单详情缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}
	ins3, ok := fixtureInspection(a, 3)
	if !ok {
		t.Fatal("fixture 缺少检查单 3")
	}
	var item13 dto.InspectionItemDTO
	for _, it := range ins3.Items {
		if it.ID == 13 {
			item13 = it
		}
	}
	a.startRectForItem(ins3, item13)
	if a.ifRectTitle.Peek() != "病虫害情况整改" || a.ifRectIssue.Peek() != "茄子叶片有红蜘蛛" ||
		a.ifFailItem.Peek() != "13" || a.ifRectAssignee.Peek() != "3" || a.ifRectReviewer.Peek() != "4" {
		t.Fatalf("下发整改表单未正确带入：title=%q issue=%q item=%q assignee=%q reviewer=%q",
			a.ifRectTitle.Peek(), a.ifRectIssue.Peek(), a.ifFailItem.Peek(), a.ifRectAssignee.Peek(), a.ifRectReviewer.Peek())
	}
	if !tt.HasText("来源检查单：#3 C1 茄子地块日检（日检 · 2026-12-21） · 异常检查项：病虫害情况") {
		t.Fatalf("整改单来源说明缺失，texts=%v", tt.Texts())
	}
	// 7) 整改期限早于今天 → 校验；合法 → 离线拦截
	a.ifRectDue.Set("2020-01-01")
	a.submitRectification()
	if !tt.HasText("整改期限不能早于今天") {
		t.Fatalf("过期整改期限未校验，texts=%v", tt.Texts())
	}
	a.ifRectDue.Set(time.Now().AddDate(0, 0, 2).Format("2006-01-02"))
	a.submitRectification()
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("合法整改单离线提交未提示，texts=%v", tt.Texts())
	}
	// 8) 整单下发
	a.startRectForInspection(ins3)
	if a.ifFailItem.Peek() != "" || !tt.HasText("整单整改（未关联具体检查项）") {
		t.Fatalf("整单下发整改未切换表单，texts=%v", tt.Texts())
	}
	// 9) 已关联整改单的异常项与现场照片展示
	a.ifSelIns.Set(1)
	for _, want := range []string{
		"A1 叶菜区日常检查", "田间卫生整体良好，发现蚜虫虫害需限期防治",
		"现场照片（1）", "→ 整改单 #1 · 待整改", "整改 0/1 已销项",
	} {
		if !tt.HasText(want) {
			t.Fatalf("已关联检查单详情缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}
}

func TestRectificationActionsAndGuards(t *testing.T) {
	a := fixtureApp()
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("检查整改"); err != nil {
		t.Fatalf("click 检查整改: %v", err)
	}

	// 1) 待整改单（boss 可代提交、可升级、可删除）
	a.rfSelRect.Set(1)
	for _, want := range []string{
		"选中整改单 #1 · A1 空心菜蚜虫防治 · 待整改 · 责任人 阿明 · 期限 2026-12-23 · 复查人 小周",
		"问题：检查发现空心菜叶片有蚜虫，部分叶面发黄，存在扩散风险",
		"要求：3 日内完成生物药剂防治并复查虫口密度",
		"提交整改", "选择整改照片", "已选 0/9 张", "升级督办", "删除整改单",
	} {
		if !tt.HasText(want) {
			t.Fatalf("待整改面板缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}
	a.rectifySelected(1)
	if !tt.HasText("请填写整改说明") {
		t.Fatalf("空整改说明未校验，texts=%v", tt.Texts())
	}
	a.rfRectifyNote.Set("已完成生物药剂防治，虫口密度明显下降")
	a.rectifySelected(1)
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("提交整改离线未提示，texts=%v", tt.Texts())
	}

	// 2) 待复查单（boss 可复查销项/退回）
	a.rfSelRect.Set(3)
	for _, want := range []string{
		"选中整改单 #3 · A1 灌溉沟清理 · 待复查 · 责任人 阿明 · 期限 2026-12-22 · 复查人 小周",
		"整改说明（阿明）：已清理排水沟", "复查意见", "复查通过（销项）", "退回整改",
	} {
		if !tt.HasText(want) {
			t.Fatalf("待复查面板缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}
	a.reviewSelected(3, false)
	if !tt.HasText("复查不通过须填写退回原因") {
		t.Fatalf("退回整改未要求填写原因，texts=%v", tt.Texts())
	}
	a.rfReviewNote.Set("清理不彻底，需返工")
	a.reviewSelected(3, false)
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("退回整改离线未提示，texts=%v", tt.Texts())
	}
	a.reviewSelected(3, true)
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("复查销项离线未提示，texts=%v", tt.Texts())
	}

	// 3) 已销项：只读，不显示任何操作入口
	a.rfSelRect.Set(2)
	if !tt.HasText("复查意见：记录完整，同意销项") || !tt.HasText("整改说明（阿明）：已补录复合肥 2kg 并拍照留存") {
		t.Fatalf("已销项面板缺少整改/复查记录，texts=%v", tt.Texts())
	}
	for _, txt := range tt.Texts() {
		if txt == "提交整改" || txt == "复查通过（销项）" || txt == "退回整改" || txt == "升级督办" || txt == "删除整改单" {
			t.Fatalf("已销项整改单不应出现操作 %q", txt)
		}
	}

	// 4) 升级督办与删除校验（离线）
	a.rfSelRect.Set(1)
	a.escalateSelected(1)
	if !tt.HasText("请填写升级督办说明") {
		t.Fatalf("空升级说明未校验，texts=%v", tt.Texts())
	}
	a.rfEscalateNote.Set("逾期未整改，升级督办")
	a.escalateSelected(1)
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("升级督办离线未提示，texts=%v", tt.Texts())
	}
	a.deleteRectification(1)
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("删除整改单离线未提示，texts=%v", tt.Texts())
	}
	a.deleteInspection(3)
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("删除检查单离线未提示，texts=%v", tt.Texts())
	}
}

func TestInspectRolePermissions(t *testing.T) {
	// 分区责任人（worker）：只读检查单、仅可提交指派给自己的整改
	w := fixtureApp()
	w.perms.Set([]string{"platform:read", "demand:view", "plan:view", "task:view", "task:execute", "exec:view", "exec:create", "inspect:view", "rect:view", "rect:rectify", "dashboard:view"})
	w.userID.Set(3)
	w.userName.Set("阿明")
	w.userRole.Set("worker")
	w.rectifications.Set(w.rectifications.Peek()[:1])
	w.rfSelRect.Set(1)
	tw := ui.NewTester(w.root, 1360, 860)
	defer tw.Close()
	if err := tw.Click("检查整改"); err != nil {
		t.Fatalf("click 检查整改: %v", err)
	}
	if !tw.HasText("当前角色无检查登记权限，仅可查看本人相关检查单并处理指派给自己的整改单。") {
		t.Fatalf("worker 应看到无检查登记权限说明，texts=%v", tw.Texts())
	}
	for _, want := range []string{"提交整改", "选择整改照片", "整改说明 *", "整改单（1）"} {
		if !tw.HasText(want) {
			t.Fatalf("worker 整改面板缺少文本 %q，texts=%v", want, tw.Texts())
		}
	}
	for _, txt := range tw.Texts() {
		if txt == "保存检查单" || txt == "下发整改单" || txt == "升级督办" || txt == "删除整改单" || txt == "复查通过（销项）" {
			t.Fatalf("worker 不应看到 %q", txt)
		}
	}
	w.rfRectifyNote.Set("已完成蚜虫防治")
	w.rectifySelected(1)
	if !tw.HasText("离线模式：未发送请求") {
		t.Fatalf("worker 提交整改离线未提示，texts=%v", tw.Texts())
	}

	// 检查员（inspector）：可登记检查、下发整改、复查销项；不提交整改、不升级
	ins := fixtureApp()
	ins.perms.Set([]string{"platform:read", "demand:view", "plan:view", "task:view", "exec:view", "inspect:view", "inspect:manage", "rect:view", "rect:manage", "rect:review", "dashboard:view"})
	ins.userID.Set(4)
	ins.userName.Set("小周")
	ins.userRole.Set("inspector")
	ins.rfSelRect.Set(3)
	ti := ui.NewTester(ins.root, 1360, 860)
	defer ti.Close()
	if err := ti.Click("检查整改"); err != nil {
		t.Fatalf("click 检查整改: %v", err)
	}
	for _, want := range []string{"新建检查单", "保存检查单", "下发整改单", "复查通过（销项）", "退回整改", "删除整改单"} {
		if !ti.HasText(want) {
			t.Fatalf("inspector 页面缺少文本 %q，texts=%v", want, ti.Texts())
		}
	}
	for _, txt := range ti.Texts() {
		if txt == "提交整改" || txt == "升级督办" || txt == "选择整改照片" {
			t.Fatalf("inspector 不应看到 %q", txt)
		}
	}
	// 待整改单（责任人阿明，检查员无 rect:rectify）→ 仅提示等待责任人
	ins.rfSelRect.Set(1)
	if !ti.HasText("待整改责任人 阿明 提交整改（提交后进入待复查）。") {
		t.Fatalf("inspector 查看待整改单应显示等待责任人提示，texts=%v", ti.Texts())
	}
	for _, txt := range ti.Texts() {
		if txt == "提交整改" {
			t.Fatalf("inspector 不应看到提交整改按钮")
		}
	}

	// 无检查整改权限的角色（普通员工）：页面给出无权限说明
	emp := fixtureApp()
	emp.perms.Set([]string{"platform:read", "demand:view", "task:view", "task:execute", "exec:view", "exec:create"})
	emp.userID.Set(6)
	emp.userName.Set("小李")
	emp.userRole.Set("employee")
	emp.page.Set("inspect")
	te := ui.NewTester(emp.root, 1360, 860)
	defer te.Close()
	for _, want := range []string{"检查整改", "当前角色无检查整改权限"} {
		if !te.HasText(want) {
			t.Fatalf("无权限角色页面缺少文本 %q，texts=%v", want, te.Texts())
		}
	}
	for _, txt := range te.Texts() {
		if txt == "新建检查单" || txt == "保存检查单" || txt == "下发整改单" {
			t.Fatalf("无权限角色不应看到 %q", txt)
		}
	}
}
