package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"mancha/pkg/dto"
)

const maxInspectPhotos = 9

// 日检/周检预设检查项（各 5 项）；检查结果逐项选择 pass/fail/na，异常项须填写问题说明。
var (
	dailyCheckItemNames  = []string{"田间卫生与杂草", "灌溉与排水", "病虫害情况", "农事操作规范", "安全防护与工具"}
	weeklyCheckItemNames = []string{"计划执行进度", "分区责任落实", "投入品与批次记录", "执行记录完整性", "整改落实复核"}
)

func checkItemNames(checkType string) []string {
	if checkType == "weekly" {
		return weeklyCheckItemNames
	}
	return dailyCheckItemNames
}

func checkTypeLabel(t string) string {
	if t == "weekly" {
		return "周检"
	}
	return "日检"
}

func inspectStatusLabel(st string) string {
	if st == "closed" {
		return "已闭环"
	}
	return "待销项"
}

func inspectStatusColor(st string) s.Color {
	if st == "closed" {
		return s.Palette.Success
	}
	return s.Palette.Warning
}

func inspectItemResultLabel(r string) string {
	switch r {
	case "fail":
		return "异常"
	case "na":
		return "不适用"
	default:
		return "合格"
	}
}

func inspectItemResultColor(r string) s.Color {
	switch r {
	case "fail":
		return s.Palette.Danger
	case "na":
		return s.Palette.TextMuted
	default:
		return s.Palette.Success
	}
}

func rectStatusLabel(st string) string {
	switch st {
	case "submitted":
		return "待复查"
	case "closed":
		return "已销项"
	default:
		return "待整改"
	}
}

func rectStatusColor(st string) s.Color {
	switch st {
	case "closed":
		return s.Palette.Success
	case "submitted":
		return s.Palette.Warning
	default:
		return s.Palette.Text
	}
}

type inspectItemInput struct {
	Name   string
	Result string
	Remark string
}

// parseInspectForm 校验检查单表单并生成请求体（纯函数，便于单测）。
func parseInspectForm(checkType, date, title, note string, photos []string, items []inspectItemInput) (dto.CreateInspectionRequest, error) {
	if checkType != "daily" && checkType != "weekly" {
		return dto.CreateInspectionRequest{}, fmt.Errorf("检查类型不合法")
	}
	date = strings.TrimSpace(date)
	if date == "" {
		return dto.CreateInspectionRequest{}, fmt.Errorf("请填写检查日期")
	}
	d, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return dto.CreateInspectionRequest{}, fmt.Errorf("检查日期格式应为 YYYY-MM-DD")
	}
	td, _ := time.ParseInLocation("2006-01-02", time.Now().Format("2006-01-02"), time.Local)
	if d.After(td) {
		return dto.CreateInspectionRequest{}, fmt.Errorf("检查日期不能晚于今天")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return dto.CreateInspectionRequest{}, fmt.Errorf("请填写检查主题")
	}
	if len([]rune(title)) > 120 {
		return dto.CreateInspectionRequest{}, fmt.Errorf("检查主题不能超过 120 字")
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 500 {
		return dto.CreateInspectionRequest{}, fmt.Errorf("检查说明不能超过 500 字")
	}
	if len(photos) > maxInspectPhotos {
		return dto.CreateInspectionRequest{}, fmt.Errorf("最多上传 9 张照片")
	}
	cleanPhotos := make([]string, 0, len(photos))
	for _, p := range photos {
		if u := strings.TrimSpace(p); u != "" && !slices.Contains(cleanPhotos, u) {
			cleanPhotos = append(cleanPhotos, u)
		}
	}
	if len(items) == 0 {
		return dto.CreateInspectionRequest{}, fmt.Errorf("请至少填写一个检查项")
	}
	reqItems := make([]dto.InspectionItemRequest, 0, len(items))
	for i, it := range items {
		name := strings.TrimSpace(it.Name)
		if name == "" {
			return dto.CreateInspectionRequest{}, fmt.Errorf("第 %d 个检查项缺少名称", i+1)
		}
		if len([]rune(name)) > 60 {
			return dto.CreateInspectionRequest{}, fmt.Errorf("检查项名称不能超过 60 字")
		}
		result := strings.TrimSpace(it.Result)
		if result != "pass" && result != "fail" && result != "na" {
			return dto.CreateInspectionRequest{}, fmt.Errorf("检查项「%s」的结果不合法", name)
		}
		remark := strings.TrimSpace(it.Remark)
		if len([]rune(remark)) > 200 {
			return dto.CreateInspectionRequest{}, fmt.Errorf("检查项备注不能超过 200 字")
		}
		if result == "fail" && remark == "" {
			return dto.CreateInspectionRequest{}, fmt.Errorf("异常检查项「%s」须填写问题说明", name)
		}
		reqItems = append(reqItems, dto.InspectionItemRequest{Name: name, Result: result, Remark: remark})
	}
	return dto.CreateInspectionRequest{
		CheckDate: date, CheckType: checkType, Title: title, Note: note, Photos: cleanPhotos, Items: reqItems,
	}, nil
}

