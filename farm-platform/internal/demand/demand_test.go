package demand

import "testing"

func TestSourceLabel(t *testing.T) {
	cases := map[string]string{
		SourceSales: "销售", SourceProcessing: "加工", SourceDining: "餐饮", SourceOther: "其他", "unknown": "unknown",
	}
	for in, want := range cases {
		if got := SourceLabel(in); got != want {
			t.Errorf("SourceLabel(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestValidateQuantityAndNote(t *testing.T) {
	if err := validateQuantity(0); err == nil {
		t.Errorf("0 应被拒绝")
	}
	if err := validateQuantity(-5); err == nil {
		t.Errorf("负数应被拒绝")
	}
	if err := validateQuantity(2000000); err == nil {
		t.Errorf("超上限应被拒绝")
	}
	if err := validateQuantity(12.5); err != nil {
		t.Errorf("正数应通过：%v", err)
	}
	if _, err := validateNote(string(make([]byte, 0))); err != nil {
		t.Errorf("空备注应通过：%v", err)
	}
	long := make([]rune, 201)
	for i := range long {
		long[i] = '备'
	}
	if _, err := validateNote(string(long)); err == nil {
		t.Errorf("超过 200 字备注应被拒绝")
	}
}
