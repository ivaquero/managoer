// Command desktop 是 MyGo 原生 UI 桌面端（不使用 WebView）的原型 Gate 版本。
// 运行前先启动 cmd/server；后端地址可用环境变量 MANCHA_API 覆盖，默认 http://127.0.0.1:8080。
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	a := newMainApp()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "萨尔瓦多农场管理平台",
			Width:   1360,
			Height:  860,
			Content: ui.View(a.root),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
