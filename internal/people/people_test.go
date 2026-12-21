package people

import (
	"fmt"
	"strings"
	"testing"
)

func TestValidateEvidence(t *testing.T) {
	got, err := validateEvidence([]string{" 现场复核记录 ", "", "现场复核记录", "批次台账缺失"})
	if err != nil {
		t.Fatalf("合法证据链被拒绝：%v", err)
	}
	if len(got) != 2 || got[0] != "现场复核记录" || got[1] != "批次台账缺失" {
		t.Fatalf("证据链规整结果异常：%#v", got)
	}
	if _, err := validateEvidence([]string{strings.Repeat("长", 201)}); err == nil {
		t.Fatal("超过 200 字的证据条目应被拒绝")
	}
	many := make([]string, maxEvidence+1)
	for i := range many {
		many[i] = fmt.Sprintf("证据条目 %d", i)
	}
	if _, err := validateEvidence(many[:maxEvidence]); err != nil {
		t.Fatalf("上限内证据链被拒绝：%v", err)
	}
	if _, err := validateEvidence(many); err == nil {
		t.Fatal("超过上限的证据链应被拒绝")
	}
}

func TestEvidenceCodec(t *testing.T) {
	if got := encodeEvidence(nil); got != "[]" {
		t.Fatalf("空证据链应编码为 []，得到 %q", got)
	}
	if got := encodeEvidence([]string{"/uploads/a.jpg", "现场记录"}); !strings.Contains(got, "/uploads/a.jpg") {
		t.Fatalf("编码结果缺少条目：%q", got)
	}
	raw := encodeEvidence([]string{"/uploads/a.jpg", "现场记录"})
	got := decodeEvidence(raw)
	if len(got) != 2 || got[0] != "/uploads/a.jpg" || got[1] != "现场记录" {
		t.Fatalf("解码结果异常：%#v", got)
	}
	if got := decodeEvidence("not-json"); len(got) != 0 {
		t.Fatalf("非法 JSON 应解码为空切片：%#v", got)
	}
}

func TestStatusConstants(t *testing.T) {
	if HandoverPending == HandoverConfirmed ||
		LevelVerbal == LevelWritten ||
		WarningIssued == WarningAcknowledged ||
		ImprovementOngoing == ImprovementPassed || ImprovementPassed == ImprovementFailed || ImprovementOngoing == ImprovementFailed {
		t.Fatal("状态常量不应重复")
	}
}
