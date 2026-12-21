package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"farm-platform/pkg/dto"
)

func TestParseExecForm(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	future := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	cases := []struct {
		name          string
		taskID        int64
		editing       bool
		batch, inputs string
		date, qty     string
		abnormal      string
		photos        []string
		wantErr       string
		wantQty       float64
		wantWorkDate  string
	}{
		{name: "valid auto batch", taskID: 3, inputs: " 复合肥 2kg ", date: today, qty: "12.5", wantQty: 12.5, wantWorkDate: today},
		{name: "valid manual batch trim", taskID: 3, batch: " SC-KXC-01 ", date: today, qty: "", wantQty: 0, wantWorkDate: today},
		{name: "no task", taskID: 0, date: today, wantErr: "请先选择任务"},
		{name: "empty date", taskID: 3, date: "  ", wantErr: "请填写执行日期"},
		{name: "bad date", taskID: 3, date: "2026/01/01", wantErr: "执行日期格式应为 YYYY-MM-DD"},
		{name: "future date", taskID: 3, date: future, wantErr: "执行日期不能晚于今天"},
		{name: "bad qty", taskID: 3, date: today, qty: "abc", wantErr: "完成数量应为不小于 0 的数字"},
		{name: "negative qty", taskID: 3, date: today, qty: "-1", wantErr: "完成数量应为不小于 0 的数字"},
		{name: "batch space", taskID: 3, batch: "SC 01", date: today, wantErr: "批次码不能包含空格或斜杠"},
		{name: "batch too long", taskID: 3, batch: "SC-012345678901234567890123456789012345678901", date: today, wantErr: "批次码不能超过 40 字"},
		{name: "edit empty batch", taskID: 3, editing: true, date: today, wantErr: "批次码不能为空"},
		{name: "too many photos", taskID: 3, date: today, photos: make([]string, maxExecPhotos+1), wantErr: "最多上传 9 张照片"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			photos := tc.photos
			req, err := parseExecForm(tc.taskID, tc.editing, tc.batch, tc.inputs, tc.date, tc.qty, tc.abnormal, photos)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("期望错误 %q，实际 %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错：%v", err)
			}
			if req.QuantityKg != tc.wantQty {
				t.Fatalf("数量期望 %v，实际 %v", tc.wantQty, req.QuantityKg)
			}
			if req.WorkDate != tc.wantWorkDate {
				t.Fatalf("执行日期期望 %q，实际 %q", tc.wantWorkDate, req.WorkDate)
			}
		})
	}
	// 照片去重且去掉空地址
	req, err := parseExecForm(3, false, "", "", today, "", "", []string{"/uploads/a.jpg", " ", "/uploads/a.jpg", "/uploads/b.jpg"})
	if err != nil || len(req.Photos) != 2 {
		t.Fatalf("照片去重失败：err=%v photos=%v", err, req.Photos)
	}
}