// parseRectForm 校验下发整改单表单并生成请求体（纯函数）。
func parseRectForm(inspectionID int64, itemID, title, issue, requirement, due string) (dto.CreateRectificationRequest, error) {
	if inspectionID <= 0 {
		return dto.CreateRectificationRequest{}, fmt.Errorf("请先选择检查单")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return dto.CreateRectificationRequest{}, fmt.Errorf("请填写整改事项")
	}
	if len([]rune(title)) > 120 {
		return dto.CreateRectificationRequest{}, fmt.Errorf("整改事项不能超过 120 字")
	}
	issue = strings.TrimSpace(issue)
	if len([]rune(issue)) > 500 {
		return dto.CreateRectificationRequest{}, fmt.Errorf("问题描述不能超过 500 字")
	}
	requirement = strings.TrimSpace(requirement)
	if len([]rune(requirement)) > 300 {
		return dto.CreateRectificationRequest{}, fmt.Errorf("整改要求不能超过 300 字")
	}
	due = strings.TrimSpace(due)
	if due == "" {
		return dto.CreateRectificationRequest{}, fmt.Errorf("请填写整改期限")
	}
	d, err := time.ParseInLocation("2006-01-02", due, time.Local)
	if err != nil {
		return dto.CreateRectificationRequest{}, fmt.Errorf("整改期限格式应为 YYYY-MM-DD")
	}
	td, _ := time.ParseInLocation("2006-01-02", time.Now().Format("2006-01-02"), time.Local)
	if d.Before(td) {
		return dto.CreateRectificationRequest{}, fmt.Errorf("整改期限不能早于今天")
	}
	var itemPtr *int64
	if s := strings.TrimSpace(itemID); s != "" {
		if id, err := strconv.ParseInt(s, 10, 64); err == nil && id > 0 {
			itemPtr = &id
		}
	}
	return dto.CreateRectificationRequest{
		InspectionID: inspectionID, ItemID: itemPtr, Title: title,
		Issue: issue, Requirement: requirement, DueDate: due,
	}, nil
}

// ---------- 表单与状态动作 ----------

// resetInspectForm 清空检查单表单（保留检查类型与检查日期）。
func (a *app) resetInspectForm() {
	a.ifTitle.Set("")
	a.ifNote.Set("")
	a.ifPhotos.Set([]string{})
	a.ifUploading.Set(false)
	for i := range a.ifResults {
		a.ifResults[i].Set("pass")
		a.ifRemarks[i].Set("")
	}
	if strings.TrimSpace(a.ifDate.Peek()) == "" {
		a.ifDate.Set(time.Now().Format("2006-01-02"))
	}
}

// resetRectForm 清空整改单表单（保留来源检查单选择）。
func (a *app) resetRectForm() {
	a.ifFailItem.Set("")
	a.ifRectTitle.Set("")
	a.ifRectIssue.Set("")
	a.ifRectReq.Set("")
	a.rfRectifyNote.Set("")
	a.rfRectifyPhoto.Set([]string{})
	a.rfUploading.Set(false)
	a.rfReviewNote.Set("")
	a.rfEscalateNote.Set("")
	if strings.TrimSpace(a.ifRectDue.Peek()) == "" {
		a.ifRectDue.Set(time.Now().AddDate(0, 0, 2).Format("2006-01-02"))
	}
}

// ensureRectDefaults 在用户列表加载后为整改责任人/复查人提供默认选择。
func (a *app) ensureRectDefaults(users []dto.User) {
	if a.ifRectAssignee.Peek() == "" {
		pick := ""
		for _, u := range users {
			if u.Role == "worker" {
				pick = strconv.FormatInt(u.ID, 10)
				break
			}
		}
		if pick == "" && len(users) > 0 {
			pick = strconv.FormatInt(users[0].ID, 10)
		}
		a.ifRectAssignee.Set(pick)
	}
	if a.ifRectReviewer.Peek() == "" {
		pick := ""
		for _, u := range users {
			if u.Role == "inspector" {
				pick = strconv.FormatInt(u.ID, 10)
				break
			}
		}
		if pick == "" && len(users) > 0 {
			pick = strconv.FormatInt(users[0].ID, 10)
		}
		a.ifRectReviewer.Set(pick)
	}
}

func (a *app) userIDsByRole(roles ...string) []string {
	us := a.users.Peek()
	out := make([]string, 0, len(us))
	for _, u := range us {
		if slices.Contains(roles, u.Role) {
			out = append(out, strconv.FormatInt(u.ID, 10))
		}
	}
	return out
}

// startRectForItem 将指定检查单的异常检查项载入整改单表单。
func (a *app) startRectForItem(ins dto.InspectionDTO, item dto.InspectionItemDTO) {
	a.ifSelIns.Set(ins.ID)
	a.ifFailItem.Set(strconv.FormatInt(item.ID, 10))
	a.ifRectTitle.Set(item.Name + "整改")
	a.ifRectIssue.Set(item.Remark)
	a.ifRectReq.Set("")
	a.ifRectDue.Set(time.Now().AddDate(0, 0, 2).Format("2006-01-02"))
	if ins.TargetUserID != nil {
		a.ifRectAssignee.Set(strconv.FormatInt(*ins.TargetUserID, 10))
	}
	a.ifRectReviewer.Set(strconv.FormatInt(ins.InspectorID, 10))
	a.ensureRectDefaults(a.users.Peek())
	a.setNotice(fmt.Sprintf("已载入异常检查项「%s」，请确认责任人与期限后下发整改单", item.Name), false)
}

// startRectForInspection 针对整张检查单下发整改（不关联具体检查项）。
func (a *app) startRectForInspection(ins dto.InspectionDTO) {
	a.ifSelIns.Set(ins.ID)
	a.ifFailItem.Set("")
	a.ifRectTitle.Set("")
	a.ifRectIssue.Set("")
	a.ifRectReq.Set("")
	a.ifRectDue.Set(time.Now().AddDate(0, 0, 2).Format("2006-01-02"))
	if ins.TargetUserID != nil {
		a.ifRectAssignee.Set(strconv.FormatInt(*ins.TargetUserID, 10))
	}
	a.ifRectReviewer.Set(strconv.FormatInt(ins.InspectorID, 10))
	a.ensureRectDefaults(a.users.Peek())
	a.setNotice(fmt.Sprintf("已选择检查单 #%d，可对整单下发整改单", ins.ID), false)
}

