package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"mancha/pkg/dto"
)

const maxExecPhotos = 9

// pickPhotoFiles 由系统文件选择器返回图片路径；测试中可替换注入。
var pickPhotoFiles = func() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: "选择现场照片",
		Filters: []mygo.FileFilter{
			{Name: "图片", Extensions: []string{"jpg", "jpeg", "png", "webp", "gif"}},
		},
		Multiple: true,
	})
}

func taskStatusLabel(status string) string {
	switch status {
	case "done":
		return "已完成"
	case "in_progress":
		return "进行中"
	default:
		return "待办"
	}
}

func taskStatusColor(status string) s.Color {
	switch status {
	case "done":
		return s.Palette.Success
	case "in_progress":
		return s.Palette.Warning
	default:
		return s.Palette.Text
	}
}

// parseExecForm 校验执行记录表单并生成请求体（纯函数，便于单测）。
func parseExecForm(taskID int64, editing bool, batch, inputs, date, qtyText, abnormal string, photos []string) (dto.CreateExecutionRequest, error) {
	if taskID <= 0 {
		return dto.CreateExecutionRequest{}, fmt.Errorf("请先选择任务")
	}
	date = strings.TrimSpace(date)
	if date == "" {
		return dto.CreateExecutionRequest{}, fmt.Errorf("请填写执行日期")
	}
	d, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return dto.CreateExecutionRequest{}, fmt.Errorf("执行日期格式应为 YYYY-MM-DD")
	}
	today := time.Now().Format("2006-01-02")
	td, _ := time.ParseInLocation("2006-01-02", today, time.Local)
	if d.After(td) {
		return dto.CreateExecutionRequest{}, fmt.Errorf("执行日期不能晚于今天")
	}
	qty := 0.0
	if s := strings.TrimSpace(qtyText); s != "" {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return dto.CreateExecutionRequest{}, fmt.Errorf("完成数量应为不小于 0 的数字")
		}
		if v > 1000000 {
			return dto.CreateExecutionRequest{}, fmt.Errorf("完成数量超出合理范围")
		}
		qty = math.Round(v*100) / 100
	}
	batch = strings.TrimSpace(batch)
	if editing && batch == "" {
		return dto.CreateExecutionRequest{}, fmt.Errorf("批次码不能为空")
	}
	if len([]rune(batch)) > 40 {
		return dto.CreateExecutionRequest{}, fmt.Errorf("批次码不能超过 40 字")
	}
	if strings.ContainsAny(batch, " \t\r\n/\\") {
		return dto.CreateExecutionRequest{}, fmt.Errorf("批次码不能包含空格或斜杠")
	}
	inputs = strings.TrimSpace(inputs)
	if len([]rune(inputs)) > 200 {
		return dto.CreateExecutionRequest{}, fmt.Errorf("投入品不能超过 200 字")
	}
	abnormal = strings.TrimSpace(abnormal)
	if len([]rune(abnormal)) > 500 {
		return dto.CreateExecutionRequest{}, fmt.Errorf("异常说明不能超过 500 字")
	}
	if len(photos) > maxExecPhotos {
		return dto.CreateExecutionRequest{}, fmt.Errorf("最多上传 9 张照片")
	}
	cleanPhotos := make([]string, 0, len(photos))
	for _, p := range photos {
		if u := strings.TrimSpace(p); u != "" && !slices.Contains(cleanPhotos, u) {
			cleanPhotos = append(cleanPhotos, u)
		}
	}
	return dto.CreateExecutionRequest{
		BatchCode: batch, InputItems: inputs, Photos: cleanPhotos,
		Abnormal: abnormal, WorkDate: date, QuantityKg: qty,
	}, nil
}

// ---------- 表单与状态动作 ----------

