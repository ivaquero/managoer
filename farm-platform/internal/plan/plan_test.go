package plan

import (
	"strings"
	"testing"

	"farm-platform/pkg/dto"
)

func TestJudgeSupply(t *testing.T) {
	cases := []struct {
		name                    string
		demand, planned, safety float64
		wantShortage            float64
		wantStatus              string
		wantFlags               string
	}{
		{"充足", 100, 100, 40, 0, "ok", ""},
		{"偏紧", 90, 55, 40, 0, "risk", ""},
		{"断档（已排产但不足）", 110, 45, 35, 30, "shortage", ""},
		{"未排产按断档计且缺口=周需求", 30, 0, 30, 30, "shortage", "unplanned"},
		{"无需求有计划行标 no_demand", 0, 100, 50, 0, "ok", "no_demand"},
		{"既无需求也无计划", 0, 0, 20, 0, "ok", ""},
	}
	for _, c := range cases {
		shortage, status, flags := judgeSupply(c.demand, c.planned, c.safety)
		if shortage != c.wantShortage || status != c.wantStatus || strings.Join(flags, ",") != c.wantFlags {
			t.Errorf("%s: got (%v,%s,%v), want (%v,%s,%s)", c.name, shortage, status, flags, c.wantShortage, c.wantStatus, c.wantFlags)
		}
	}
}

func TestBuildWarnings(t *testing.T) {
	supply := []dto.SupplyRow{
		{VarietyName: "上海青", Status: "shortage", ShortageKg: 30, Flags: []string{}},
		{VarietyName: "菜苔", Status: "shortage", ShortageKg: 30, Flags: []string{"unplanned"}},
		{VarietyName: "空心菜", Status: "risk", Flags: []string{}},
		{VarietyName: "茄子", Status: "ok", Flags: []string{"no_demand"}},
	}
	ref := dto.DemandRef{HasDrift: true, Drift: []dto.DemandDrift{
		{VarietyName: "空心菜", SnapshotKg: 160, LiveKg: 185, DeltaKg: 25},
		{VarietyName: "上海青", SnapshotKg: 110, LiveKg: 110, SafetyStockDeltaKg: -5},
	}}
	got := BuildWarnings(supply, ref)
	want := []string{
		"断档预警：上海青 缺口 30.0 kg",
		"断档预警：菜苔 缺口 30.0 kg（未排产）",
		"供应偏紧：空心菜 安全库存将被消耗",
		"M1 需求已变化（空心菜 +25.0 kg）",
		"品种安全库存已变化（上海青 -5.0 kg）",
	}
	if len(got) != len(want) {
		t.Fatalf("warnings len=%d, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("warnings[%d]=%q, want %q", i, got[i], want[i])
		}
	}
	if !HasFlag(supply[3].Flags, "no_demand") || HasFlag(supply[0].Flags, "drift") {
		t.Fatalf("HasFlag 判定异常")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		name                    string
		demand, harvest, safety float64
		wantShortage            float64
		wantStatus              string
	}{
		{"充足：可供应量覆盖需求+安全库存", 120, 150, 40, 0, "ok"},
		{"偏紧：可供应量够需求但消耗安全库存", 50, 30, 30, 0, "risk"},
		{"断档：可供应量低于周需求", 100, 45, 35, 20, "shortage"},
		{"恰好覆盖需求+安全库存为充足", 100, 100, 40, 0, "ok"},
		{"恰好覆盖需求为偏紧", 100, 70, 30, 0, "risk"},
	}
	for _, c := range cases {
		shortage, status := Classify(c.demand, c.harvest, c.safety)
		if shortage != c.wantShortage || status != c.wantStatus {
			t.Errorf("%s: got (%v,%s), want (%v,%s)", c.name, shortage, status, c.wantShortage, c.wantStatus)
		}
	}
}