// uploadImagePaths 逐张压缩并上传本地图片，返回已上传地址与首个错误（单张失败不影响其余）。
func uploadImagePaths(cl apiClient, paths []string) ([]string, error) {
	urls := make([]string, 0, len(paths))
	var firstErr error
	for _, p := range paths {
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
	return urls, firstErr
}

func mergePhotoURLs(existing, added []string) []string {
	out := append([]string{}, existing...)
	for _, u := range added {
		if !slices.Contains(out, u) && len(out) < maxInspectPhotos {
			out = append(out, u)
		}
	}
	return out
}

func (a *app) uploadPhotosAsync(paths []string, perm string, existing []string, uploading *ui.Signal[bool], apply func([]string)) {
	if !a.can(perm) {
		a.setNotice("当前角色无上传照片权限", true)
		return
	}
	valid := filterImagePaths(paths)
	if len(valid) == 0 {
		a.setNotice("仅支持 JPG / PNG / WebP / GIF 图片", true)
		return
	}
	if len(valid)+len(existing) > maxInspectPhotos {
		a.setNotice("最多上传 9 张照片", true)
		return
	}
	if a.offline || a.client.token == "" {
		a.setNotice("离线模式：未上传图片", true)
		return
	}
	if uploading.Peek() {
		return
	}
	uploading.Set(true)
	c := ui.Current()
	cl := a.client
	go func() {
		urls, firstErr := uploadImagePaths(cl, valid)
		c.Post(func() {
			uploading.Set(false)
			if len(urls) > 0 {
				apply(urls)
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

func (a *app) pickInspectPhotos() {
	if a.ifUploading.Peek() || a.busy.Peek() {
		return
	}
	c := ui.Current()
	go func() {
		paths, err := pickPhotoFiles()
		if err != nil || len(paths) == 0 {
			return
		}
		c.Post(func() { a.importInspectPhotos(paths) })
	}()
}

func (a *app) importInspectPhotos(paths []string) {
	a.uploadPhotosAsync(paths, "inspect:manage", a.ifPhotos.Peek(), a.ifUploading, func(urls []string) {
		a.ifPhotos.Set(mergePhotoURLs(a.ifPhotos.Peek(), urls))
	})
}

func (a *app) removeInspectPhoto(url string) {
	cur := a.ifPhotos.Peek()
	out := make([]string, 0, len(cur))
	for _, u := range cur {
		if u != url {
			out = append(out, u)
		}
	}
	a.ifPhotos.Set(out)
}

func (a *app) pickRectifyPhotos() {
	if a.rfUploading.Peek() || a.busy.Peek() {
		return
	}
	c := ui.Current()
	go func() {
		paths, err := pickPhotoFiles()
		if err != nil || len(paths) == 0 {
			return
		}
		c.Post(func() { a.importRectifyPhotos(paths) })
	}()
}

func (a *app) importRectifyPhotos(paths []string) {
	a.uploadPhotosAsync(paths, "rect:rectify", a.rfRectifyPhoto.Peek(), a.rfUploading, func(urls []string) {
		a.rfRectifyPhoto.Set(mergePhotoURLs(a.rfRectifyPhoto.Peek(), urls))
	})
}

func (a *app) removeRectifyPhoto(url string) {
	cur := a.rfRectifyPhoto.Peek()
	out := make([]string, 0, len(cur))
	for _, u := range cur {
		if u != url {
			out = append(out, u)
		}
	}
	a.rfRectifyPhoto.Set(out)
}

// submitInspection 校验检查单表单并调用创建接口（带 Idempotency-Key）。
func (a *app) submitInspection() {
	if a.busy.Peek() {
		return
	}
	if a.ifUploading.Peek() {
		a.setNotice("照片正在上传，请稍候", true)
		return
	}
	checkType := a.ifType.Peek()
	names := checkItemNames(checkType)
	items := make([]inspectItemInput, len(names))
	for i, n := range names {
		items[i] = inspectItemInput{Name: n, Result: a.ifResults[i].Peek(), Remark: a.ifRemarks[i].Peek()}
	}
	req, err := parseInspectForm(checkType, a.ifDate.Peek(), a.ifTitle.Peek(), a.ifNote.Peek(), a.ifPhotos.Peek(), items)
	if err != nil {
		a.setNotice(err.Error(), true)
		return
	}
	if v := strings.TrimSpace(a.ifPlot.Peek()); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			req.PlotID = &id
		}
	}
	if v := strings.TrimSpace(a.ifTask.Peek()); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			req.TaskID = &id
		}
	}
	if v := strings.TrimSpace(a.ifTarget.Peek()); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			req.TargetUserID = &id
		}
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	go func() {
		ins, err := cl.CreateInspection(req, fmt.Sprintf("inspect-%d-%d", time.Now().UnixNano(), len(req.Items)))
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("保存检查单失败："+err.Error(), true)
				return
			}
			a.ifSelIns.Set(ins.ID)
			if ins.FailCount > 0 {
				a.setNotice(fmt.Sprintf("检查单已保存：#%d 发现异常 %d 项，请在详情中对异常项下发整改单", ins.ID, ins.FailCount), false)
			} else {
				a.setNotice(fmt.Sprintf("检查单已保存：#%d 全部合格，自动闭环", ins.ID), false)
			}
			a.resetInspectForm()
			a.reloadAsync()
		})
	}()
}

// submitRectification 校验整改单表单并调用下发接口（带 Idempotency-Key）。
func (a *app) submitRectification() {
	if a.busy.Peek() {
		return
	}
	req, err := parseRectForm(a.ifSelIns.Peek(), a.ifFailItem.Peek(), a.ifRectTitle.Peek(),
		a.ifRectIssue.Peek(), a.ifRectReq.Peek(), a.ifRectDue.Peek())
	if err != nil {
		a.setNotice(err.Error(), true)
		return
	}
	assigneeID, _ := strconv.ParseInt(strings.TrimSpace(a.ifRectAssignee.Peek()), 10, 64)
	if assigneeID <= 0 {
		a.setNotice("请选择整改责任人", true)
		return
	}
	req.AssigneeID = assigneeID
	if v := strings.TrimSpace(a.ifRectReviewer.Peek()); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			req.ReviewerID = &id
		}
	}
	for _, ins := range a.inspections.Peek() {
		if ins.ID == req.InspectionID {
			req.Photos = append([]string{}, ins.Photos...)
			break
		}
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	go func() {
		rec, err := cl.CreateRectification(req, fmt.Sprintf("rect-%d-%d", req.InspectionID, time.Now().UnixNano()))
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("下发整改单失败："+err.Error(), true)
				return
			}
			a.rfSelRect.Set(rec.ID)
			a.setNotice(fmt.Sprintf("整改单已下发：#%d %s → %s（期限 %s）", rec.ID, rec.Title, rec.AssigneeName, rec.DueDate), false)
			a.resetRectForm()
			a.reloadAsync()
		})
	}()
}

