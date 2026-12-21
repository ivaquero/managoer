package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"farm-platform/pkg/dto"
)

// TestP1ModulesAgainstServer 验证 M6/M8/M11 三模块端到端契约与 M5 指标联动。
func TestP1ModulesAgainstServer(t *testing.T) {
	base := os.Getenv("FARM_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("boss", "farm123456"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	boss, _ := mustLogin(t, base, "boss")
	emp, _ := mustLogin(t, base, "employee")
	key := fmt.Sprintf("ct-p1-%d", time.Now().UnixNano())

	// M6：新建批次 → 入库 100 → 损耗 10 → 超领拒绝。
	batch, err := boss.CreateInventoryBatch(dto.CreateInventoryBatchRequest{
		BatchCode: "CT-B-" + key, Kind: "produce", Source: "harvest", Name: "契约测试批次",
	}, key+"-b")
	if err != nil {
		t.Fatalf("新建库存批次：%v", err)
	}
	if _, err := boss.CreateInventoryMovement(dto.CreateInventoryMovementRequest{
		BatchID: batch.ID, MovementType: "in", Quantity: 100, RefType: "manual",
	}, key+"-in"); err != nil {
		t.Fatalf("入库：%v", err)
	}
	if _, err := boss.CreateInventoryMovement(dto.CreateInventoryMovementRequest{
		BatchID: batch.ID, MovementType: "loss", Quantity: 10, RefType: "manual",
	}, key+"-loss"); err != nil {
		t.Fatalf("损耗登记：%v", err)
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
	if found.BalanceKg != 90 || found.LossKg != 10 {
		t.Fatalf("库存结存/损耗异常：%+v", found)
	}
	if _, err := boss.CreateInventoryMovement(dto.CreateInventoryMovementRequest{
		BatchID: batch.ID, MovementType: "out", Quantity: 200, RefType: "manual",
	}, key+"-over"); err == nil {
		t.Fatal("超领库存应被拒绝")
	}

	// M8：新建加工批次 → 质检通过。
	proc, err := boss.CreateProcessingBatch(dto.CreateProcessingBatchRequest{
		BatchCode: "CT-P-" + key, Title: "契约加工批次", InputKg: 10, OutputKg: 8,
	}, key+"-p")
	if err != nil {
		t.Fatalf("新建加工批次：%v", err)
	}
	if proc.YieldRate < 0.79 || proc.YieldRate > 0.81 {
		t.Fatalf("产出率异常：%v", proc.YieldRate)
	}
	checked, err := boss.CheckProcessingBatch(proc.ID, dto.ProcessingCheckRequest{Result: "passed", Note: "ct"})
	if err != nil || checked.CheckResult != "passed" {
		t.Fatalf("加工质检：%+v err=%v", checked, err)
	}

	// M11：新建试种批次 → 结论成功。
	trial, err := boss.CreateTrialBatch(dto.CreateTrialBatchRequest{
		TrialCode: "CT-T-" + key, Title: "契约试种批次", MarketScore: 4, PestScore: 1, ReplantValue: 4,
	}, key+"-t")
	if err != nil {
		t.Fatalf("新建试种批次：%v", err)
	}
	decided, err := boss.DecideTrialBatch(trial.ID, dto.TrialDecisionRequest{Result: "success", Conclusion: "ct"})
	if err != nil || decided.Result != "success" {
		t.Fatalf("试种评估：%+v err=%v", decided, err)
	}

	// M5 指标：三指标非空且与看板同源。
	sum, err := boss.Summary("2026-W52")
	if err != nil {
		t.Fatalf("看板汇总：%v", err)
	}
	for label, rate := range map[string]*float64{
		"损耗率": sum.LossRate, "质量合格率": sum.QualityPassRate, "试种成功率": sum.TrialSuccessRate,
	} {
		if rate == nil || *rate < 0 || *rate > 1 {
			t.Fatalf("%s 异常：%+v", label, rate)
		}
	}

	// 权限：employee 无三模块 view 权限。
	for label, call := range map[string]func() error{
		"inventory":  func() error { _, e := emp.InventoryBatches(""); return e },
		"processing": func() error { _, e := emp.ProcessingBatches(); return e },
		"trial":      func() error { _, e := emp.TrialBatches(); return e },
	} {
		if err := call(); err == nil {
			t.Fatalf("employee 不应读取 %s 模块", label)
		}
	}
}
