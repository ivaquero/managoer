package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSnapshots 用 ui.NewTester 的无窗口渲染能力导出各页面截图，作为原型 Gate 的视觉留档。
// 运行：go test ./cmd/desktop -run TestSnapshots
func TestSnapshots(t *testing.T) {
	outDir := filepath.Join("..", "..", "docs", "snapshots")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, tt *ui.Tester) {
		tt.Frame()
		img := tt.Image()
		f, err := os.Create(filepath.Join(outDir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	// 登录页
	a := newApp("http://127.0.0.1:8080", true)
	tt := ui.NewTester(a.root, 1360, 860)
	save("01-login", tt)
	tt.Close()

	// 已登录各页
	b := fixtureApp()
	tb := ui.NewTester(b.root, 1360, 860)
	save("02-demands", tb)
	if err := tb.Click("地块与品种"); err != nil {
		t.Fatal(err)
	}
	save("03-plots", tb)
	if err := tb.Click("周滚动计划"); err != nil {
		t.Fatal(err)
	}
	save("04-plans", tb)
	if err := tb.Click("任务与执行"); err != nil {
		t.Fatal(err)
	}
	// 选中任务与执行记录，展示 M3 执行填报与操作区
	b.efTask.Set(3)
	b.efSelExec.Set(2)
	save("05-tasks", tb)
	if err := tb.Click("绩效看板"); err != nil {
		t.Fatal(err)
	}
	save("06-dashboard", tb)
	tb.Close()

	// 已发布且存在需求漂移的周计划页
	c := publishedFixtureApp()
	tc := ui.NewTester(c.root, 1360, 860)
	if err := tc.Click("周滚动计划"); err != nil {
		t.Fatal(err)
	}
	save("07-plan-published", tc)
	tc.Close()
}
