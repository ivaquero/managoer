package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"farm-platform/pkg/dto"
)

// TestM8ProcessingIssueAgainstServer 验证 M8 端到端契约：加工领用自动出库、投入量累计、
// 重复领用拒绝、RBAC 与流水关联。
func TestM8ProcessingIssueAgainstServer(t *testing.T) {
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
	key := fmt.Sprintf("ct-proc-%d", time.Now().UnixNano())

	batch, err := boss.CreateInventoryBatch(dto.CreateInventoryBatchRequest{
		BatchCode: "CT-PB-" + key, Kind: "produce", Source: "harvest", Name: "加工领用契约批次",
	}, key+"-batch")
	if err != nil {
		t.Fatalf("新建库存批次：%v", err)
	}
	if _, err := boss.CreateInventoryMovement(dto.CreateInventoryMovementRequest{
		BatchID: batch.ID, MovementType: "in", Quantity: 100, RefType: "harvest",
	}, key+"-in"); err != nil {
		t.Fatalf("采收入库：%v", err)
	}
	proc, err := boss.CreateProcessingBatch(dto.CreateProcessingBatchRequest{
		BatchCode: "CT-PROC-" + key, Title: "领用契约批次", SourceBatchID: &batch.ID,
		InputKg: 0, OutputKg: 0,
	}, key+"-proc")
	if err != nil {
		t.Fatalf("新建加工批次：%v", err)
	}
	if proc.IssuedKg != 0 {
		t.Fatalf("新建批次已领用量应为 0：%+v", proc)
	}

	issued, err := boss.IssueProcessingBatch(proc.ID, dto.CreateProcessingIssueRequest{
		SourceBatchID: batch.ID, QuantityKg: 25, Note: "ct issue",
	}, key+"-issue")
	if err != nil {
		t.Fatalf("加工领用：%v", err)
	}
	if issued.IssuedKg != 25 || issued.InputKg != 25 {
		t.Fatalf("领用后投入量/已领用量异常：%+v", issued)
	}
	if _, err := boss.IssueProcessingBatch(proc.ID, dto.CreateProcessingIssueRequest{
		SourceBatchID: batch.ID, QuantityKg: 5,
	}, key+"-issue-dup"); err == nil {
		t.Fatal("同一来源重复领用应被拒绝")
	}

	issues, err := boss.ProcessingIssues(proc.ID)
	if err != nil || len(issues) != 1 || issues[0].MovementID == nil {
		t.Fatalf("领用记录应关联库存流水：%+v err=%v", issues, err)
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
	if found.OutKg != 25 || found.BalanceKg != 75 {
		t.Fatalf("加工领用未自动出库：%+v", found)
	}
	if _, err := processor.ProcessingBatches(); err != nil {
		t.Fatalf("加工角色应可读取加工批次：%v", err)
	}
	if _, err := emp.ProcessingBatches(); err == nil {
		t.Fatal("普通员工不应读取加工批次")
	}
}