// rectifySelected 提交选中整改单的整改（待整改 → 待复查）。
func (a *app) rectifySelected(id int64) {
	if a.busy.Peek() {
		return
	}
	if a.rfUploading.Peek() {
		a.setNotice("整改照片正在上传，请稍候", true)
		return
	}
	note := strings.TrimSpace(a.rfRectifyNote.Peek())
	if note == "" {
		a.setNotice("请填写整改说明", true)
		return
	}
	if len([]rune(note)) > 500 {
		a.setNotice("整改说明不能超过 500 字", true)
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	req := dto.RectifyRequest{RectifyNote: note, RectifyPhotos: append([]string{}, a.rfRectifyPhoto.Peek()...)}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	go func() {
		rec, err := cl.Rectify(id, req)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("提交整改失败："+err.Error(), true)
				return
			}
			a.setNotice(fmt.Sprintf("整改单 #%d 已提交，待 %s 复查", rec.ID, rec.ReviewerName), false)
			a.rfRectifyNote.Set("")
			a.rfRectifyPhoto.Set([]string{})
			a.reloadAsync()
		})
	}()
}

// reviewSelected 复查选中整改单：通过即销项，不通过退回整改（须填写原因）。
func (a *app) reviewSelected(id int64, approved bool) {
	if a.busy.Peek() {
		return
	}
	note := strings.TrimSpace(a.rfReviewNote.Peek())
	if !approved && note == "" {
		a.setNotice("复查不通过须填写退回原因", true)
		return
	}
	if len([]rune(note)) > 500 {
		a.setNotice("复查意见不能超过 500 字", true)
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
		rec, err := cl.ReviewRectification(id, dto.ReviewRequest{Approved: approved, ReviewNote: note})
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("复查整改单失败："+err.Error(), true)
				return
			}
			if approved {
				a.setNotice(fmt.Sprintf("整改单 #%d 已复查销项", rec.ID), false)
			} else {
				a.setNotice(fmt.Sprintf("整改单 #%d 已退回整改", rec.ID), false)
			}
			a.rfReviewNote.Set("")
			a.reloadAsync()
		})
	}()
}

// escalateSelected 升级督办选中整改单。
func (a *app) escalateSelected(id int64) {
	if a.busy.Peek() {
		return
	}
	note := strings.TrimSpace(a.rfEscalateNote.Peek())
	if note == "" {
		a.setNotice("请填写升级督办说明", true)
		return
	}
	if len([]rune(note)) > 300 {
		a.setNotice("升级说明不能超过 300 字", true)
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
		rec, err := cl.EscalateRectification(id, dto.EscalateRequest{Note: note})
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("升级督办失败："+err.Error(), true)
				return
			}
			a.setNotice(fmt.Sprintf("整改单 #%d 已升级督办", rec.ID), false)
			a.rfEscalateNote.Set("")
			a.reloadAsync()
		})
	}()
}

// deleteRectification 删除选中整改单（已销项/已升级由服务端拒绝）。
func (a *app) deleteRectification(id int64) {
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
		err := cl.DeleteRectification(id)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("删除整改单失败："+err.Error(), true)
				return
			}
			a.setNotice(fmt.Sprintf("整改单 #%d 已删除", id), false)
			if a.rfSelRect.Peek() == id {
				a.rfSelRect.Set(0)
			}
			a.reloadAsync()
		})
	}()
}

// deleteInspection 删除选中检查单（存在未销项整改单时由服务端拒绝）。
func (a *app) deleteInspection(id int64) {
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
		err := cl.DeleteInspection(id)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("删除检查单失败："+err.Error(), true)
				return
			}
			a.setNotice(fmt.Sprintf("检查单 #%d 已删除", id), false)
			if a.ifSelIns.Peek() == id {
				a.ifSelIns.Set(0)
			}
			a.reloadAsync()
		})
	}()
}

// ---------- 视图 ----------

func (a *app) photoStrip(urls []string, thumb int) {
	if len(urls) == 0 {
		return
	}
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		for _, raw := range urls {
			u := raw
			netimage.Image(a.photoURL(u), netimage.Options{MaxSide: 160}).Style(s.Width(float64(thumb)), s.Height(float64(thumb)), s.Radius(6))
		}
	})
}

func (a *app) inspectPage() {
	if !a.can("inspect:view") && !a.can("rect:view") {
		ui.Column().Style(pageColumn).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("检查整改").Style(textTitle)
				ui.Text("M4 检查与整改").Style(textMuted)
			})
			card().Children(func() {
				ui.Text("当前角色无检查整改权限").Style(textH2)
				ui.Text("检查整改模块面向检查员、生产主管、分区责任人与场长：可查看检查单与整改单，并按角色登记检查、下发整改、提交整改、复查销项或升级督办。").Style(textMuted)
			})
		})
		return
	}
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("检查整改").Style(textTitle)
				ui.Text(func() string {
					ins := a.inspections.Get()
					rects := a.rectifications.Get()
					openIns, pending, submitted, closed, overdue := 0, 0, 0, 0, 0
					for _, x := range ins {
						if x.Status == "open" {
							openIns++
						}
					}
					for _, r := range rects {
						switch r.Status {
						case "pending":
							pending++
						case "submitted":
							submitted++
						case "closed":
							closed++
						}
						if r.Overdue {
							overdue++
						}
					}
					return fmt.Sprintf("%s · 检查单 %d 张（待销项 %d）· 整改单 %d 张（待整改 %d / 待复查 %d / 已销项 %d / 逾期 %d）",
						a.week.Get(), len(ins), openIns, len(rects), pending, submitted, closed, overdue)
				}).Style(textMuted)
			})

			a.inspectCreateCard()
			a.inspectListRow()
			a.rectFormCard()
			a.rectListCard()
		})
	})
}