// resetExecForm 清空执行记录表单（保留当前选中任务与执行日期）。
func (a *app) resetExecForm() {
	a.efEditing.Set("")
	a.efBatch.Set("")
	a.efInputs.Set("")
	a.efAbnormal.Set("")
	a.efQty.Set("")
	a.efPhotos.Set([]string{})
	a.efUploading.Set(false)
	if strings.TrimSpace(a.efDate.Peek()) == "" {
		a.efDate.Set(time.Now().Format("2006-01-02"))
	}
}

// focusExecForm 将表单切换到指定任务（编辑态下先重置）。
func (a *app) focusExecForm(taskID int64) {
	if a.efEditing.Peek() != "" {
		a.resetExecForm()
	}
	a.efTask.Set(taskID)
}

// startEditExecution 把一条执行记录载入表单进入编辑态。
func (a *app) startEditExecution(rec dto.ExecutionRecordDTO) {
	a.efTask.Set(rec.TaskID)
	a.efEditing.Set(strconv.FormatInt(rec.ID, 10))
	a.efBatch.Set(rec.BatchCode)
	a.efInputs.Set(rec.InputItems)
	a.efDate.Set(rec.WorkDate)
	if rec.QuantityKg > 0 {
		a.efQty.Set(strconv.FormatFloat(rec.QuantityKg, 'f', -1, 64))
	} else {
		a.efQty.Set("")
	}
	a.efAbnormal.Set(rec.Abnormal)
	photos := append([]string{}, rec.Photos...)
	a.efPhotos.Set(photos)
	a.setNotice(fmt.Sprintf("已载入执行记录 #%d，可修改后保存", rec.ID), false)
}

// addPhotoURL 将已上传照片地址加入表单（去重、最多 9 张）。
func (a *app) addPhotoURL(url string) {
	url = strings.TrimSpace(url)
	if url == "" {
		return
	}
	cur := append([]string{}, a.efPhotos.Peek()...)
	if slices.Contains(cur, url) {
		return
	}
	if len(cur) >= maxExecPhotos {
		a.setNotice("最多上传 9 张照片", true)
		return
	}
	a.efPhotos.Set(append(cur, url))
}

func (a *app) removePhoto(url string) {
	cur := a.efPhotos.Peek()
	out := make([]string, 0, len(cur))
	for _, u := range cur {
		if u != url {
			out = append(out, u)
		}
	}
	a.efPhotos.Set(out)
}

func (a *app) photoURL(u string) string {
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u
	}
	return a.baseURL + u
}

// pickPhotos 打开系统图片选择器（后台等待，选好后在主线程上传）。
func (a *app) pickPhotos() {
	if a.efUploading.Peek() || a.busy.Peek() {
		return
	}
	c := ui.Current()
	go func() {
		paths, err := pickPhotoFiles()
		if err != nil || len(paths) == 0 {
			return
		}
		c.Post(func() { a.importPhotos(paths) })
	}()
}

// importPhotos 接收本地图片路径：校验扩展名与数量上限，后台压缩至 500KB 内并逐张上传，失败自动汇总提示。
func (a *app) importPhotos(paths []string) {
	if !a.can("exec:create") {
		a.setNotice("当前角色无填报执行记录权限", true)
		return
	}
	valid := filterImagePaths(paths)
	if len(valid) == 0 {
		a.setNotice("仅支持 JPG / PNG / WebP / GIF 图片", true)
		return
	}
	if len(valid)+len(a.efPhotos.Peek()) > maxExecPhotos {
		a.setNotice("最多上传 9 张照片", true)
		return
	}
	if a.offline || a.client.token == "" {
		a.setNotice("离线模式：未上传图片", true)
		return
	}
	if a.efUploading.Peek() {
		return
	}
	a.efUploading.Set(true)
	c := ui.Current()
	cl := a.client
	go func() {
		urls := make([]string, 0, len(valid))
		var firstErr error
		for _, p := range valid {
			name, data, err := prepareImageForUpload(p)
			if err == nil {
				var res dto.UploadResult
				res, err = cl.UploadImageBytes(name, data)
				if err == nil {
					urls = append(urls, res.URL)
				}
			}
			if err != nil && firstErr == nil {
				firstErr = err
			}
		}
		c.Post(func() {
			a.efUploading.Set(false)
			if len(urls) > 0 {
				merged := append([]string{}, a.efPhotos.Peek()...)
				for _, u := range urls {
					if !slices.Contains(merged, u) && len(merged) < maxExecPhotos {
						merged = append(merged, u)
					}
				}
				a.efPhotos.Set(merged)
			}
			switch {
			case firstErr != nil && len(urls) > 0:
				a.setNotice(fmt.Sprintf("已上传 %d 张，其余失败：%s", len(urls), firstErr.Error()), true)
			case firstErr != nil:
				a.setNotice("上传图片失败："+firstErr.Error(), true)
			default:
				a.setNotice(fmt.Sprintf("已上传 %d 张照片", len(urls)), false)
			}
		})
	}()
}

