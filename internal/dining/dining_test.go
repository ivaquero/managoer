package dining

import (
	"math"
	"testing"
	"time"
)

func TestPurchaseAmount(t *testing.T) {
	cases := []struct {
		qty, price, want float64
	}{
		{2, 3.5, 7},
		{1.5, 2.33, 3.5}, // 3.495 -> 3.50
		{3, 0, 0},
		{0.333, 3, 1},
	}
	for _, tc := range cases {
		if got := purchaseAmount(tc.qty, tc.price); math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("purchaseAmount(%v,%v)=%v want %v", tc.qty, tc.price, got, tc.want)
		}
	}
}

func TestCostRate(t *testing.T) {
	if r := costRate(0, 3); r != nil {
		t.Fatalf("售价为 0 时成本率应为 nil，得到 %v", *r)
	}
	r := costRate(20, 12.5)
	if r == nil || math.Abs(*r-0.625) > 1e-9 {
		t.Fatalf("成本率应为 0.625，得到 %v", r)
	}
}

func TestNormalizeDate(t *testing.T) {
	got, err := normalizeDate("菜单日期", "")
	if err != nil || got != time.Now().Format(dateLayout) {
		t.Fatalf("空日期应取今天，得到 %q err=%v", got, err)
	}
	got, err = normalizeDate("菜单日期", "2026-12-21")
	if err != nil || got != "2026-12-21" {
		t.Fatalf("合法日期解析失败：%q %v", got, err)
	}
	if _, err := normalizeDate("菜单日期", "2026-13-01"); err == nil {
		t.Fatal("非法日期应被拒绝")
	}
}

func TestCheckReservationTransition(t *testing.T) {
	okCases := [][2]string{
		{ReservationBooked, ReservationConfirmed},
		{ReservationBooked, ReservationServed},
		{ReservationBooked, ReservationCancelled},
		{ReservationConfirmed, ReservationServed},
		{ReservationConfirmed, ReservationCancelled},
	}
	for _, tc := range okCases {
		if err := checkReservationTransition(tc[0], tc[1]); err != nil {
			t.Fatalf("%s -> %s 应允许：%v", tc[0], tc[1], err)
		}
	}
	badCases := [][2]string{
		{ReservationBooked, ReservationBooked},
		{ReservationConfirmed, ReservationConfirmed},
		{ReservationConfirmed, ReservationBooked},
		{ReservationServed, ReservationCancelled},
		{ReservationServed, ReservationConfirmed},
		{ReservationCancelled, ReservationServed},
	}
	for _, tc := range badCases {
		if err := checkReservationTransition(tc[0], tc[1]); err == nil {
			t.Fatalf("%s -> %s 应被拒绝", tc[0], tc[1])
		}
	}
}

func TestReservationStatusText(t *testing.T) {
	want := map[string]string{
		ReservationBooked: "已预订", ReservationConfirmed: "已确认",
		ReservationServed: "已就餐", ReservationCancelled: "已取消", "other": "other",
	}
	for k, v := range want {
		if got := StatusText(k); got != v {
			t.Fatalf("StatusText(%q)=%q want %q", k, got, v)
		}
	}
}

func TestDishRowDTO(t *testing.T) {
	d := dishRow{ID: 1, Name: "酸辣土豆丝", Category: "热菜", Price: 18, Cost: 7.2}.dto()
	if d.Margin != 10.8 {
		t.Fatalf("毛利应为 10.8，得到 %v", d.Margin)
	}
	if d.CostRate == nil || math.Abs(*d.CostRate-0.4) > 1e-9 {
		t.Fatalf("成本率应为 0.4，得到 %v", d.CostRate)
	}
	free := dishRow{ID: 2, Name: "例汤", Price: 0, Cost: 2}.dto()
	if free.CostRate != nil {
		t.Fatalf("售价为 0 时成本率应为 nil，得到 %v", *free.CostRate)
	}
}
