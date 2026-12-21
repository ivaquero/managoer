package plan

import (
	"strings"
	"testing"

	"farm-platform/pkg/dto"
)

func TestReviewText(t *testing.T) {
	got, err := reviewText("复盘结论", "  本周复盘  ", 100)
	if err != nil || got != "本周复盘" {
		t.Fatalf("expected trimmed text, got %q err=%v", got, err)
	}
	if _, err := reviewText("复盘结论", strings.Repeat("字", 101), 100); err == nil {
		t.Fatal("expected overflow error")
	}
}

func TestMustJSON(t *testing.T) {
	got := mustJSON([]dto.HarvestConfirm{{PlanID: 2, Kg: 180}})
	if got != `[{"plan_id":2,"kg":180}]` {
		t.Fatalf("unexpected json: %s", got)
	}
	if mustJSON([]dto.HarvestConfirm{}) != "[]" {
		t.Fatal("empty slice should serialize to []")
	}
}

func TestValidateReviewConfirms(t *testing.T) {
	valid := []dto.HarvestConfirm{{PlanID: 1, Kg: 150}, {PlanID: 2, Kg: 0}}
	if err := validateReviewConfirms(valid); err != nil {
		t.Fatalf("valid confirms rejected: %v", err)
	}
	for name, in := range map[string][]dto.HarvestConfirm{
		"负 ID": {{PlanID: -1, Kg: 10}},
		"负数量":  {{PlanID: 1, Kg: -1}},
		"重复行":  {{PlanID: 1, Kg: 10}, {PlanID: 1, Kg: 20}},
		"零 ID": {{PlanID: 0, Kg: 10}},
	} {
		if err := validateReviewConfirms(in); err == nil {
			t.Fatalf("%s should be rejected", name)
		}
	}
}