// submitExecution 校验表单并调用新增/修改执行记录接口（新增带 Idempotency-Key）。
func (a *app) submitExecution() {
	if a.busy.Peek() {
		return
	}
	if a.efUploading.Peek() {
		a.setNotice("照片正在上传，请稍候", true)
		return
	}
	taskID := a.efTask.Peek()
	editingID := strings.TrimSpace(a.efEditing.Peek())
	req, err := parseExecForm(taskID, editingID != "", a.efBatch.Peek(), a.efInputs.Peek(),
		a.efDate.Peek(), a.efQty.Peek(), a.efAbnormal.Peek(), a.efPhotos.Peek())
	if err != nil {
		a.setNotice(err.Error(), true)
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	photos := append([]string{}, req.Photos...)
	go func() {
		var (
			msg     string
			callErr error
		)
		if editingID != "" {
			id, _ := strconv.ParseInt(editingID, 10, 64)
			batch, inputs, abnormal, workDate, qty := req.BatchCode, req.InputItems, req.Abnormal, req.WorkDate, req.QuantityKg
			rec, err := cl.UpdateExecution(id, dto.UpdateExecutionRequest{
				BatchCode: &batch, InputItems: &inputs, Photos: &photos,
				Abnormal: &abnormal, WorkDate: &workDate, QuantityKg: &qty,
			})
			callErr = err
			if err == nil {
				msg = fmt.Sprintf("执行记录已更新：#%d 批次 %s", rec.ID, rec.BatchCode)
			}
		} else {
			rec, err := cl.CreateExecution(taskID, req, fmt.Sprintf("exec-%d-%d", taskID, time.Now().UnixNano()))
			callErr = err
			if err == nil {
				msg = fmt.Sprintf("执行记录已保存：#%d 批次 %s", rec.ID, rec.BatchCode)
			}
		}
		c.Post(func() {
			a.busy.Set(false)
			if callErr != nil {
				a.setNotice("保存执行记录失败："+callErr.Error(), true)
				return
			}
			a.setNotice(msg, false)
			a.resetExecForm()
			a.reloadAsync()
		})
	}()
}

// deleteExecution 删除选中执行记录（仅填报人本人或管理角色可见入口）。
func (a *app) deleteExecution(id int64) {
	if a.busy.Peek() {
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	go func() {
		err := cl.DeleteExecution(id)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("删除执行记录失败："+err.Error(), true)
				return
			}
			a.setNotice(fmt.Sprintf("执行记录 #%d 已删除", id), false)
			if a.efEditing.Peek() == strconv.FormatInt(id, 10) {
				a.resetExecForm()
			}
			if a.efSelExec.Peek() == id {
				a.efSelExec.Set(0)
			}
			a.reloadAsync()
		})
	}()
}

