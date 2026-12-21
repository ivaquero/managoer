package processing

import (
	"testing"

	"farm-platform/pkg/dto"
	"farm-platform/pkg/validate"
)

// TestCheckResultValidation 守护质检结论枚举。
func TestCheckResultValidation(t *testing.T) {
	for _, r := range []string{CheckPassed, CheckFailed} {
		if err := validate.OneOf("质检结论", r, CheckPassed, CheckFailed); err != nil {
			t.Fatalf("合法质检结论 %s 被拒：%v", r, err)
		}
	}
	if err := validate.OneOf("质检结论", CheckPending, CheckPassed, CheckFailed); err == nil {
		t.Fatal("pending 不能作为质检提交结论")
	}
}

// TestBatchRowDTOMapsIssuedKg 守护加工批次 DTO 携带已领用量（领用累计展示）。
func TestBatchRowDTOMapsIssuedKg(t *testing.T) {
	row := batchRow{BatchCode: "P-TEST", InputKg: 40, IssuedKg: 25, OutputKg: 30}
	got := row.dto()
	if got.InputKg != 40 || got.IssuedKg != 25 {
		t.Fatalf("DTO 未携带投入/已领用量：%+v", got)
	}
	var _ dto.ProcessingBatchDTO = got
}
