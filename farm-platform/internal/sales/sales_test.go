package sales

import (
	"testing"
	"time"
)

// TestOrderRowMapping 守护订单查询行到 DTO 的字段映射，尤其是回写需求与自动出库关联字段。
func TestOrderRowMapping(t *testing.T) {
	now := time.Now()
	demandID := int64(21)
	row := orderRow{
		ID: 1, OrderNo: "SO-001", CustomerID: 2, CustomerName: "客户", VarietyID: 3,
		VarietyName: "小白菜", QuantityKg: 20, UnitPrice: 8, Amount: 160, OrderDate: now,
		Status: StatusConfirmed, DemandID: &demandID, Version: 2, CreatedAt: now,
	}
	out := row.dto()
	if out.OrderNo != "SO-001" || out.Amount != 160 || out.CustomerName != "客户" {
		t.Fatalf("基础字段映射异常：%+v", out)
	}
	if out.DemandID == nil || *out.DemandID != 21 || out.Status != StatusConfirmed {
		t.Fatalf("需求回写字段映射异常：%+v", out)
	}
}

// TestStatusEnum 守护订单状态机取值。
func TestStatusEnum(t *testing.T) {
	for _, s := range []string{StatusDraft, StatusConfirmed, StatusDelivered, StatusCancelled} {
		if s == "" {
			t.Fatal("状态不能为空")
		}
	}
	if StatusDraft == StatusDelivered || StatusConfirmed == StatusCancelled {
		t.Fatal("状态常量不应重复")
	}
}