// startTaskStatus 执行任务状态流转（开始执行 / 完成任务 / 重新打开）。
func (a *app) startTaskStatus(id int64, status string) {
	if a.busy.Peek() {
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	label := "更新任务"
	switch status {
	case "in_progress":
		label = "开始执行"
	case "done":
		label = "完成任务"
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	go func() {
		t, err := cl.SetTaskStatus(id, status, fmt.Sprintf("task-status-%d-%d", id, time.Now().UnixNano()))
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice(label+"失败："+err.Error(), true)
				return
			}
			msg := fmt.Sprintf("任务 #%d 状态已更新为 %s", t.ID, taskStatusLabel(t.Status))
			if t.Status == "done" && t.TaskType == "采收" && t.ExecutedKg > 0 {
				msg += fmt.Sprintf("，实际采收回写 %.1f kg", t.ExecutedKg)
			}
			a.setNotice(msg, false)
			a.reloadAsync()
		})
	}()
}

// ---------- 视图 ----------

func (a *app) tasksPage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("任务与执行").Style(textTitle)
				ui.Text(func() string {
					return fmt.Sprintf("%s · 共 %d 项 · 逾期 %d 项 · 执行记录 %d 条",
						a.week.Get(), len(a.tasks.Get()), countOverdue(a.tasks.Get()), len(a.executions.Get()))
				}).Style(textMuted)
			})

			a.taskCreateCard()

			ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(268), s.Gap(12), s.Align(s.Start))).Children(func() {
				card(s.Of(s.Grow(1), s.Height(268), s.MinWidth(0))).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("任务列表（%d）", len(a.tasks.Get())) }).Style(textH2)
					ui.Table(a.tasks, func(t dto.TaskDTO) int64 { return t.ID }, []ui.TableColumn{
						{Title: "ID", Width: 42, Align: s.End},
						{Title: "标题", MinWidth: 150},
						{Title: "类型", Width: 52},
						{Title: "责任人", Width: 66},
						{Title: "截止日期", Width: 90},
						{Title: "状态", Width: 70},
						{Title: "逾期", Width: 56},
						{Title: "执行", Width: 58, Align: s.End},
						{Title: "备注", Width: 100},
					}, func(t dto.TaskDTO, col int) {
						switch col {
						case 0:
							ui.Text(strconv.FormatInt(t.ID, 10))
						case 1:
							ui.Text(t.Title)
						case 2:
							ui.Text(t.TaskType)
						case 3:
							ui.Text(t.AssigneeName)
						case 4:
							ui.Text(t.DueDate)
						case 5:
							ui.Text(taskStatusLabel(t.Status)).Style(s.FontWeight(s.Bold), s.TextColor(taskStatusColor(t.Status)))
						case 6:
							if t.Overdue {
								ui.Text("逾期").Style(s.TextColor(s.Palette.Danger), s.FontWeight(s.Bold))
							} else {
								ui.Text("—").Style(textMuted)
							}
						case 7:
							if t.ExecutionCount > 0 {
								ui.Text(fmt.Sprintf("%d 条", t.ExecutionCount))
							} else {
								ui.Text("—").Style(textMuted)
							}
						case 8:
							ui.Text(t.Note).Style(textMuted)
						}
					}).Select(a.efTask).Label("任务列表").Style(s.Of(s.Grow(1), s.MinHeight(0)))
					ui.Text("单击行选中任务；右侧可查看详情、流转任务状态，下方填报执行记录与照片。").Style(textMuted)
				})

				card(s.Of(s.Width(330), s.Height(268))).Children(func() {
					ui.Text("选中任务").Style(textH2)
					ui.Dynamic(a.taskDetailPanel)
				})
			})

			a.execFormCard()
			a.execListCard()
		})
	})
}

