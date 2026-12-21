package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
)

func findTask(tasks []dto.TaskDTO, id int64) *dto.TaskDTO {
	for i := range tasks {
		if tasks[i].ID == id {
			return &tasks[i]
		}
	}
	return nil
}

func findPlanRow(rows []dto.PlanRow, id int64) *dto.PlanRow {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

func mustLogin(t *testing.T, base, username string) (apiClient, dto.LoginResponse) {
	t.Helper()
	cl := newAPIClient(base)
	res, err := cl.Login(username, "farm123456")
	if err != nil {
		t.Fatalf("登录 %s 失败：%v", username, err)
	}
	return cl.withToken(res.Token), res
}

// TestM3ExecutionLifecycleAgainstServer 验证桌面端 M3 客户端契约：
// 图片上传（去重/静态访问/类型与大小校验）、执行记录（自动批次码/唯一约束/照片/实际采收回写/编辑/删除）、
// 任务状态流转（开始/完成/重新打开）、角色权限与普通员工数据范围。
func TestM3ExecutionLifecycleAgainstServer(t *testing.T) {
	base := os.Getenv("FARM_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("supervisor", "farm123456"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	sup, supLogin := mustLogin(t, base, "supervisor")
	worker, workerLogin := mustLogin(t, base, "worker")

	users, err := sup.Users()
	if err != nil || len(users) == 0 {
		t.Fatalf("users: %v len=%d", err, len(users))
	}
	var workerID int64
	for _, u := range users {
		if u.Role == "worker" {
			workerID = u.ID
			break
		}
	}
	if workerID == 0 {
		t.Fatalf("缺少 worker 演示账号：%+v", users)
	}
	plots, err := sup.Plots()
	if err != nil || len(plots) == 0 {
		t.Fatalf("plots: %v len=%d", err, len(plots))
	}
	varieties, err := sup.Varieties()
	if err != nil || len(varieties) == 0 {
		t.Fatalf("varieties: %v len=%d", err, len(varieties))
	}

	// 1) 图片上传：PNG 上传 → 静态访问 → 同内容去重；非法类型与超限拒绝
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.SetRGBA(0, 0, color.RGBA{R: 200, G: 120, B: 40, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	up1, err := sup.UploadImageBytes("field.png", buf.Bytes())
	if err != nil {
		t.Fatalf("上传图片失败：%v", err)
	}
	if !strings.HasPrefix(up1.URL, "/uploads/") || up1.Mime != "image/png" || up1.SizeBytes != int64(buf.Len()) || len(up1.SHA256) != 64 {
		t.Fatalf("上传返回异常：%+v", up1)
	}
	resp, err := http.Get(base + up1.URL)
	if err != nil {
		t.Fatalf("静态访问上传图片失败：%v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(body, buf.Bytes()) {
		t.Fatalf("静态图片内容不一致：status=%d len=%d", resp.StatusCode, len(body))
	}
	up2, err := sup.UploadImageBytes("same-again.png", buf.Bytes())
	if err != nil || up2.URL != up1.URL || up2.SHA256 != up1.SHA256 {
		t.Fatalf("相同内容应按 SHA-256 去重复用地址：%+v vs %+v err=%v", up1, up2, err)
	}
	if _, err := sup.UploadImageBytes("bad.txt", []byte("not an image")); err == nil {
		t.Fatal("非图片内容应被拒绝")
	}
	if _, err := sup.UploadImageBytes("big.jpg", make([]byte, 5<<20+1)); err == nil {
		t.Fatal("超过 5MB 的图片应被拒绝")
	}

	// 2) 独立周计划行 + 关联该行的采收任务（用于验证实际采收优先回写供应量）
	week := isoWeek(time.Now().AddDate(0, 0, 35))
	mon, _, err := platform.WeekRange(week)
	if err != nil {
		t.Fatalf("week range: %v", err)
	}
	wp, err := sup.Plans(week)
	if err != nil {
		t.Fatalf("plans week: %v", err)
	}
	if wp.Status == "published" {
		res, err := sup.UnpublishPlanWeek(week, wp.Version)
		if err != nil {
			t.Fatalf("cleanup unpublish: %v", err)
		}
		wp.Version = res.Version
	}
	for _, r := range wp.Rows {
		_ = sup.DeletePlanRow(r.ID)
	}
	row, err := sup.CreatePlanRow(dto.PlanRowRequest{
		Week: week, PlotID: plots[0].ID, VarietyID: varieties[0].ID, AreaMu: 1.0,
		SowDate:        mon.AddDate(0, 0, -20).Format("2006-01-02"),
		TransplantDate: mon.AddDate(0, 0, -10).Format("2006-01-02"),
		HarvestStart:   mon.AddDate(0, 0, 1).Format("2006-01-02"),
		HarvestEnd:     mon.AddDate(0, 0, 2).Format("2006-01-02"),
		OwnerUserID:    &workerID, ExpectedHarvestKg: 25, Destination: "销售/配送",
	})
	if err != nil {
		t.Fatalf("create plan row: %v", err)
	}
	defer func() {
		// 清理该测试周：先撤回（若被发布）再删除计划行
		if cur, err := sup.Plans(week); err == nil {
			if cur.Status == "published" {
				if res, err := sup.UnpublishPlanWeek(week, cur.Version); err == nil {
					cur.Version = res.Version
				}
			}
			for _, r := range cur.Rows {
				_ = sup.DeletePlanRow(r.ID)
			}
		}
	}()
	today := time.Now().Format("2006-01-02")
	planID := row.ID
	task, err := sup.CreateTask(dto.CreateTaskRequest{
		PlanID: &planID, Title: "契约测试采收任务 M3 " + time.Now().Format("150405.000"),
		TaskType: "采收", AssigneeID: workerID, DueDate: today,
	}, "it-m3-task-"+time.Now().Format("150405.000"))
	if err != nil {
		t.Fatalf("create harvest task: %v", err)
	}
	wp0, err := sup.Plans(week)
	if err != nil {
		t.Fatalf("plans reload: %v", err)
	}
	if sr := findSupply(wp0, varieties[0].ID); sr.PlannedHarvestKg != 25 || sr.ActualHarvestKg != 0 {
		t.Fatalf("初始供应应为预计量 25/实际 0：%+v", sr)
	}

	// 3) 执行记录：留空批次码自动生成、照片、任务自动进入进行中、实际采收优先回写
	rec1, err := worker.CreateExecution(task.ID, dto.CreateExecutionRequest{
		InputItems: "复合肥 2kg", Photos: []string{up1.URL}, WorkDate: today, QuantityKg: 7.5,
	}, "it-m3-exec-"+time.Now().Format("150405.000"))
	if err != nil {
		t.Fatalf("create execution: %v", err)
	}
	if rec1.ID == 0 || !strings.HasPrefix(rec1.BatchCode, "SC-") || rec1.WorkDate != today ||
		rec1.QuantityKg != 7.5 || rec1.RecordedBy != workerID || len(rec1.Photos) != 1 || rec1.Photos[0] != up1.URL {
		t.Fatalf("执行记录返回异常：%+v", rec1)
	}
	tasks1, err := worker.Tasks("")
	if err != nil {
		t.Fatalf("tasks: %v", err)
	}
	tf := findTask(tasks1, task.ID)
	if tf == nil || tf.Status != "in_progress" || tf.ExecutionCount != 1 || tf.ExecutedKg != 7.5 || tf.LastExecutionDate != today {
		t.Fatalf("首次填报后任务应自动进行中并带执行聚合：%+v", tf)
	}
	wp1, _ := sup.Plans(week)
	if sr := findSupply(wp1, varieties[0].ID); sr.PlannedHarvestKg != 7.5 || sr.ActualHarvestKg != 7.5 {
		t.Fatalf("供应量应优先取实际采收 7.5：%+v", sr)
	}
	if pr := findPlanRow(wp1.Rows, row.ID); pr == nil || pr.ActualHarvestKg == nil || *pr.ActualHarvestKg != 7.5 {
		t.Fatalf("计划行实际采收未回写：%+v", pr)
	}

	// 批次码唯一：重复手填 → 冲突
	if _, err := worker.CreateExecution(task.ID, dto.CreateExecutionRequest{
		BatchCode: rec1.BatchCode, WorkDate: today, QuantityKg: 1,
	}, ""); err == nil || !strings.Contains(err.Error(), "批次码") {
		t.Fatalf("重复批次码应被拒绝：%v", err)
	}
	// 未来执行日期、未上传照片地址拒绝
	if _, err := worker.CreateExecution(task.ID, dto.CreateExecutionRequest{
		WorkDate: time.Now().AddDate(0, 0, 1).Format("2006-01-02"), QuantityKg: 1,
	}, ""); err == nil {
		t.Fatal("未来执行日期应被拒绝")
	}
	if _, err := worker.CreateExecution(task.ID, dto.CreateExecutionRequest{
		Photos: []string{"/uploads/not-exists.jpg"}, WorkDate: today,
	}, ""); err == nil {
		t.Fatal("未上传的照片地址应被拒绝")
	}
	// 第二条记录（手填唯一批次码）→ 实际采收合计 10
	rec2, err := worker.CreateExecution(task.ID, dto.CreateExecutionRequest{
		BatchCode: "IT-M3-" + time.Now().Format("150405.000"), InputItems: "无", WorkDate: today, QuantityKg: 2.5,
	}, "")
	if err != nil {
		t.Fatalf("create second execution: %v", err)
	}
	wp2, _ := sup.Plans(week)
	if sr := findSupply(wp2, varieties[0].ID); sr.ActualHarvestKg != 10 || sr.PlannedHarvestKg != 10 {
		t.Fatalf("多条采收记录应合计回写 10：%+v", sr)
	}
	// 修改数量 2.5 → 4.5，实际采收 12
	newQty := 4.5
	if _, err := worker.UpdateExecution(rec2.ID, dto.UpdateExecutionRequest{QuantityKg: &newQty}); err != nil {
		t.Fatalf("update execution: %v", err)
	}
	wp3, _ := sup.Plans(week)
	if sr := findSupply(wp3, varieties[0].ID); sr.ActualHarvestKg != 12 || sr.PlannedHarvestKg != 12 {
		t.Fatalf("修改数量后实际采收应为 12：%+v", sr)
	}
	// 删除第一条记录 → 实际采收回退到 4.5
	if err := worker.DeleteExecution(rec1.ID); err != nil {
		t.Fatalf("delete execution: %v", err)
	}
	wp4, _ := sup.Plans(week)
	if sr := findSupply(wp4, varieties[0].ID); sr.ActualHarvestKg != 4.5 || sr.PlannedHarvestKg != 4.5 {
		t.Fatalf("删除记录后实际采收应为 4.5：%+v", sr)
	}
	execList, err := worker.Executions(task.ID, "")
	if err != nil || len(execList) != 1 || execList[0].ID != rec2.ID {
		t.Fatalf("按任务查询执行记录异常：%v len=%d", err, len(execList))
	}

	// 4) 越权与状态流转：责任人不能操作他人任务；完成后仅管理角色可重新打开
	other, err := sup.CreateTask(dto.CreateTaskRequest{
		Title: "契约测试他人任务 M3 " + time.Now().Format("150405.000"), TaskType: "田管",
		AssigneeID: supLogin.User.ID, DueDate: today,
	}, "")
	if err != nil {
		t.Fatalf("create other task: %v", err)
	}
	if _, err := worker.CreateExecution(other.ID, dto.CreateExecutionRequest{WorkDate: today, QuantityKg: 1}, ""); err == nil {
		t.Fatal("worker 不应能为他人任务填报执行记录")
	}
	if _, err := worker.SetTaskStatus(other.ID, "in_progress", ""); err == nil {
		t.Fatal("worker 不应能操作他人任务")
	}
	done, err := worker.SetTaskStatus(task.ID, "done", "")
	if err != nil || done.Status != "done" || done.CompletedAt == nil {
		t.Fatalf("完成任务失败：%v %+v", err, done)
	}
	if _, err := worker.SetTaskStatus(task.ID, "in_progress", ""); err == nil {
		t.Fatal("责任人不应能重新打开已完成任务")
	}
	reopened, err := sup.SetTaskStatus(task.ID, "in_progress", "")
	if err != nil || reopened.Status != "in_progress" || reopened.CompletedAt != nil {
		t.Fatalf("管理角色重新打开任务失败：%v %+v", err, reopened)
	}
	if _, err := sup.SetTaskStatus(task.ID, "pending", ""); err == nil {
		t.Fatal("任务不应支持退回待办状态")
	}
	if _, err := worker.SetTaskStatus(task.ID, "done", ""); err != nil {
		t.Fatalf("再次完成任务失败：%v", err)
	}

	// 5) 检查员：可为检查登记上传问题照片（inspect:manage），但不能填报执行记录或流转任务状态
	insp, _ := mustLogin(t, base, "inspector")
	if _, err := insp.UploadImageBytes("inspect.png", buf.Bytes()); err != nil {
		t.Fatalf("检查员应可为检查登记上传问题照片：%v", err)
	}
	if _, err := insp.CreateExecution(task.ID, dto.CreateExecutionRequest{WorkDate: today}, ""); err == nil {
		t.Fatal("检查员不应能填报执行记录")
	}
	if _, err := insp.SetTaskStatus(task.ID, "in_progress", ""); err == nil {
		t.Fatal("检查员不应能流转任务状态")
	}
	if _, err := insp.Executions(task.ID, ""); err != nil {
		t.Fatalf("检查员应能查看执行记录：%v", err)
	}

	// 6) 普通员工数据范围：只能看到指派给自己的任务与自己填报/任务下的执行记录
	emp, empLogin := mustLogin(t, base, "employee")
	empTasks, err := emp.Tasks("")
	if err != nil {
		t.Fatalf("employee tasks: %v", err)
	}
	for _, tk := range empTasks {
		if tk.AssigneeID != empLogin.User.ID {
			t.Fatalf("普通员工不应看到他人任务：%+v", tk)
		}
	}
	if list, err := emp.Executions(task.ID, ""); err != nil || len(list) != 0 {
		t.Fatalf("普通员工不应看到他人任务的执行记录：err=%v len=%d", err, len(list))
	}
	if list, err := emp.Executions(0, ""); err != nil {
		t.Fatalf("employee executions: %v", err)
	} else {
		for _, rec := range list {
			if rec.RecordedBy != empLogin.User.ID {
				t.Fatalf("普通员工不应看到他人填报的执行记录：%+v", rec)
			}
		}
	}
	_ = workerLogin

	// 清理记录后实际采收回退（验收：删除全部记录 → actual 置空 → 供应量回退到预计值）
	if err := worker.DeleteExecution(rec2.ID); err != nil {
		t.Fatalf("cleanup delete execution: %v", err)
	}
	wpEnd, _ := sup.Plans(week)
	if sr := findSupply(wpEnd, varieties[0].ID); sr.ActualHarvestKg != 0 || sr.PlannedHarvestKg != 25 {
		t.Fatalf("删除全部采收记录后应回退到预计量 25：%+v", sr)
	}
}
