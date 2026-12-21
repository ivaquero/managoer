package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"farm-platform/pkg/dto"
)

// TestM10PeopleDisciplineAgainstServer 验证 M10 端到端契约：岗位职责与 A/B 角、交接清单确认、
// 警告留痕与证据链、改进期启动与复查、重复动作 409、RBAC 与汇总计数。
func TestM10PeopleDisciplineAgainstServer(t *testing.T) {
	base := os.Getenv("FARM_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("boss", "farm123456"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	boss, _ := mustLogin(t, base, "boss")
	sup, _ := mustLogin(t, base, "supervisor")
	worker, _ := mustLogin(t, base, "worker")
	emp, _ := mustLogin(t, base, "employee")
	key := fmt.Sprintf("ct-pd-%d", time.Now().UnixNano())

	// 岗位职责与 A/B 角：用户名回填、重复岗位 409。
	backup := int64(4)
	duty, err := boss.CreateStaffDuty(dto.CreateStaffDutyRequest{
		UserID: 3, Post: "CT岗位-" + key, Duty: "巡查与批次记录", BackupUserID: &backup,
	}, key+"-duty")
	if err != nil {
		t.Fatalf("新建岗位职责：%v", err)
	}
	if duty.UserName == "" || duty.BackupUserName == "" || duty.BackupUserID == nil {
		t.Fatalf("岗位职责 A/B 角回填异常：%+v", duty)
	}
	if _, err := boss.CreateStaffDuty(dto.CreateStaffDutyRequest{
		UserID: 3, Post: duty.Post,
	}, key+"-duty-dup"); err == nil {
		t.Fatal("同人同岗位重复登记应被拒绝")
	}

	// 交接清单：pending → confirmed，重复确认 409。
	handover, err := boss.CreateStaffHandover(dto.CreateStaffHandoverRequest{
		Title: "CT交接-" + key, FromUserID: 3, ToUserID: 4, Items: "待复核整改 2 条；检查照片 3 张",
	}, key+"-ho")
	if err != nil {
		t.Fatalf("新建交接清单：%v", err)
	}
	if handover.Status != "pending" || handover.FromUserName == "" || handover.ToUserName == "" {
		t.Fatalf("交接清单初始状态异常：%+v", handover)
	}
	confirmed, err := boss.ConfirmStaffHandover(handover.ID)
	if err != nil {
		t.Fatalf("确认交接：%v", err)
	}
	if confirmed.Status != "confirmed" || confirmed.ConfirmedAt == nil {
		t.Fatalf("交接确认状态异常：%+v", confirmed)
	}
	if _, err := boss.ConfirmStaffHandover(handover.ID); err == nil {
		t.Fatal("重复确认交接应被拒绝")
	}

	// 警告与证据链：唯一编号、证据条目、知悉确认、重复 409。
	warningNo := "CT-W-" + key
	warning, err := boss.CreateDisciplineWarning(dto.CreateDisciplineWarningRequest{
		WarningNo: warningNo, UserID: 3, Level: "written", Reason: "未按批次记录采收重量",
		Evidence: []string{"现场复核记录", "批次台账缺失 1 条"},
	}, key+"-warn")
	if err != nil {
		t.Fatalf("记录警告：%v", err)
	}
	if warning.Status != "issued" || len(warning.Evidence) != 2 || warning.IssuerName == "" || warning.UserName == "" {
		t.Fatalf("警告留痕字段异常：%+v", warning)
	}
	if _, err := boss.CreateDisciplineWarning(dto.CreateDisciplineWarningRequest{
		WarningNo: warningNo, UserID: 3, Reason: "重复编号",
	}, key+"-warn-dup"); err == nil {
		t.Fatal("重复警告编号应被拒绝")
	}
	acked, err := boss.AcknowledgeDisciplineWarning(warning.ID)
	if err != nil {
		t.Fatalf("确认知悉：%v", err)
	}
	if acked.Status != "acknowledged" || acked.AcknowledgedAt == nil {
		t.Fatalf("警告知悉状态异常：%+v", acked)
	}
	if _, err := boss.AcknowledgeDisciplineWarning(warning.ID); err == nil {
		t.Fatal("重复确认知悉应被拒绝")
	}

	// 改进期：同一警告仅允许一个进行中；复查结论 passed/failed；重复复查 409。
	endOn := time.Now().AddDate(0, 0, 14).Format("2006-01-02")
	plan, err := boss.StartImprovement(warning.ID, dto.StartImprovementRequest{
		Goal: "两周内完整登记每批次重量与批次号", EndOn: endOn,
	}, key+"-imp")
	if err != nil {
		t.Fatalf("启动改进期：%v", err)
	}
	if plan.Result != "ongoing" || plan.WarningNo != warningNo || plan.UserName == "" {
		t.Fatalf("改进期字段异常：%+v", plan)
	}
	if _, err := boss.StartImprovement(warning.ID, dto.StartImprovementRequest{
		Goal: "重复启动", EndOn: endOn,
	}, key+"-imp-dup"); err == nil {
		t.Fatal("同一警告重复启动进行中的改进期应被拒绝")
	}
	reviewed, err := boss.ReviewImprovement(plan.ID, dto.ReviewImprovementRequest{
		Result: "passed", ReviewNote: "复查记录完整", Evidence: []string{"复查 5 批次均完整"},
	})
	if err != nil {
		t.Fatalf("复查改进期：%v", err)
	}
	if reviewed.Result != "passed" || reviewed.ReviewedAt == nil || len(reviewed.Evidence) != 1 {
		t.Fatalf("改进期复查结果异常：%+v", reviewed)
	}
	if _, err := boss.ReviewImprovement(plan.ID, dto.ReviewImprovementRequest{Result: "failed"}); err == nil {
		t.Fatal("已复查的改进期不可重复提交")
	}

	// 汇总：计数覆盖新增记录。
	stats, err := boss.PeopleStats()
	if err != nil {
		t.Fatalf("人员汇总：%v", err)
	}
	if stats.DutyCount < 1 || stats.HandoverTotal < 1 || stats.WarningCount < 1 || stats.ImprovementClosed < 1 {
		t.Fatalf("人员汇总计数异常：%+v", stats)
	}

	// RBAC：主管可读写，分区责任人与普通员工均无权访问人员纪律数据。
	if _, err := sup.StaffDuties(); err != nil {
		t.Fatalf("主管应可读取岗位职责：%v", err)
	}
	if _, err := sup.DisciplineWarnings(); err != nil {
		t.Fatalf("主管应可读取警告留痕：%v", err)
	}
	if _, err := worker.StaffDuties(); err == nil {
		t.Fatal("分区责任人不应读取人员纪律数据")
	}
	if _, err := emp.StaffDuties(); err == nil {
		t.Fatal("普通员工不应读取人员纪律数据")
	}
	if _, err := emp.CreateStaffDuty(dto.CreateStaffDutyRequest{UserID: 3, Post: "越权岗位"}, key+"-emp"); err == nil {
		t.Fatal("普通员工不应新建岗位职责")
	}
}