func (a *app) taskCreateCard() {
	ui.Show(func() bool { return a.can("task:create") }, func() {
		card().Children(func() {
			ui.Text("新建任务单").Style(textH2)
			ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
				field("任务标题 *", func() {
					ui.TextInput(a.tfTitle).Placeholder("如：追肥上海青（A2 地块）").Label("任务标题").Style(s.Width(s.Fill))
				}, s.Grow(1))
				field("类型", func() {
					ui.Select(a.tfType, []string{"育苗", "定植", "田管", "采收", "检查", "其他"}).Label("任务类型").Style(s.Width(100))
				})
				field("截止日期 *", func() {
					ui.TextInput(a.tfDue).Placeholder("YYYY-MM-DD").Label("截止日期").Style(s.Width(130))
				})
			})
			ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
				field("关联计划", func() {
					planIDs := ui.NewMemoFunc(func() []string {
						rows := a.plans.Get()
						ids := make([]string, 0, len(rows)+1)
						ids = append(ids, "")
						for _, r := range rows {
							ids = append(ids, strconv.FormatInt(r.ID, 10))
						}
						return ids
					}, nil)
					ui.SelectNamed(a.tfPlan, planIDs, func(v string) string {
						if v == "" {
							return "不关联计划"
						}
						for _, r := range a.plans.Peek() {
							if strconv.FormatInt(r.ID, 10) == v {
								return fmt.Sprintf("#%d %s · %s（%s）", r.ID, r.VarietyName, r.PlotName, r.Week)
							}
						}
						return "计划 #" + v
					}).Label("关联计划").Style(s.Width(240))
				})
				field("责任人 *", func() {
					userIDs := ui.NewMemoFunc(func() []string {
						us := a.users.Get()
						ids := make([]string, 0, len(us))
						for _, u := range us {
							ids = append(ids, strconv.FormatInt(u.ID, 10))
						}
						return ids
					}, nil)
					ui.SelectNamed(a.tfAssignee, userIDs, a.userOptionName).Label("责任人").Style(s.Width(150))
				})
				field("检查人", func() {
					checkerIDs := ui.NewMemoFunc(func() []string {
						us := a.users.Get()
						ids := make([]string, 0, len(us)+1)
						ids = append(ids, "")
						for _, u := range us {
							ids = append(ids, strconv.FormatInt(u.ID, 10))
						}
						return ids
					}, nil)
					ui.SelectNamed(a.tfChecker, checkerIDs, func(v string) string {
						if v == "" {
							return "不指定"
						}
						return a.userOptionName(v)
					}).Label("检查人").Style(s.Width(150))
				})
				ui.Column().Style(s.Of(s.Grow(1), s.Gap(4), s.MinWidth(0))).Children(func() {
					ui.Text("备注").Style(textMuted)
					ui.TextInput(a.tfNote).Placeholder("可选").Label("备注").Style(s.Width(s.Fill))
				})
				ui.PrimaryButton("创建任务").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitTask)
			})
		})
	}, func() {
		card().Children(func() {
			ui.Text("新建任务单").Style(textH2)
			ui.Text("当前角色无创建任务权限，仅可查看任务列表并处理指派给自己的任务。").Style(textMuted)
		})
	})
}

func (a *app) taskDetailPanel() {
	id := a.efTask.Get()
	tasks := a.tasks.Get()
	var t *dto.TaskDTO
	for i := range tasks {
		if tasks[i].ID == id {
			t = &tasks[i]
			break
		}
	}
	if t == nil {
		ui.Text("请先在左侧列表单击选择一个任务，再查看详情、流转状态或填报执行记录。").Style(textMuted)
		return
	}
	ui.Text(t.Title).Style(s.FontSize(15), s.FontWeight(s.Bold))
	ui.Text(fmt.Sprintf("类型 %s · 责任人 %s · 截止 %s", t.TaskType, t.AssigneeName, t.DueDate)).Style(textSmall)
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text("状态："+taskStatusLabel(t.Status)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(taskStatusColor(t.Status)))
		if t.Overdue {
			ui.Text("逾期").Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.FontWeight(s.Bold))
		}
	})
	execText := fmt.Sprintf("执行记录 %d 条 · 累计 %.1f kg", t.ExecutionCount, t.ExecutedKg)
	if t.LastExecutionDate != "" {
		execText += " · 最近执行 " + t.LastExecutionDate
	}
	ui.Text(execText).Style(textMuted)
	if t.Note != "" {
		ui.Text("备注：" + t.Note).Style(textMuted)
	}
	if !a.can("task:execute") {
		ui.Text("当前角色仅可查看任务与执行记录。").Style(textMuted)
		return
	}
	operable := a.can("exec:manage") || t.AssigneeID == a.userID.Get()
	if !operable {
		ui.Text("该任务未指派给当前账号，仅生产主管或场长可代为操作与填报。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		return
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		switch t.Status {
		case "pending":
			ui.PrimaryButton("开始执行").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.startTaskStatus(t.ID, "in_progress") })
			ui.PrimaryButton("完成任务").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.startTaskStatus(t.ID, "done") })
		case "in_progress":
			ui.PrimaryButton("完成任务").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.startTaskStatus(t.ID, "done") })
		case "done":
			if a.can("exec:manage") {
				ui.Button("重新打开").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.startTaskStatus(t.ID, "in_progress") })
			}
		}
		if a.can("exec:create") {
			ui.Button("填报此任务").OnClick(func() { a.focusExecForm(t.ID) })
		}
	})
}