func (a *app) inspectCreateCard() {
	ui.Show(func() bool { return a.can("inspect:manage") }, func() {
		card().Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text("新建检查单").Style(textH2)
				ui.Text(func() string {
					return fmt.Sprintf("当前：%s（预设 5 个检查项，异常项须填写问题说明）", checkTypeLabel(a.ifType.Get()))
				}).Style(textMuted)
			})
			ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
				field("类型", func() {
					ui.SelectNamed(a.ifType, func() []string { return []string{"daily", "weekly"} }, checkTypeLabel).Label("检查类型").Style(s.Width(90))
				})
				field("检查日期 *", func() {
					ui.TextInput(a.ifDate).Placeholder("YYYY-MM-DD").Label("检查日期").Style(s.Width(125))
				})
				field("检查主题 *", func() {
					ui.TextInput(a.ifTitle).Placeholder("如：A1 叶菜区日常检查").Label("检查主题").Style(s.Width(s.Fill))
				}, s.Grow(1))
			})
			ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
				field("关联地块", func() {
					plotIDs := func() []string {
						rows := a.plots.Get()
						ids := make([]string, 0, len(rows)+1)
						ids = append(ids, "")
						for _, r := range rows {
							ids = append(ids, strconv.FormatInt(r.ID, 10))
						}
						return ids
					}
					ui.SelectNamed(a.ifPlot, plotIDs, func(v string) string {
						if v == "" {
							return "不关联地块"
						}
						for _, r := range a.plots.Peek() {
							if strconv.FormatInt(r.ID, 10) == v {
								return r.Name
							}
						}
						return "地块 #" + v
					}).Label("关联地块").Style(s.Width(140))
				})
				field("关联任务", func() {
					taskIDs := func() []string {
						rows := a.tasks.Get()
						ids := make([]string, 0, len(rows)+1)
						ids = append(ids, "")
						for _, r := range rows {
							ids = append(ids, strconv.FormatInt(r.ID, 10))
						}
						return ids
					}
					ui.SelectNamed(a.ifTask, taskIDs, func(v string) string {
						if v == "" {
							return "不关联任务"
						}
						for _, r := range a.tasks.Peek() {
							if strconv.FormatInt(r.ID, 10) == v {
								return fmt.Sprintf("#%d %s", r.ID, r.Title)
							}
						}
						return "任务 #" + v
					}).Label("关联任务").Style(s.Width(200))
				})
				field("被检查人", func() {
					userIDs := func() []string {
						us := a.users.Get()
						ids := make([]string, 0, len(us)+1)
						ids = append(ids, "")
						for _, u := range us {
							ids = append(ids, strconv.FormatInt(u.ID, 10))
						}
						return ids
					}
					ui.SelectNamed(a.ifTarget, userIDs, func(v string) string {
						if v == "" {
							return "不指定"
						}
						return a.userOptionName(v)
					}).Label("被检查人").Style(s.Width(140))
				})
				field("检查说明", func() {
					ui.TextInput(a.ifNote).Placeholder("整体情况说明（可选）").Label("检查说明").Style(s.Width(s.Fill))
				}, s.Grow(1))
			})

			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text("检查项（预设 5 项）").Style(textMuted)
				for i := 0; i < 5; i++ {
					idx := i
					ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
						field(fmt.Sprintf("%d. 检查项", idx+1), func() {
							ui.Text(func() string {
								names := checkItemNames(a.ifType.Get())
								if idx < len(names) {
									return names[idx]
								}
								return ""
							}).Style(s.FontSize(13), s.FontWeight(s.Bold))
						}, s.Width(170))
						field("结果", func() {
							ui.SelectNamed(a.ifResults[idx], func() []string { return []string{"pass", "fail", "na"} }, inspectItemResultLabel).
								Label(fmt.Sprintf("检查项 %d 结果", idx+1)).Style(s.Width(92))
						})
						field("说明（异常必填）", func() {
							ui.TextInput(a.ifRemarks[idx]).Placeholder("如：发现蚜虫，部分叶片发黄").Label(fmt.Sprintf("检查项 %d 说明", idx+1)).Style(s.Width(s.Fill))
						}, s.Grow(1))
					})
				}
			})

			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text("现场问题照片").Style(textMuted)
					ui.Button("选择照片").Disabled(func() bool { return a.ifUploading.Get() }).OnClick(a.pickInspectPhotos)
					ui.Show(func() bool { return a.ifUploading.Get() }, func() {
						ui.Text("上传中…").Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
					})
					ui.Text(func() string { return fmt.Sprintf("已选 %d/9 张", len(a.ifPhotos.Get())) }).Style(textMuted)
				})
				ui.Dynamic(func() {
					photos := a.ifPhotos.Get()
					if len(photos) == 0 {
						return
					}
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						for _, raw := range photos {
							u := raw
							ui.Column().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
								netimage.Image(a.photoURL(u), netimage.Options{MaxSide: 160}).Style(s.Width(64), s.Height(64), s.Radius(6))
								ui.Button("移除").OnClick(func() { a.removeInspectPhoto(u) })
							})
						}
					})
				})
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(42), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					s.Radius(8), s.Align(s.Center), s.Justify(s.Center))).OnFileDrop(a.importInspectPhotos).Children(func() {
					ui.Text("将问题照片拖拽到此处上传（JPG / PNG / WebP / GIF，客户端自动压缩至 500KB 内）").Style(textMuted)
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.PrimaryButton("保存检查单").Disabled(func() bool { return a.busy.Get() || a.ifUploading.Get() }).OnClick(a.submitInspection)
					ui.Text("存在异常项时检查单为「待销项」，需对异常项下发整改单并复查销项；全部合格自动闭环。").Style(textMuted)
				})
			})
		})
	}, func() {
		card().Children(func() {
			ui.Text("新建检查单").Style(textH2)
			ui.Text("当前角色无检查登记权限，仅可查看本人相关检查单并处理指派给自己的整改单。").Style(textMuted)
		})
	})
}

