package training

import (
	"testing"

	"farm-platform/pkg/validate"
)

// TestSOPStatusValidation 守护 SOP 状态与签到状态枚举。
func TestSOPStatusValidation(t *testing.T) {
	if err := validate.OneOf("SOP 状态", SOPPublished, SOPDraft, SOPPublished); err != nil {
		t.Fatalf("合法 SOP 状态被拒：%v", err)
	}
	if err := validate.OneOf("SOP 状态", "archived", SOPDraft, SOPPublished); err == nil {
		t.Fatal("未知 SOP 状态应被拒绝")
	}
	for _, v := range []string{AttendPresent, AttendAbsent} {
		if err := validate.OneOf("签到状态", v, AttendPresent, AttendAbsent); err != nil {
			t.Fatalf("合法签到状态 %s 被拒：%v", v, err)
		}
	}
}

// TestSessionRowDTOMapsSummary 守护培训场次 DTO 的签到汇总字段映射。
func TestSessionRowDTOMapsSummary(t *testing.T) {
	avg := 78.5
	row := sessionRow{Title: " field", Attendees: 4, Present: 3, Passed: 2, AvgScore: &avg, PassScore: 60}
	got := row.dto()
	if got.Attendees != 4 || got.Present != 3 || got.Passed != 2 || got.AvgScore == nil || *got.AvgScore != 78.5 {
		t.Fatalf("场次 DTO 汇总字段异常：%+v", got)
	}
}