func (a *app) execFormCard() {
	ui.Show(func() bool { return a.can("exec:create") }, func() {
		card().Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text("执行记录填报").Style(textH2)
				ui.Text(func() string {
					if id := a.efEditing.Get(); id != "" {
						return "编辑记录 #" + id
					}
					return "新增执行记录"
				}).Style(textMuted)
			})
			ui.Dynamic(func() {
				id := a.efTask.Get()
				tasks := a.tasks.Get()
				var t *dto.TaskDTO
				for i := range tasks {
					if tasks[i].ID == id {
						t = &tasks[i]
						break
					}
				}
				if t == nil {
					ui.Text("请先在上方任务列表选择任务，再填写执行记录。").Style(textMuted)
					return
				}
				if !a.can("exec:manage") && t.AssigneeID != a.userID.Get() {
					ui.Text(fmt.Sprintf("当前任务：#%d %s：未指派给当前账号，无法填报执行记录（仅任务责任人、生产主管或场长可填报）。", t.ID, t.Title)).Style(textMuted)
					return
				}
				ui.Text(fmt.Sprintf("当前任务：#%d %s（%s · 责任人 %s）", t.ID, t.Title, t.TaskType, t.AssigneeName)).Style(s.FontSize(13), s.FontWeight(s.Bold))
				ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
					field("批次码", func() {
						ui.TextInput(a.efBatch).Placeholder("留空自动生成，如 SC-260101-12-01").Label("批次码").Style(s.Width(s.Fill))
					}, s.Grow(1))
					field("执行日期 *", func() {
						ui.TextInput(a.efDate).Placeholder("YYYY-MM-DD").Label("执行日期").Style(s.Width(130))
					})
					field("完成数量（kg）", func() {
						ui.TextInput(a.efQty).Placeholder("采收/定植等填写").Label("完成数量").Style(s.Width(140))
					})
				})
				ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
					field("投入品", func() {
						ui.TextInput(a.efInputs).Placeholder("如：复合肥 2kg / 无").Label("投入品").Style(s.Width(s.Fill))
					}, s.Grow(1))
					field("异常说明", func() {
						ui.TextInput(a.efAbnormal).Placeholder("如：果面少量日灼，无异常可留空").Label("异常说明").Style(s.Width(s.Fill))
					}, s.Grow(1))
				})

				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text("现场照片").Style(textMuted)
						ui.Button("选择照片").Disabled(func() bool { return a.efUploading.Get() }).OnClick(a.pickPhotos)
						ui.Show(func() bool { return a.efUploading.Get() }, func() {
							ui.Text("上传中…").Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
						})
						ui.Text(func() string { return fmt.Sprintf("已选 %d/9 张", len(a.efPhotos.Get())) }).Style(textMuted)
					})
					ui.Dynamic(func() {
						photos := a.efPhotos.Get()
						if len(photos) == 0 {
							return
						}
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							for _, u := range photos {
								url := u
								ui.Column().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
									netimage.Image(a.photoURL(url), netimage.Options{MaxSide: 200}).Style(s.Width(64), s.Height(64), s.Radius(6))
									ui.Button("移除").OnClick(func() { a.removePhoto(url) })
								})
							}
						})
					})
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(46), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
						s.Radius(8), s.Align(s.Center), s.Justify(s.Center))).OnFileDrop(a.importPhotos).Children(func() {
						ui.Text("将图片拖拽到此处上传（JPG / PNG / WebP / GIF，客户端自动压缩至 500KB 内）").Style(textMuted)
					})
				})

				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.PrimaryButton(func() string {
						if a.efEditing.Get() != "" {
							return "保存修改"
						}
						return "提交执行记录"
					}).Disabled(func() bool { return a.busy.Get() || a.efUploading.Get() }).OnClick(a.submitExecution)
					ui.Show(func() bool { return a.efEditing.Get() != "" }, func() {
						ui.Button("取消编辑").OnClick(a.resetExecForm)
					})
					ui.Text("批次码全局唯一，留空自动生成；首次填报自动将待办任务置为进行中；采收记录数量合计回写计划行实际采收量，供应量优先取实际值。").Style(textMuted)
				})
			})
		})
	})
}

