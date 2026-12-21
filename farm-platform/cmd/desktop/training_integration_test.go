package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"farm-platform/pkg/dto"
)

// TestM9TrainingAgainstServer 验证 M9 端到端契约：SOP 建/发布、培训场次、签到考试汇总、
// 重复签到拒绝、RBAC 与统计口径。
func TestM9TrainingAgainstServer(t *testing.T) {
	base := os.Getenv("FARM_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("boss", "farm123456"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	boss, _ := mustLogin(t, base, "boss")
	processor, _ := mustLogin(t, base, "processor")
	emp, _ := mustLogin(t, base, "employee")
	key := fmt.Sprintf("ct-tr-%d", time.Now().UnixNano())

	sop, err := boss.CreateSOPDocument(dto.CreateSOPDocumentRequest{
		DocCode: "CT-SOP-" + key, Title: "契约测试操作规范", Category: "测试", Content: "步骤一……",
	}, key+"-sop")
	if err != nil {
		t.Fatalf("新建 SOP：%v", err)
	}
	if sop.Status != "draft" {
		t.Fatalf("新建 SOP 应为草稿：%+v", sop)
	}
	published, err := boss.PublishSOPDocument(sop.ID)
	if err != nil {
		t.Fatalf("发布 SOP：%v", err)
	}
	if published.Status != "published" || published.EffectiveOn == nil {
		t.Fatalf("发布后状态/生效日异常：%+v", published)
	}
	if _, err := boss.PublishSOPDocument(sop.ID); err == nil {
		t.Fatal("重复发布应被拒绝")
	}

	session, err := boss.CreateTrainingSession(dto.CreateTrainingSessionRequest{
		Title: "契约测试培训", SOPID: &sop.ID, DurationMin: 30, PassScore: 60, TrainedOn: time.Now().Format("2006-01-02"),
	}, key+"-session")
	if err != nil {
		t.Fatalf("新建培训场次：%v", err)
	}
	if session.SOPTitle != sop.Title || session.PassScore != 60 {
		t.Fatalf("场次关联 SOP/及格分异常：%+v", session)
	}

	score85 := 85.0
	att, err := boss.RecordAttendance(session.ID, dto.CreateTrainingAttendanceRequest{
		UserID: 1, Status: "present", Score: &score85,
	}, key+"-att")
	if err != nil {
		t.Fatalf("登记签到：%v", err)
	}
	if att.UserName == "" || att.Status != "present" {
		t.Fatalf("签到记录异常：%+v", att)
	}
	if _, err := boss.RecordAttendance(session.ID, dto.CreateTrainingAttendanceRequest{
		UserID: 1, Status: "present",
	}, key+"-att-dup"); err == nil {
		t.Fatal("同一人重复签到应被拒绝")
	}

	sessions, err := boss.TrainingSessions()
	if err != nil {
		t.Fatalf("培训场次列表：%v", err)
	}
	var found dto.TrainingSessionDTO
	for _, v := range sessions {
		if v.ID == session.ID {
			found = v
		}
	}
	if found.Attendees != 1 || found.Present != 1 || found.Passed != 1 || found.AvgScore == nil || *found.AvgScore != 85 {
		t.Fatalf("场次汇总（签到/出席/达标/均分）异常：%+v", found)
	}

	stats, err := boss.TrainingStats()
	if err != nil {
		t.Fatalf("培训汇总：%v", err)
	}
	if stats.SessionCount < 1 || stats.Attendees < 1 || stats.PresentRate == nil || stats.PassRate == nil {
		t.Fatalf("培训统计异常：%+v", stats)
	}

	if _, err := processor.TrainingSessions(); err != nil {
		t.Fatalf("加工角色应可读取培训：%v", err)
	}
	if _, err := emp.TrainingSessions(); err == nil {
		t.Fatal("普通员工不应读取培训数据")
	}
}