func (a *app) inspectListRow() {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(288), s.Gap(12), s.Align(s.Start))).Children(func() {
		card(s.Of(s.Grow(1), s.Height(288), s.MinWidth(0))).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("检查单（%d）", len(a.inspections.Get())) }).Style(textH2)
			ui.Table(a.inspections, func(x dto.InspectionDTO) int64 { return x.ID }, []ui.TableColumn{
				{Title: "ID", Width: 36, Align: s.End},
				{Title: "日期", Width: 86},
				{Title: "类型", Width: 44},
				{Title: "主题", MinWidth: 130},
				{Title: "地块", Width: 90},
				{Title: "检查人", Width: 58},
				{Title: "状态", Width: 58},
				{Title: "异常", Width: 40, Align: s.End},
				{Title: "整改", Width: 62, Align: s.End},
				{Title: "照片", Width: 40, Align: s.End},
			}, func(x dto.InspectionDTO, col int) {
				switch col {
				case 0:
					ui.Text(strconv.FormatInt(x.ID, 10))
				case 1:
					ui.Text(x.CheckDate)
				case 2:
					ui.Text(checkTypeLabel(x.CheckType))
				case 3:
					ui.Text(x.Title)
				case 4:
					if x.PlotName == "" {
						ui.Text("—").Style(textMuted)
					} else {
						ui.Text(x.PlotName)
					}
				case 5:
					ui.Text(x.InspectorName)
				case 6:
					ui.Text(inspectStatusLabel(x.Status)).Style(s.FontWeight(s.Bold), s.TextColor(inspectStatusColor(x.Status)))
				case 7:
					if x.FailCount > 0 {
						ui.Text(strconv.Itoa(x.FailCount)).Style(s.TextColor(s.Palette.Danger), s.FontWeight(s.Bold))
					} else {
						ui.Text("0").Style(textMuted)
					}
				case 8:
					if x.RectTotal > 0 {
						ui.Text(fmt.Sprintf("%d/%d", x.RectClosed, x.RectTotal))
					} else {
						ui.Text("—").Style(textMuted)
					}
				case 9:
					ui.Text(strconv.Itoa(len(x.Photos)))
				}
			}).Select(a.ifSelIns).Label("检查单列表").Style(s.Of(s.Grow(1), s.MinHeight(0)))
			ui.Text("单击检查单查看检查项与现场照片；异常项可在右侧下发整改单。").Style(textMuted)
		})

		card(s.Of(s.Width(340), s.Height(288))).Children(func() {
			ui.Text("检查单详情").Style(textH2)
			ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
				ui.Dynamic(a.inspectDetailPanel)
			})
		})
	})
}

func (a *app) inspectDetailPanel() {
	id := a.ifSelIns.Get()
	list := a.inspections.Get()
	var ins *dto.InspectionDTO
	for i := range list {
		if list[i].ID == id {
			ins = &list[i]
			break
		}
	}
	if ins == nil {
		ui.Text("请先在左侧单击选择一个检查单，再查看检查项、现场照片与整改状态。").Style(textMuted)
		return
	}
	x := *ins
	ui.Text(x.Title).Style(s.FontSize(15), s.FontWeight(s.Bold))
	ui.Text(fmt.Sprintf("%s · %s · 检查人 %s", checkTypeLabel(x.CheckType), x.CheckDate, x.InspectorName)).Style(textSmall)
	ref := ""
	if x.PlotName != "" {
		ref = "地块 " + x.PlotName
	}
	if x.TaskTitle != "" {
		if ref != "" {
			ref += " · "
		}
		ref += "任务 " + x.TaskTitle
	}
	if x.TargetUserName != "" {
		if ref != "" {
			ref += " · "
		}
		ref += "被检查人 " + x.TargetUserName
	}
	if ref != "" {
		ui.Text(ref).Style(textMuted)
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text("状态："+inspectStatusLabel(x.Status)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(inspectStatusColor(x.Status)))
		if x.FailCount > 0 {
			ui.Text(fmt.Sprintf("异常 %d 项", x.FailCount)).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.FontWeight(s.Bold))
		}
		if x.RectTotal > 0 {
			ui.Text(fmt.Sprintf("整改 %d/%d 已销项", x.RectClosed, x.RectTotal)).Style(textMuted)
		}
	})
	if x.Note != "" {
		ui.Text("说明：" + x.Note).Style(textMuted)
	}
	if len(x.Photos) > 0 {
		ui.Text(fmt.Sprintf("现场照片（%d）", len(x.Photos))).Style(textMuted)
		a.photoStrip(x.Photos, 56)
	}
	ui.Text(fmt.Sprintf("检查项（%d）", len(x.Items))).Style(s.FontSize(13), s.FontWeight(s.Bold))
	for _, raw := range x.Items {
		item := raw
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text("●").Style(s.FontSize(10), s.TextColor(inspectItemResultColor(item.Result)))
			ui.Text(item.Name).Style(s.FontSize(13), s.FontWeight(s.Bold))
			ui.Text(inspectItemResultLabel(item.Result)).Style(s.FontSize(12), s.TextColor(inspectItemResultColor(item.Result)))
			if item.Remark != "" {
				ui.Text(item.Remark).Style(textMuted)
			}
		})
		if item.Result == "fail" {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				if item.RectificationID != nil {
					ui.Text(fmt.Sprintf("→ 整改单 #%d · %s", *item.RectificationID, rectStatusLabel(item.RectificationStatus))).
						Style(s.FontSize(12), s.TextColor(rectStatusColor(item.RectificationStatus)))
				} else if a.can("rect:manage") {
					ui.Button("下发整改").OnClick(func() { a.startRectForItem(x, item) })
				} else {
					ui.Text("待下发整改单").Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
				}
			})
		}
	}
	if a.can("inspect:manage") {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			if x.FailCount > 0 {
				ui.Button("整单下发整改").OnClick(func() { a.startRectForInspection(x) })
			}
			ui.Button("删除检查单").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.deleteInspection(x.ID) })
		})
	}
}