func (a *app) execListCard() {
	card().Children(func() {
		ui.Text(func() string { return fmt.Sprintf("执行记录（%d）", len(a.executions.Get())) }).Style(textH2)
		ui.Table(a.executions, func(r dto.ExecutionRecordDTO) int64 { return r.ID }, []ui.TableColumn{
			{Title: "ID", Width: 46, Align: s.End},
			{Title: "任务", MinWidth: 180},
			{Title: "批次码", Width: 150},
			{Title: "执行日期", Width: 92},
			{Title: "数量(kg)", Width: 78, Align: s.End},
			{Title: "投入品", Width: 110},
			{Title: "异常", Width: 140},
			{Title: "照片", Width: 48, Align: s.End},
			{Title: "填报人", Width: 72},
		}, func(r dto.ExecutionRecordDTO, col int) {
			switch col {
			case 0:
				ui.Text(strconv.FormatInt(r.ID, 10))
			case 1:
				ui.Text(r.TaskTitle)
			case 2:
				ui.Text(r.BatchCode)
			case 3:
				ui.Text(r.WorkDate)
			case 4:
				ui.Text(kgText(r.QuantityKg))
			case 5:
				ui.Text(r.InputItems).Style(textMuted)
			case 6:
				if r.Abnormal != "" {
					ui.Text(r.Abnormal).Style(s.TextColor(s.Palette.Danger))
				} else {
					ui.Text("—").Style(textMuted)
				}
			case 7:
				ui.Text(strconv.Itoa(len(r.Photos)))
			case 8:
				ui.Text(r.RecordedByName)
			}
		}).Select(a.efSelExec).Label("执行记录列表").Style(s.Height(190))
		ui.Dynamic(func() {
			sel := a.efSelExec.Get()
			recs := a.executions.Get()
			var rec *dto.ExecutionRecordDTO
			for i := range recs {
				if recs[i].ID == sel {
					rec = &recs[i]
					break
				}
			}
			if rec == nil {
				ui.Text("单击执行记录行可选中；填报人本人或生产主管/场长可载入编辑或删除。").Style(textMuted)
				return
			}
			editable := a.can("exec:manage") || rec.RecordedBy == a.userID.Get()
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(fmt.Sprintf("选中记录 #%d · 批次 %s · %s", rec.ID, rec.BatchCode, rec.TaskTitle)).Style(s.FontSize(13))
				if editable && a.can("exec:create") {
					ui.Button("载入编辑").OnClick(func() { a.startEditExecution(*rec) })
					ui.Button("删除记录").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.deleteExecution(rec.ID) })
				} else {
					ui.Text("仅填报人本人或管理角色可修改/删除").Style(textMuted)
				}
			})
		})
	})
}