func TestExecutionFormAndValidation(t *testing.T) {
	a := fixtureApp()
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("任务与执行"); err != nil {
		t.Fatalf("click 任务与执行: %v", err)
	}
	for _, want := range []string{
		"任务与执行", "新建任务单", "任务列表（2）", "执行记录填报", "新增执行记录",
		"执行记录（2）", "SC-KXC-20261219-01", "SC-20261220-3-01", "1 条",
		"请先在上方任务列表选择任务，再填写执行记录。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("任务与执行页缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}

	// 选中待办任务：详情出现状态操作与填报入口
	a.efTask.Set(3)
	for _, want := range []string{
		"当前任务：#3 追肥上海青（A2 地块）",
		"状态：待办", "开始执行", "完成任务", "填报此任务", "执行记录 1 条",
	} {
		if !tt.HasText(want) {
			t.Fatalf("选中任务后缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}

	if !tt.HasText("提交执行记录") {
		t.Fatalf("表单缺少提交按钮，texts=%v", tt.Texts())
	}

	// 数量非法
	a.efQty.Set("abc")
	a.submitExecution()
	if !tt.HasText("完成数量应为不小于 0 的数字") {
		t.Fatalf("数量校验未提示，texts=%v", tt.Texts())
	}

	// 未来日期
	a.efQty.Set("12.5")
	a.efDate.Set("2099-01-01")
	a.submitExecution()
	if !tt.HasText("执行日期不能晚于今天") {
		t.Fatalf("日期校验未提示，texts=%v", tt.Texts())
	}

	// 合法表单：离线夹具在发送前拦截
	a.efDate.Set(time.Now().Format("2006-01-02"))
	a.submitExecution()
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("合法表单未进入发送阶段，texts=%v", tt.Texts())
	}

	// 载入记录进入编辑态：显示照片缩略图与移除
	a.startEditExecution(dto.ExecutionRecordDTO{
		ID: 2, TaskID: 3, TaskTitle: "追肥上海青（A2 地块）", TaskType: "田管", TaskStatus: "pending",
		BatchCode: "SC-20261220-3-01", InputItems: "复合肥 2kg", Photos: []string{"/uploads/demo.jpg"},
		WorkDate: "2026-12-20", QuantityKg: 0, RecordedBy: 3, RecordedByName: "阿明",
	})
	for _, want := range []string{"编辑记录 #2", "保存修改", "取消编辑", "已选 1/9 张", "移除"} {
		if !tt.HasText(want) {
			t.Fatalf("编辑态缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}
	if a.efBatch.Peek() != "SC-20261220-3-01" || len(a.efPhotos.Peek()) != 1 || a.efPhotos.Peek()[0] != "/uploads/demo.jpg" {
		t.Fatalf("编辑态未回填批次码/照片：%q %v", a.efBatch.Peek(), a.efPhotos.Peek())
	}
	clickScrolled(t, tt, "移除")
	if len(a.efPhotos.Peek()) != 0 || !tt.HasText("已选 0/9 张") {
		t.Fatalf("移除照片失败：photos=%v texts=%v", a.efPhotos.Peek(), tt.Texts())
	}
	clickScrolled(t, tt, "取消编辑")
	if a.efEditing.Peek() != "" || !tt.HasText("新增执行记录") || tt.HasText("编辑记录 #2") {
		t.Fatalf("取消编辑未重置表单：%q texts=%v", a.efEditing.Peek(), tt.Texts())
	}

	// 已完成任务：仅管理角色可见“重新打开”，不再显示“开始执行”
	a.efTask.Set(1)
	if !tt.HasText("重新打开") || tt.HasText("开始执行") {
		t.Fatalf("已完成任务操作区不正确，texts=%v", tt.Texts())
	}
}

func TestAddPhotoLimitAndUploadGuards(t *testing.T) {
	a := fixtureApp()
	for i := 0; i < maxExecPhotos; i++ {
		a.addPhotoURL(fmt.Sprintf("/uploads/p%d.jpg", i))
	}
	if len(a.efPhotos.Peek()) != maxExecPhotos {
		t.Fatalf("照片数量期望 %d，实际 %d", maxExecPhotos, len(a.efPhotos.Peek()))
	}
	a.addPhotoURL("/uploads/p0.jpg") // 重复不计数
	if len(a.efPhotos.Peek()) != maxExecPhotos {
		t.Fatalf("重复地址不应增加照片数，实际 %d", len(a.efPhotos.Peek()))
	}
	a.addPhotoURL("/uploads/p99.jpg") // 超限拒绝
	if len(a.efPhotos.Peek()) != maxExecPhotos {
		t.Fatalf("超限照片不应加入，实际 %d", len(a.efPhotos.Peek()))
	}
	if a.notice.Peek() != "最多上传 9 张照片" {
		t.Fatalf("超限提示不正确：%q", a.notice.Peek())
	}

	// 非图片文件与离线状态拦截
	a.resetExecForm()
	a.importPhotos([]string{"C:/tmp/readme.txt"})
	if a.notice.Peek() != "仅支持 JPG / PNG / WebP / GIF 图片" {
		t.Fatalf("非图片文件提示不正确：%q", a.notice.Peek())
	}
	a.importPhotos([]string{"C:/tmp/a.jpg"})
	if a.notice.Peek() != "离线模式：未上传图片" {
		t.Fatalf("离线上传提示不正确：%q", a.notice.Peek())
	}
}

func TestExecutionRolePermissions(t *testing.T) {
	// 检查员：只读任务与执行记录
	a := fixtureApp()
	a.userID.Set(4)
	a.userRole.Set("inspector")
	a.perms.Set([]string{"platform:read", "demand:view", "plan:view", "task:view", "exec:view", "dashboard:view"})
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("任务与执行"); err != nil {
		t.Fatalf("click 任务与执行: %v", err)
	}
	if !tt.HasText("SC-KXC-20261219-01") {
		t.Fatalf("检查员应可查看执行记录，texts=%v", tt.Texts())
	}
	if tt.HasText("执行记录填报") || tt.HasText("提交执行记录") || tt.HasText("选择照片") {
		t.Fatalf("检查员不应看到填报入口，texts=%v", tt.Texts())
	}
	a.efTask.Set(3)
	if !tt.HasText("当前角色仅可查看任务与执行记录。") {
		t.Fatalf("检查员任务详情应提示只读，texts=%v", tt.Texts())
	}

	// 分区责任人：可操作本人任务并填报，但不能操作他人任务或他人填报的记录
	b := fixtureApp()
	b.userID.Set(3)
	b.userRole.Set("worker")
	b.perms.Set([]string{"platform:read", "demand:view", "plan:view", "task:view", "task:execute", "exec:view", "exec:create", "dashboard:view"})
	tb := ui.NewTester(b.root, 1360, 860)
	defer tb.Close()
	if err := tb.Click("任务与执行"); err != nil {
		t.Fatalf("click 任务与执行: %v", err)
	}
	b.efTask.Set(3)
	if !tb.HasText("开始执行") || !tb.HasText("填报此任务") {
		t.Fatalf("责任人应可操作本人任务，texts=%v", tb.Texts())
	}
	tasks := append([]dto.TaskDTO{}, b.tasks.Peek()...)
	tasks = append(tasks, dto.TaskDTO{ID: 9, Title: "巡检（B1 地块）", TaskType: "检查", AssigneeID: 2, AssigneeName: "林主管", DueDate: "2026-12-22", Status: "pending"})
	b.tasks.Set(tasks)
	b.efTask.Set(9)
	if !tb.HasText("该任务未指派给当前账号，仅生产主管或场长可代为操作与填报。") ||
		!tb.HasText("未指派给当前账号，无法填报执行记录") || tb.HasText("开始执行") || tb.HasText("提交执行记录") {
		t.Fatalf("非本人任务应不可操作/填报，texts=%v", tb.Texts())
	}
	// 本人填报的记录可编辑/删除
	b.efSelExec.Set(2)
	if !tb.HasText("载入编辑") || !tb.HasText("删除记录") {
		t.Fatalf("本人填报记录应可编辑/删除，texts=%v", tb.Texts())
	}
	// 他人填报的记录只读
	recs := append([]dto.ExecutionRecordDTO{}, b.executions.Peek()...)
	recs = append(recs, dto.ExecutionRecordDTO{
		ID: 5, TaskID: 9, TaskTitle: "巡检（B1 地块）", BatchCode: "SC-XGC-01", WorkDate: "2026-12-20",
		RecordedBy: 2, RecordedByName: "林主管", Photos: []string{},
	})
	b.executions.Set(recs)
	b.efSelExec.Set(5)
	if !tb.HasText("仅填报人本人或管理角色可修改/删除") || tb.HasText("载入编辑") {
		t.Fatalf("他人记录应只读，texts=%v", tb.Texts())
	}
}

// clickScrolled 对位于滚动容器下方、当前视口外的控件先向下滚动再点击。
func clickScrolled(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err == nil {
		return
	}
	for _, dy := range []float32{-420, 420, -420} {
		tt.Scroll(ui.Point{X: 680, Y: 480}, 0, dy)
		tt.Frame()
		if err := tt.Click(label); err == nil {
			return
		}
	}
	t.Fatalf("click %s 失败（滚动后仍不可点击）", label)
}
