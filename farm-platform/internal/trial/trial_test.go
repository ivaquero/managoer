package trial

import (
	"testing"

	"farm-platform/pkg/validate"
)

// TestResultValidation 守护试种结论枚举：pending 不能作为提交结论。
func TestResultValidation(t *testing.T) {
	for _, r := range []string{ResultSuccess, ResultFailed} {
		if err := validate.OneOf("试种结论", r, ResultSuccess, ResultFailed); err != nil {
			t.Fatalf("合法结论 %s 被拒：%v", r, err)
		}
	}
	if err := validate.OneOf("试种结论", ResultPending, ResultSuccess, ResultFailed); err == nil {
		t.Fatal("pending 不能作为试种结论提交")
	}
}
