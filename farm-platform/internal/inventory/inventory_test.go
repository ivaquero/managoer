package inventory

import (
	"testing"

	"farm-platform/pkg/validate"
)

// TestBalanceFormula 守护结存公式：入库 - 出库 - 损耗 + 调整。
func TestBalanceFormula(t *testing.T) {
	row := batchRow{InKg: 100, OutKg: 20, LossKg: 8, AdjKg: 2}
	if got := row.dto().BalanceKg; got != 74 {
		t.Fatalf("结存应为 74，实际 %v", got)
	}
}

// TestMovementTypeValidation 守护流水类型枚举校验。
func TestMovementTypeValidation(t *testing.T) {
	for _, typ := range []string{MoveIn, MoveOut, MoveLoss, MoveAdjust} {
		if err := validate.OneOf("流水类型", typ, MoveIn, MoveOut, MoveLoss, MoveAdjust); err != nil {
			t.Fatalf("合法类型 %s 被拒：%v", typ, err)
		}
	}
	if err := validate.OneOf("流水类型", "invalid", MoveIn, MoveOut, MoveLoss, MoveAdjust); err == nil {
		t.Fatal("非法流水类型应被拒绝")
	}
}

// TestBatchKindValidation 守护批次类型枚举校验。
func TestBatchKindValidation(t *testing.T) {
	for _, kind := range []string{KindProduce, KindInput} {
		if err := validate.OneOf("批次类型", kind, KindProduce, KindInput); err != nil {
			t.Fatalf("合法类型 %s 被拒：%v", kind, err)
		}
	}
	if err := validate.OneOf("批次类型", "unknown", KindProduce, KindInput); err == nil {
		t.Fatal("非法批次类型应被拒绝")
	}
}
