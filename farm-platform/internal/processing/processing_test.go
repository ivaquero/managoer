package processing

import (
	"testing"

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