func (a *app) rectFormCard() {
	ui.Show(func() bool { return a.can("rect:manage") }, func() {
		card().Children(func() {
			ui.Text("下发整改单").Style(textH2)
			ui.Dynamic(func() {
				id := a.ifSelIns.Get()
				list := a.inspections.Get()
				var ins *dto.InspectionDTO
				for i := range list {
					if list[i].ID == id {
						ins = &list[i]
						break
					}
				}
				if ins == nil {
					ui.Text("请先在上方检查单列表选择检查单，再点击异常项的「下发整改」或「整单下发整改」。").Style(textMuted)
					return
				}
				itemName := ""
				if fid := a.ifFailItem.Get(); fid != "" {
					for _, it := range ins.Items {
						if strconv.FormatInt(it.ID, 10) == fid {
							itemName = it.Name
							break
						}
					}
				}
				ctxText := fmt.Sprintf("来源检查单：#%d %s（%s · %s）", ins.ID, ins.Title, checkTypeLabel(ins.CheckType), ins.CheckDate)
				if itemName != "" {
					ctxText += " · 异常检查项：" + itemName
				} else {
					ctxText += " · 整单整改（未关联具体检查项）"
				}
				ui.Text(ctxText).Style(s.FontSize(13), s.FontWeight(s.Bold))
				ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
					field("整改事项 *", func() {
						ui.TextInput(a.ifRectTitle).Placeholder("如：A1 空心菜蚜虫防治").Label("整改事项").Style(s.Width(s.Fill))
					}, s.Grow(1))
					field("整改期限 *", func() {
						ui.TextInput(a.ifRectDue).Placeholder("YYYY-MM-DD").Label("整改期限").Style(s.Width(125))
					})
					field("整改责任人 *", func() {
						ui.SelectNamed(a.ifRectAssignee, func() []string { return a.userIDsByRole("boss", "supervisor", "worker") }, a.userOptionName).
							Label("整改责任人").Style(s.Width(150))
					})
					field("复查人 *", func() {
						ui.SelectNamed(a.ifRectReviewer, func() []string { return a.userIDsByRole("boss", "supervisor", "inspector") }, a.userOptionName).
							Label("复查人").Style(s.Width(150))
					})
				})
				ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
					field("问题描述", func() {
						ui.TextInput(a.ifRectIssue).Placeholder("异常检查项的问题说明，默认带入").Label("问题描述").Style(s.Width(s.Fill))
					}, s.Grow(1))
					field("整改要求", func() {
						ui.TextInput(a.ifRectReq).Placeholder("如：3 日内完成防治并复查虫口密度").Label("整改要求").Style(s.Width(s.Fill))
					}, s.Grow(1))
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.PrimaryButton("下发整改单").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitRectification)
					ui.Text(func() string {
						return fmt.Sprintf("现场问题照片将随整改单带入（%d 张）；下发后责任人提交整改，复查通过即销项。", len(ins.Photos))
					}).Style(textMuted)
				})
			})
		})
	})
}

func (a *app) rectListCard() {
	card().Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("整改单（%d）", len(a.rectifications.Get())) }).Style(textH2)
			ui.Text(func() string {
				rects := a.rectifications.Get()
				pending, submitted, closed, overdue, escalated := 0, 0, 0, 0, 0
				for _, r := range rects {
					switch r.Status {
					case "pending":
						pending++
					case "submitted":
						submitted++
					case "closed":
						closed++
					}
					if r.Overdue {
						overdue++
					}
					if r.Escalated {
						escalated++
					}
				}
				return fmt.Sprintf("待整改 %d · 待复查 %d · 已销项 %d · 逾期 %d · 已升级 %d", pending, submitted, closed, overdue, escalated)
			}).Style(textMuted)
		})
		ui.Table(a.rectifications, func(r dto.RectificationDTO) int64 { return r.ID }, []ui.TableColumn{
			{Title: "ID", Width: 40, Align: s.End},
			{Title: "整改事项", MinWidth: 190},
			{Title: "来源检查单", MinWidth: 150},
			{Title: "责任人", Width: 64},
			{Title: "期限", Width: 86},
			{Title: "状态", Width: 58},
			{Title: "逾期", Width: 46},
			{Title: "升级", Width: 56},
			{Title: "复查人", Width: 64},
		}, func(r dto.RectificationDTO, col int) {
			switch col {
			case 0:
				ui.Text(strconv.FormatInt(r.ID, 10))
			case 1:
				ui.Text(r.Title)
			case 2:
				ui.Text(r.InspectionTitle).Style(textMuted)
			case 3:
				ui.Text(r.AssigneeName)
			case 4:
				ui.Text(r.DueDate)
			case 5:
				ui.Text(rectStatusLabel(r.Status)).Style(s.FontWeight(s.Bold), s.TextColor(rectStatusColor(r.Status)))
			case 6:
				if r.Overdue {
					ui.Text("逾期").Style(s.TextColor(s.Palette.Danger), s.FontWeight(s.Bold))
				} else {
					ui.Text("—").Style(textMuted)
				}
			case 7:
				if r.Escalated {
					ui.Text("已升级").Style(s.TextColor(s.Palette.Warning), s.FontWeight(s.Bold))
				} else {
					ui.Text("—").Style(textMuted)
				}
			case 8:
				ui.Text(r.ReviewerName)
			}
		}).Select(a.rfSelRect).Label("整改单列表").Style(s.Height(170))
		ui.Dynamic(a.rectActionPanel)
	})
}

