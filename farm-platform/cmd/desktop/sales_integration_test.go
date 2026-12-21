package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"farm-platform/pkg/dto"
)

// TestM7SalesAgainstServer 验证 M7 端到端契约：订单确认回写需求、配送自动出库、重复配送拒绝与 RBAC。
func TestM7SalesAgainstServer(t *testing.T) {
	base := os.Getenv("FARM_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("boss", "farm123456"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	boss, _ := mustLogin(t, base, "boss")
	salesUser, _ := mustLogin(t, base, "sales")
	emp, _ := mustLogin(t, base, "employee")
	key := fmt.Sprintf("ct-sales-%d", time.Now().UnixNano())

	customer, err := boss.CreateSalesCustomer(dto.CreateSalesCustomerRequest{
		CustomerCode: "CT-C-" + key, Name: "契约测试客户", Channel: "retail",
	}, key+"-customer")
	if err != nil {
		t.Fatalf("新建客户：%v", err)
	}
	batch, err := boss.CreateInventoryBatch(dto.CreateInventoryBatchRequest{
		BatchCode: "CT-SB-" + key, Kind: "produce", Source: "harvest", Name: "销售契约批次",
	}, key+"-batch")
	if err != nil {
		t.Fatalf("新建库存批次：%v", err)
	}
	if _, err := boss.CreateInventoryMovement(dto.CreateInventoryMovementRequest{
		BatchID: batch.ID, MovementType: "in", Quantity: 100, RefType: "harvest",
	}, key+"-in"); err != nil {
		t.Fatalf("采收入库：%v", err)
	}
	order, err := boss.CreateSalesOrder(dto.CreateSalesOrderRequest{
		CustomerID: customer.ID, VarietyID: 1, InventoryBatchID: &batch.ID,
		QuantityKg: 30, UnitPrice: 8,
	}, key+"-order")
	if err != nil {
		t.Fatalf("新建订单：%v", err)
	}
	if order.Status != "draft" || order.Amount != 240 {
		t.Fatalf("草稿订单状态/金额异常：%+v", order)
	}
	confirmed, err := boss.SalesOrderAction(order.ID, "confirm")
	if err != nil {
		t.Fatalf("确认订单：%v", err)
	}
	if confirmed.Status != "confirmed" || confirmed.DemandID == nil {
		t.Fatalf("确认后应回写需求：%+v", confirmed)
	}
	delivered, err := boss.DeliverSalesOrder(order.ID, dto.SalesDeliverRequest{Driver: "ct"})
	if err != nil {
		t.Fatalf("配送订单：%v", err)
	}
	if delivered.Status != "delivered" || delivered.DeliveredAt == nil {
		t.Fatalf("配送状态异常：%+v", delivered)
	}
	if _, err := boss.DeliverSalesOrder(order.ID, dto.SalesDeliverRequest{}); err == nil {
		t.Fatal("重复配送应被拒绝")
	}
	deliveries, err := boss.SalesDeliveries(order.ID)
	if err != nil || len(deliveries) != 1 || deliveries[0].MovementID == nil {
		t.Fatalf("配送记录应关联库存流水：%+v err=%v", deliveries, err)
	}
	batches, err := boss.InventoryBatches("")
	if err != nil {
		t.Fatalf("库存批次列表：%v", err)
	}
	var found dto.InventoryBatchDTO
	for _, b := range batches {
		if b.ID == batch.ID {
			found = b
		}
	}
	if found.OutKg != 30 || found.BalanceKg != 70 {
		t.Fatalf("自动出库未写入库存：%+v", found)
	}
	if _, err := salesUser.SalesOrders(""); err != nil {
		t.Fatalf("销售角色应可读取订单：%v", err)
	}
	if _, err := emp.SalesOrders(""); err == nil {
		t.Fatal("普通员工不应读取销售订单")
	}
}
