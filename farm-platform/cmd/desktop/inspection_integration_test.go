package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
)

func findInspection(list []dto.InspectionDTO, id int64) *dto.InspectionDTO {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

func findRectification(list []dto.RectificationDTO, id int64) *dto.RectificationDTO {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

func mustContain(t *testing.T, err error, want, label string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s：应返回错误（期望含「%s」）", label, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("%s：错误信息应含「%s」，实际：%v", label, want, err)
	}
}

func mustPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.SetRGBA(0, 0, color.RGBA{R: 60, G: 160, B: 90, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// TestM4InspectionLifecycleAgainstServer 验证桌面端 M4 客户端契约：
// 检查单（自动闭环/异常必填说明/未来日期拒绝/照片带入/编辑）、整改单闭环（下发→提交→退回→再提交→销项→检查单联动）、
// 复查人默认检查人、权限矩阵（检查员/工人/普通员工/管理角色）、数据范围、升级督办与删除守卫、看板整改指标。
func TestM4InspectionLifecycleAgainstServer(t *testing.T) {
	base := os.Getenv("FARM_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("supervisor", "farm123456"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	sup, _ := mustLogin(t, base, "supervisor")
	worker, _ := mustLogin(t, base, "worker")
	insp, _ := mustLogin(t, base, "inspector")
	emp, _ := mustLogin(t, base, "employee")

	users, err := sup.Users()
	if err != nil || len(users) == 0 {
		t.Fatalf("users: %v len=%d", err, len(users))
	}
	var workerID, inspID, bossID int64
	for _, u := range users {
		switch u.Role {
		case "worker":
			workerID = u.ID
		case "inspector":
			inspID = u.ID
		case "boss":
			bossID = u.ID
		}
	}
	if workerID == 0 || inspID == 0 || bossID == 0 {
		t.Fatalf("缺少演示账号（worker/inspector/boss）：%+v", users)
	}
	plots, err := sup.Plots()
	if err != nil || len(plots) == 0 {
		t.Fatalf("plots: %v len=%d", err, len(plots))
	}
	plotID := plots[0].ID
	ts := time.Now().Format("150405.000")
	today := time.Now().Format("2006-01-02")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	due := time.Now().AddDate(0, 0, 2).Format("2006-01-02")
	pngBytes := mustPNG(t)

	// 上传：检查员可上传问题照片（inspect:manage 已放行上传）
	upInsp, err := insp.UploadImageBytes("inspect-m4.png", pngBytes)
	if err != nil {
		t.Fatalf("检查员上传检查照片失败：%v", err)
	}
	upWorker, err := worker.UploadImageBytes("rectify-m4.png", pngBytes)
	if err != nil {
		t.Fatalf("责任人上传整改照片失败：%v", err)
	}

	createdIns := map[int64]bool{}
	defer func() {
		// 清理：先处理各检查单下未销项整改单（已升级的需先销项才能随检查单软删），再删除检查单
		for id := range createdIns {
			rects, err := sup.Rectifications(id)
			if err != nil {
				continue
			}
			for _, r := range rects {
				if r.Status == "closed" {
					continue
				}
				if err := sup.DeleteRectification(r.ID); err == nil {
					continue
				}
				// 已升级督办：由管理角色代为提交并复查销项
				if _, err := sup.Rectify(r.ID, dto.RectifyRequest{RectifyNote: "契约测试清理"}); err != nil {
					continue
				}
				_, _ = sup.ReviewRectification(r.ID, dto.ReviewRequest{Approved: true, ReviewNote: "契约测试清理"})
			}
			_ = sup.DeleteInspection(id)
		}
	}()

	// 1) 全部通过 → 自动闭环；校验：异常须说明 / 未来日期 / 空检查项 / 角色权限
	allPass, err := insp.CreateInspection(dto.CreateInspectionRequest{
		CheckType: "daily", Title: "契约测试全通过检查 " + ts, PlotID: &plotID,
		Items: []dto.InspectionItemRequest{
			{Name: "环境与设施卫生", Result: "pass"},
			{Name: "病虫害情况", Result: "na"},
		},
	}, "it-m4-ins-allpass-"+ts)
	if err != nil {
		t.Fatalf("新建全通过检查单失败：%v", err)
	}
	createdIns[allPass.ID] = true
	if allPass.Status != "closed" || allPass.FailCount != 0 || allPass.RectTotal != 0 ||
		allPass.ItemCount != 2 || allPass.CheckDate != today || allPass.InspectorID != inspID ||
		allPass.PlotName == "" || allPass.InspectorName == "" {
		t.Fatalf("全通过检查单应自动闭环并带统计与名称：%+v", allPass)
	}
	_, err = insp.CreateInspection(dto.CreateInspectionRequest{
		CheckType: "daily", Title: "契约测试异常无说明", Items: []dto.InspectionItemRequest{{Name: "病虫害情况", Result: "fail"}},
	}, "")
	mustContain(t, err, "问题说明", "异常项缺问题说明")
	_, err = insp.CreateInspection(dto.CreateInspectionRequest{
		CheckType: "daily", Title: "契约测试未来日期", CheckDate: tomorrow,
		Items: []dto.InspectionItemRequest{{Name: "环境与设施卫生", Result: "pass"}},
	}, "")
	mustContain(t, err, "不能晚于今天", "未来检查日期")
	_, err = insp.CreateInspection(dto.CreateInspectionRequest{CheckType: "daily", Title: "契约测试空检查项"}, "")
	mustContain(t, err, "请至少填写一个检查项", "空检查项")
	_, err = worker.CreateInspection(dto.CreateInspectionRequest{
		CheckType: "daily", Title: "契约测试工人建检查单",
		Items: []dto.InspectionItemRequest{{Name: "环境与设施卫生", Result: "pass"}},
	}, "")
	mustContain(t, err, "无权", "工人无检查登记权限")
	_, err = insp.CreateInspection(dto.CreateInspectionRequest{
		CheckType: "monthly", Title: "契约测试非法检查类型",
		Items: []dto.InspectionItemRequest{{Name: "环境与设施卫生", Result: "pass"}},
	}, "")
	mustContain(t, err, "检查类型", "非法检查类型")

	// 2) 含异常检查单：照片带入、被检查人/地块关联、编辑标题
	main, err := insp.CreateInspection(dto.CreateInspectionRequest{
		CheckType: "daily", Title: "契约测试日检 " + ts, PlotID: &plotID, TargetUserID: &workerID,
		Note: "现场巡检", Photos: []string{upInsp.URL},
		Items: []dto.InspectionItemRequest{
			{Name: "环境与设施卫生", Result: "pass"},
			{Name: "病虫害情况", Result: "fail", Remark: "叶片发现蚜虫，部分叶面发黄"},
			{Name: "投入品记录", Result: "na"},
		},
	}, "it-m4-ins-main-"+ts)
	if err != nil {
		t.Fatalf("新建含异常检查单失败：%v", err)
	}
	createdIns[main.ID] = true
	if main.Status != "open" || main.FailCount != 1 || main.ItemCount != 3 || main.RectTotal != 0 ||
		len(main.Photos) != 1 || main.Photos[0] != upInsp.URL || main.TargetUserName == "" || main.TargetUserID == nil {
		t.Fatalf("含异常检查单返回异常：%+v", main)
	}
	var failItem, passItem *dto.InspectionItemDTO
	for i := range main.Items {
		it := &main.Items[i]
		if it.Result == "fail" {
			failItem = it
		}
		if it.Result == "pass" {
			passItem = it
		}
	}
	if failItem == nil || passItem == nil || failItem.Remark == "" || failItem.RectificationID != nil {
		t.Fatalf("检查项解析异常：fail=%+v pass=%+v", failItem, passItem)
	}
	newTitle := "契约测试日检（修订）" + ts
	updated, err := insp.UpdateInspection(main.ID, dto.UpdateInspectionRequest{Title: &newTitle})
	if err != nil || updated.Title != newTitle || updated.Version <= main.Version {
		t.Fatalf("修改检查单标题失败：%v %+v", err, updated)
	}

	// 3) 下发整改单：默认复查人=检查人、照片随单带入、各项守卫
	failItemID := failItem.ID
	rect, err := insp.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: main.ID, ItemID: &failItemID,
		Title: "契约测试空心菜蚜虫防治 " + ts, Issue: "空心菜叶片蚜虫", Requirement: "当日喷药并复查",
		AssigneeID: workerID, DueDate: due,
	}, "it-m4-rect-main-"+ts)
	if err != nil {
		t.Fatalf("下发整改单失败：%v", err)
	}
	if rect.Status != "pending" || rect.AssigneeID != workerID || rect.ReviewerID != inspID ||
		rect.ItemID == nil || *rect.ItemID != failItemID || rect.ItemName != "病虫害情况" ||
		rect.InspectionID != main.ID || rect.InspectionTitle != newTitle || rect.CheckDate != today ||
		len(rect.Photos) != 1 || rect.Photos[0] != upInsp.URL || rect.Overdue || rect.Escalated ||
		rect.DueDate != due || rect.CreatedBy == nil || *rect.CreatedBy != inspID {
		t.Fatalf("整改单返回异常：%+v", rect)
	}
	_, err = insp.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: main.ID, ItemID: &failItemID, Title: "重复下发 " + ts, AssigneeID: workerID, DueDate: due,
	}, "")
	mustContain(t, err, "已下发整改单", "同一异常项重复下发")
	passItemID := passItem.ID
	_, err = insp.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: main.ID, ItemID: &passItemID, Title: "非异常项下发 " + ts, AssigneeID: workerID, DueDate: due,
	}, "")
	mustContain(t, err, "仅异常检查项", "非异常检查项下发")
	supID := supLoginID(t, sup)
	_, err = insp.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: main.ID, Title: "复查人同责任人 " + ts, AssigneeID: supID, ReviewerID: &supID, DueDate: due,
	}, "")
	mustContain(t, err, "复查人不能与整改责任人", "复查人与责任人相同")
	_, err = insp.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: main.ID, Title: "责任人无整改权限 " + ts, AssigneeID: inspID, DueDate: due,
	}, "")
	mustContain(t, err, "无对应权限", "责任人无 rect:rectify 权限")
	_, err = insp.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: main.ID, Title: "期限早于今天 " + ts, AssigneeID: workerID, DueDate: yesterday,
	}, "")
	mustContain(t, err, "不能早于今天", "整改期限早于今天")
	_, err = worker.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: main.ID, Title: "工人下发整改", AssigneeID: workerID, DueDate: due,
	}, "")
	mustContain(t, err, "无权", "工人无下发整改权限")

	reload, err := insp.Inspections("")
	if err != nil {
		t.Fatalf("检查单列表：%v", err)
	}
	cur := findInspection(reload, main.ID)
	if cur == nil || cur.RectTotal != 1 || cur.RectClosed != 0 || cur.Status != "open" {
		t.Fatalf("下发整改后检查单应待销项且整改统计 1/0：%+v", cur)
	}
	for _, it := range cur.Items {
		if it.ID == failItemID && (it.RectificationID == nil || *it.RectificationID != rect.ID || it.RectificationStatus != "pending") {
			t.Fatalf("异常检查项应关联整改单：%+v", it)
		}
	}

	// 4) 数据范围：工人仅见本人相关检查单与指派给自己的整改单
	workerIns, err := worker.Inspections("")
	if err != nil {
		t.Fatalf("工人检查单列表：%v", err)
	}
	if findInspection(workerIns, main.ID) == nil {
		t.Fatalf("工人应可见被检查/整改责任人相关的检查单：%+v", workerIns)
	}
	if findInspection(workerIns, allPass.ID) != nil {
		t.Fatalf("工人不应看到与本人无关的检查单：%+v", allPass)
	}
	workerRects, err := worker.Rectifications(0)
	if err != nil {
		t.Fatalf("工人整改单列表：%v", err)
	}
	if findRectification(workerRects, rect.ID) == nil {
		t.Fatalf("工人应可见指派给自己的整改单：%+v", workerRects)
	}
	for _, r := range workerRects {
		if r.AssigneeID != workerID {
			t.Fatalf("工人不应看到他人整改单：%+v", r)
		}
	}
	// 普通员工无检查/整改查看权限，列表接口应返回 403（与 design.md 第 8 章职责划分一致）。
	_, err = emp.Inspections("")
	if err == nil || !strings.Contains(err.Error(), "无权") {
		t.Fatalf("普通员工无检查权限应被拒绝：err=%v", err)
	}
	_, err = emp.CreateInspection(dto.CreateInspectionRequest{
		CheckType: "daily", Title: "普通员工建检查单",
		Items: []dto.InspectionItemRequest{{Name: "环境与设施卫生", Result: "pass"}},
	}, "")
	mustContain(t, err, "无权", "普通员工无检查登记权限")

	// 5) 整改闭环：非责任人不可提交（指派给 boss 的整改单）→ 删除；主整改单提交/退回/再提交/销项
	bossRect, err := insp.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: main.ID, Title: "契约测试整单整改 " + ts, AssigneeID: bossID, DueDate: today,
	}, "it-m4-rect-boss-"+ts)
	if err != nil {
		t.Fatalf("整单下发整改失败：%v", err)
	}
	if bossRect.ItemID != nil || bossRect.Status != "pending" {
		t.Fatalf("整单整改不应关联检查项：%+v", bossRect)
	}
	_, err = worker.Rectify(bossRect.ID, dto.RectifyRequest{RectifyNote: "非责任人提交"})
	mustContain(t, err, "只能提交指派给自己的整改单", "非责任人提交整改")
	_, err = worker.EscalateRectification(bossRect.ID, dto.EscalateRequest{Note: "工人升级"})
	mustContain(t, err, "无权", "工人无升级权限")
	if err := sup.DeleteRectification(bossRect.ID); err != nil {
		t.Fatalf("删除未升级的待整改整改单失败：%v", err)
	}
	reload, _ = insp.Inspections("")
	if cur := findInspection(reload, main.ID); cur == nil || cur.RectTotal != 1 || cur.Status != "open" {
		t.Fatalf("删除待整改整改单后检查单应保持待销项：%+v", cur)
	}

	_, err = worker.Rectify(rect.ID, dto.RectifyRequest{RectifyNote: "   "})
	mustContain(t, err, "请填写整改说明", "空整改说明")
	r1, err := worker.Rectify(rect.ID, dto.RectifyRequest{
		RectifyNote: "已完成喷药处理", RectifyPhotos: []string{upWorker.URL},
	})
	if err != nil {
		t.Fatalf("提交整改失败：%v", err)
	}
	if r1.Status != "submitted" || r1.RectifiedBy == nil || *r1.RectifiedBy != workerID ||
		r1.RectifiedAt == nil || r1.RectifyNote != "已完成喷药处理" || len(r1.RectifyPhotos) != 1 || r1.RectifyPhotos[0] != upWorker.URL {
		t.Fatalf("提交整改返回异常：%+v", r1)
	}
	_, err = worker.Rectify(rect.ID, dto.RectifyRequest{RectifyNote: "重复提交"})
	mustContain(t, err, "已提交，等待复查", "重复提交整改")
	_, err = worker.ReviewRectification(rect.ID, dto.ReviewRequest{Approved: true})
	mustContain(t, err, "无权", "工人无复查权限")
	_, err = insp.ReviewRectification(rect.ID, dto.ReviewRequest{Approved: false, ReviewNote: "  "})
	mustContain(t, err, "须填写退回原因", "退回整改缺原因")
	back, err := insp.ReviewRectification(rect.ID, dto.ReviewRequest{Approved: false, ReviewNote: "叶面仍有虫害"})
	if err != nil {
		t.Fatalf("复查退回失败：%v", err)
	}
	if back.Status != "pending" || back.RectifiedBy != nil || back.RectifiedAt != nil ||
		back.ReviewNote != "叶面仍有虫害" || back.ReviewedBy == nil || *back.ReviewedBy != inspID {
		t.Fatalf("复查退回后应回到待整改并清空整改人：%+v", back)
	}
	if _, err := worker.Rectify(rect.ID, dto.RectifyRequest{RectifyNote: "二次喷药完成"}); err != nil {
		t.Fatalf("退回后再次提交整改失败：%v", err)
	}
	closed, err := insp.ReviewRectification(rect.ID, dto.ReviewRequest{Approved: true, ReviewNote: "复查通过"})
	if err != nil {
		t.Fatalf("复查销项失败：%v", err)
	}
	if closed.Status != "closed" || closed.ReviewedBy == nil || *closed.ReviewedBy != inspID ||
		closed.ReviewedAt == nil || closed.ReviewNote != "复查通过" || closed.RectifyNote != "二次喷药完成" || closed.Overdue {
		t.Fatalf("复查销项返回异常：%+v", closed)
	}
	reload, _ = insp.Inspections("")
	cur = findInspection(reload, main.ID)
	if cur == nil || cur.Status != "closed" || cur.RectTotal != 1 || cur.RectClosed != 1 {
		t.Fatalf("最后一张整改单销项后检查单应自动闭环：%+v", cur)
	}
	_, err = worker.Rectify(rect.ID, dto.RectifyRequest{RectifyNote: "已销项再提交"})
	mustContain(t, err, "已销项", "已销项再提交")
	_, err = insp.ReviewRectification(rect.ID, dto.ReviewRequest{Approved: true})
	mustContain(t, err, "仅待复查的整改单可复查", "非待复查复查")
	_, err = sup.EscalateRectification(rect.ID, dto.EscalateRequest{Note: "已销项升级"})
	mustContain(t, err, "无需升级", "已销项升级")
	if err := sup.DeleteRectification(rect.ID); err == nil || !strings.Contains(err.Error(), "不可删除") {
		t.Fatalf("已销项整改单应不可删除：%v", err)
	}

	// 6) 升级督办与检查单删除守卫（第二张检查单：两个异常项）
	second, err := insp.CreateInspection(dto.CreateInspectionRequest{
		CheckType: "weekly", CheckDate: yesterday, Title: "契约测试周检 " + ts, PlotID: &plotID,
		Items: []dto.InspectionItemRequest{
			{Name: "投入品记录", Result: "fail", Remark: "缺少追肥投入品记录"},
			{Name: "地块卫生", Result: "fail", Remark: "畦面杂草较多"},
		},
	}, "it-m4-ins-second-"+ts)
	if err != nil {
		t.Fatalf("新建第二张检查单失败：%v", err)
	}
	createdIns[second.ID] = true
	if second.Status != "open" || second.FailCount != 2 || second.CheckType != "weekly" || second.CheckDate != yesterday {
		t.Fatalf("第二张检查单返回异常：%+v", second)
	}
	var secondFailID int64
	for _, it := range second.Items {
		if it.Result == "fail" && it.Name == "投入品记录" {
			secondFailID = it.ID
		}
	}
	if secondFailID == 0 {
		t.Fatalf("未找到第二张检查单异常项：%+v", second.Items)
	}
	itemID2 := secondFailID
	rectA, err := insp.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: second.ID, ItemID: &itemID2, Title: "契约测试追肥记录 " + ts, AssigneeID: workerID, DueDate: due,
	}, "it-m4-rect-a-"+ts)
	if err != nil {
		t.Fatalf("下发整改单 A 失败：%v", err)
	}
	rectB, err := insp.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: second.ID, Title: "契约测试杂草清理 " + ts, AssigneeID: workerID, DueDate: today,
	}, "it-m4-rect-b-"+ts)
	if err != nil {
		t.Fatalf("下发整改单 B 失败：%v", err)
	}
	_, err = insp.EscalateRectification(rectB.ID, dto.EscalateRequest{Note: "检查员无升级权限"})
	mustContain(t, err, "无权", "检查员无 rect:escalate 权限")
	_, err = sup.EscalateRectification(rectB.ID, dto.EscalateRequest{Note: "  "})
	mustContain(t, err, "请填写升级督办说明", "空升级说明")
	esc, err := sup.EscalateRectification(rectB.ID, dto.EscalateRequest{Note: "临近验收仍未整改，升级督办"})
	if err != nil {
		t.Fatalf("升级督办失败：%v", err)
	}
	if !esc.Escalated || esc.EscalatedBy == nil || *esc.EscalatedBy != supID || esc.EscalatedAt == nil ||
		esc.EscalateNote != "临近验收仍未整改，升级督办" {
		t.Fatalf("升级督办返回异常：%+v", esc)
	}
	_, err = sup.EscalateRectification(rectB.ID, dto.EscalateRequest{Note: "重复升级"})
	mustContain(t, err, "已升级督办", "重复升级")
	if err := sup.DeleteRectification(rectB.ID); err == nil || !strings.Contains(err.Error(), "不可删除") {
		t.Fatalf("已升级督办的整改单应不可删除：%v", err)
	}
	err = sup.DeleteInspection(second.ID)
	mustContain(t, err, "存在未销项整改单", "检查单下存在未销项整改单时删除")
	if err := sup.DeleteRectification(rectA.ID); err != nil {
		t.Fatalf("删除待整改整改单 A 失败：%v", err)
	}
	reload, _ = sup.Inspections("")
	cur = findInspection(reload, second.ID)
	if cur == nil || cur.Status != "open" || cur.RectTotal != 1 || cur.RectClosed != 0 {
		t.Fatalf("删除 A 后检查单应待销项且仅剩整改单 B：%+v", cur)
	}
	for _, it := range cur.Items {
		if it.ID == secondFailID && it.RectificationID != nil {
			t.Fatalf("删除整改单后异常项不应再关联整改单：%+v", it)
		}
	}
	// 已升级的整改单仍可提交并复查销项
	if _, err := worker.Rectify(rectB.ID, dto.RectifyRequest{RectifyNote: "已清理杂草"}); err != nil {
		t.Fatalf("已升级整改单提交失败：%v", err)
	}
	if r, err := insp.ReviewRectification(rectB.ID, dto.ReviewRequest{Approved: true, ReviewNote: "复查通过"}); err != nil || r.Status != "closed" {
		t.Fatalf("已升级整改单复查销项失败：%v %+v", err, r)
	}

	// 7) 整改单全部销项后删除检查单：连带软删已销项整改单，列表不可见
	third, err := insp.CreateInspection(dto.CreateInspectionRequest{
		CheckType: "daily", Title: "契约测试待删除检查单 " + ts,
		Items: []dto.InspectionItemRequest{{Name: "环境与设施卫生", Result: "fail", Remark: "地面有积水"}},
	}, "it-m4-ins-third-"+ts)
	if err != nil {
		t.Fatalf("新建第三张检查单失败：%v", err)
	}
	createdIns[third.ID] = true
	thirdFailID := third.Items[0].ID
	rectC, err := insp.CreateRectification(dto.CreateRectificationRequest{
		InspectionID: third.ID, ItemID: &thirdFailID, Title: "契约测试积水清理 " + ts, AssigneeID: workerID, DueDate: due,
	}, "it-m4-rect-c-"+ts)
	if err != nil {
		t.Fatalf("下发整改单 C 失败：%v", err)
	}
	if _, err := worker.Rectify(rectC.ID, dto.RectifyRequest{RectifyNote: "已排水"}); err != nil {
		t.Fatalf("整改单 C 提交失败：%v", err)
	}
	if _, err := insp.ReviewRectification(rectC.ID, dto.ReviewRequest{Approved: true, ReviewNote: "复查通过"}); err != nil {
		t.Fatalf("整改单 C 复查失败：%v", err)
	}
	reload, _ = insp.Inspections("")
	if cur := findInspection(reload, third.ID); cur == nil || cur.Status != "closed" {
		t.Fatalf("第三张检查单销项后应闭环：%+v", cur)
	}
	err = worker.DeleteInspection(third.ID)
	mustContain(t, err, "无权", "工人无删除检查单权限")
	if err := insp.DeleteInspection(third.ID); err != nil {
		t.Fatalf("删除已闭环检查单失败：%v", err)
	}
	delete(createdIns, third.ID)
	reload, _ = insp.Inspections("")
	if findInspection(reload, third.ID) != nil {
		t.Fatal("删除后检查单不应再出现在列表")
	}
	if gone, err := insp.Rectifications(third.ID); err != nil || len(gone) != 0 {
		t.Fatalf("删除检查单应连带软删已销项整改单：err=%v len=%d", err, len(gone))
	}

	// 8) 看板整改指标与预警口径（仅校验一致性与存在性，不依赖其它测试留下的数据绝对值）
	week := platform.WeekOf(time.Now())
	sm, err := sup.Summary(week)
	if err != nil {
		t.Fatalf("看板汇总：%v", err)
	}
	if sm.RectTotal < 4 || sm.RectClosed < 3 || sm.RectTotal != sm.RectOpen+sm.RectClosed ||
		sm.RectSubmitted > sm.RectOpen || sm.RectOpen < sm.RectSubmitted ||
		sm.RectOnTimeRate < 0 || sm.RectOnTimeRate > 1 {
		t.Fatalf("看板整改指标口径异常：%+v", sm)
	}
	reloadRects, err := sup.Rectifications(0)
	if err != nil {
		t.Fatalf("整改单总表：%v", err)
	}
	if len(reloadRects) != sm.RectTotal {
		t.Fatalf("看板整改总数应与未删除整改单一致：summary=%d list=%d", sm.RectTotal, len(reloadRects))
	}
	if sm.RectSubmitted > 0 {
		found := false
		for _, w := range sm.Warnings {
			if strings.Contains(w, "待复查整改") {
				found = true
			}
		}
		if !found {
			t.Fatalf("存在待复查整改时应给出预警：%v", sm.Warnings)
		}
	}
	if sm.RectOverdue > 0 {
		found := false
		for _, w := range sm.Warnings {
			if strings.Contains(w, "逾期未销项整改") {
				found = true
			}
		}
		if !found {
			t.Fatalf("存在逾期未销项整改时应给出预警：%v", sm.Warnings)
		}
	}
}

// supLoginID 返回 supervisor 的账号 ID（从用户列表按角色取，避免暴露登录响应）。
func supLoginID(t *testing.T, sup apiClient) int64 {
	t.Helper()
	users, err := sup.Users()
	if err != nil {
		t.Fatalf("users: %v", err)
	}
	for _, u := range users {
		if u.Role == "supervisor" {
			return u.ID
		}
	}
	t.Fatal("缺少 supervisor 用户")
	return 0
}