func (a *app) rectActionPanel() {
	sel := a.rfSelRect.Get()
	list := a.rectifications.Get()
	var rec *dto.RectificationDTO
	for i := range list {
		if list[i].ID == sel {
			rec = &list[i]
			break
		}
	}
	if rec == nil {
		ui.Text("单击整改单行可选中；按状态与角色显示提交整改、复查销项/退回与升级督办操作。").Style(textMuted)
		return
	}
	r := *rec
	ui.Text(fmt.Sprintf("选中整改单 #%d · %s · %s · 责任人 %s · 期限 %s · 复查人 %s",
		r.ID, r.Title, rectStatusLabel(r.Status), r.AssigneeName, r.DueDate, r.ReviewerName)).Style(s.FontSize(13), s.FontWeight(s.Bold))
	if r.Overdue {
		ui.Text("已逾期未销项，看板将计入逾期预警；可升级督办。").Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.FontWeight(s.Bold))
	}
	if r.Escalated {
		ui.Text(fmt.Sprintf("已升级督办（%s）：%s", r.EscalatedByName, r.EscalateNote)).Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
	}
	if r.Issue != "" {
		ui.Text("问题：" + r.Issue).Style(textMuted)
	}
	if r.Requirement != "" {
		ui.Text("要求：" + r.Requirement).Style(textMuted)
	}
	if len(r.Photos) > 0 {
		ui.Text(fmt.Sprintf("现场照片（%d）", len(r.Photos))).Style(textMuted)
		a.photoStrip(r.Photos, 52)
	}
	if r.Status != "pending" && r.RectifyNote != "" {
		ui.Text(fmt.Sprintf("整改说明（%s）：%s", r.RectifiedByName, r.RectifyNote)).Style(textSmall)
	}
	if len(r.RectifyPhotos) > 0 {
		ui.Text(fmt.Sprintf("整改后照片（%d）", len(r.RectifyPhotos))).Style(textMuted)
		a.photoStrip(r.RectifyPhotos, 52)
	}
	if r.Status == "pending" && r.ReviewNote != "" {
		ui.Text("上次复查退回："+r.ReviewNote).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
	}
	if r.Status == "closed" && r.ReviewNote != "" {
		ui.Text("复查意见：" + r.ReviewNote).Style(textSmall)
	}

	if r.Status == "pending" {
		canRectify := a.can("rect:rectify") && (r.AssigneeID == a.userID.Get() || a.can("rect:manage"))
		if canRectify {
			ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
				field("整改说明 *", func() {
					ui.TextInput(a.rfRectifyNote).Placeholder("如：已完成生物药剂防治并复查虫口密度").Label("整改说明").Style(s.Width(s.Fill))
				}, s.Grow(1))
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Button("选择整改照片").Disabled(func() bool { return a.rfUploading.Get() }).OnClick(a.pickRectifyPhotos)
						ui.Show(func() bool { return a.rfUploading.Get() }, func() {
							ui.Text("上传中…").Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
						})
						ui.Text(func() string { return fmt.Sprintf("已选 %d/9 张", len(a.rfRectifyPhoto.Get())) }).Style(textMuted)
					})
					ui.Dynamic(func() {
						photos := a.rfRectifyPhoto.Get()
						if len(photos) == 0 {
							return
						}
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							for _, raw := range photos {
								u := raw
								ui.Column().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
									netimage.Image(a.photoURL(u), netimage.Options{MaxSide: 120}).Style(s.Width(48), s.Height(48), s.Radius(6))
									ui.Button("移除").OnClick(func() { a.removeRectifyPhoto(u) })
								})
							}
						})
					})
				})
				ui.PrimaryButton("提交整改").Disabled(func() bool { return a.busy.Get() || a.rfUploading.Get() }).OnClick(func() { a.rectifySelected(r.ID) })
			})
		} else {
			ui.Text(fmt.Sprintf("待整改责任人 %s 提交整改（提交后进入待复查）。", r.AssigneeName)).Style(textMuted)
		}
	}
	if r.Status == "submitted" {
		canReview := a.can("rect:review") && (r.ReviewerID == a.userID.Get() || a.can("rect:manage"))
		if canReview {
			ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
				field("复查意见", func() {
					ui.TextInput(a.rfReviewNote).Placeholder("通过选填；退回须填写原因").Label("复查意见").Style(s.Width(s.Fill))
				}, s.Grow(1))
				ui.PrimaryButton("复查通过（销项）").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.reviewSelected(r.ID, true) })
				ui.Button("退回整改").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.reviewSelected(r.ID, false) })
			})
			ui.Text("复查不通过须填写原因，整改单退回待整改；通过即销项并按「复查日期 ≤ 期限」计入按期销项率。").Style(textMuted)
		} else {
			ui.Text(fmt.Sprintf("整改已提交，待复查人 %s 复查销项。", r.ReviewerName)).Style(textMuted)
		}
	}
	if r.Status != "closed" {
		ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
			if a.can("rect:escalate") {
				field("升级说明 *", func() {
					ui.TextInput(a.rfEscalateNote).Placeholder("如：逾期未整改，升级督办").Label("升级说明").Style(s.Width(s.Fill))
				}, s.Grow(1))
				ui.Button("升级督办").Disabled(func() bool { return a.busy.Get() || r.Escalated }).OnClick(func() { a.escalateSelected(r.ID) })
			}
			if a.can("rect:manage") {
				ui.Button("删除整改单").Disabled(func() bool { return a.busy.Get() || r.Escalated }).OnClick(func() { a.deleteRectification(r.ID) })
			}
		})
		if a.can("rect:escalate") {
			ui.Text("升级督办用于逾期或重大异常：标记升级并推送实时事件；已升级或已销项的整改单不可删除。").Style(textMuted)
		}
	}
}
