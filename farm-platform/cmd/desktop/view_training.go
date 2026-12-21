package main

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"farm-platform/pkg/dto"
)

// ===== M9 知识与培训 =====

func sopStatusText(status string) string {
	if status == "published" {
		return "已发布"
	}
	return "草稿"
}

func attendanceStatusText(status string) string {
	if status == "absent" {
		return "缺席"
	}
	return "出席"
}

func (a *app) trainingPage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("知识与培训").Style(textTitle)
				ui.Text("制度/SOP、培训签到与考试留痕；不替代现场沟通").Style(textMuted)
			})

			// 汇总 KPI
			card(s.Grow(1)).Children(func() {
				ui.Text("培训汇总").Style(textH2)
				ui.Row().Style(s.Gap(24), s.Align(s.Center)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("制度/SOP").Style(textMuted)
						ui.Text(func() string {
							if st := a.trainStats.Get(); st != nil {
								return fmt.Sprintf("%d（已发布 %d）", st.SOPCount, st.PublishedSOP)
							}
							return "—"
						}).Style(textKPI)
					})
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("培训场次").Style(textMuted)
						ui.Text(func() string {
							if st := a.trainStats.Get(); st != nil {
								return strconv.Itoa(st.SessionCount)
							}
							return "—"
						}).Style(textKPI)
					})
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("参训人次").Style(textMuted)
						ui.Text(func() string {
							if st := a.trainStats.Get(); st != nil {
								return strconv.Itoa(st.Attendees)
							}
							return "—"
						}).Style(textKPI)
					})
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("出勤率").Style(textMuted)
						ui.Text(func() string {
							if st := a.trainStats.Get(); st != nil && st.PresentRate != nil {
								return pctText(*st.PresentRate)
							}
							return "—"
						}).Style(textKPI)
					})
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("成绩通过率").Style(textMuted)
						ui.Text(func() string {
							if st := a.trainStats.Get(); st != nil && st.PassRate != nil {
								return pctText(*st.PassRate)
							}
							return "—"
						}).Style(textKPI)
					})
				})
			})

			ui.Show(func() bool { return a.can("training:manage") }, func() {
				card(s.Grow(1)).Children(func() {
					ui.Text("新建制度/SOP").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.tsCode).Placeholder("如 SOP-003").Label("文档编码").Style(s.Width(150))
						ui.TextInput(a.tsTitle).Placeholder("如 加工间卫生规范").Label("标题").Style(s.Grow(1))
						ui.TextInput(a.tsCategory).Placeholder("如 加工卫生").Label("分类").Style(s.Width(130))
						ui.PrimaryButton("新建").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitSOPDocument)
					})
					ui.TextInput(a.tsContent).Placeholder("制度/SOP 正文（可留空后续补充）").Label("内容").Style(s.Width(s.Fill))
					ui.Text("新建培训场次").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.trTitle).Placeholder("如 采收规范培训").Label("主题").Style(s.Grow(1))
						ui.SelectNamed(a.trSOP, a.sopIDs, a.sopOptionName).Label("关联SOP").Style(s.Width(170))
						ui.TextInput(a.trDate).Placeholder("YYYY-MM-DD").Label("日期").Style(s.Width(130))
						ui.TextInput(a.trPass).Placeholder("60").Label("及格分").Style(s.Width(80))
						ui.PrimaryButton("新建场次").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitTrainingSession)
					})
				})
			})

			card(s.Grow(1), s.MinHeight(180)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("制度/SOP 库").Style(textH2)
					ui.Text("发布后可用于培训场次关联").Style(textMuted)
				})
				ui.Table(a.sopDocs, func(r dto.SOPDocumentDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "编码"}, {Title: "标题"}, {Title: "分类"}, {Title: "版本"}, {Title: "状态"}, {Title: "生效日"}, {Title: "操作"}},
					func(r dto.SOPDocumentDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.DocCode)
						case 1:
							ui.Text(r.Title)
						case 2:
							ui.Text(r.Category)
						case 3:
							ui.Text(r.DocVersion)
						case 4:
							ui.Text(sopStatusText(r.Status))
						case 5:
							if r.EffectiveOn != nil {
								ui.Text(r.EffectiveOn.Format("2006-01-02"))
							} else {
								ui.Text("—")
							}
						case 6:
							ui.Show(func() bool { return a.can("training:manage") && r.Status == "draft" }, func() {
								ui.Button("发布").OnClick(func() { a.publishSOP(r.ID) })
							})
						}
					}).Style(s.Height(200))
			})

			card(s.Grow(1), s.MinHeight(180)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("培训场次").Style(textH2)
					ui.Text("出勤与成绩由签到记录自动汇总").Style(textMuted)
				})
				ui.Table(a.trainSessions, func(r dto.TrainingSessionDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "主题"}, {Title: "关联SOP"}, {Title: "培训人"}, {Title: "日期"}, {Title: "签到"}, {Title: "出席"}, {Title: "达标"}, {Title: "均分"}},
					func(r dto.TrainingSessionDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.Title)
						case 1:
							ui.Text(r.SOPTitle)
						case 2:
							ui.Text(r.TrainerName)
						case 3:
							ui.Text(r.TrainedOn.Format("2006-01-02"))
						case 4:
							ui.Text(strconv.Itoa(r.Attendees))
						case 5:
							ui.Text(strconv.Itoa(r.Present))
						case 6:
							ui.Text(strconv.Itoa(r.Passed))
						case 7:
							if r.AvgScore != nil {
								ui.Text(fmt.Sprintf("%.1f", *r.AvgScore))
							} else {
								ui.Text("—")
							}
						}
					}).Style(s.Height(200))
			})

			ui.Show(func() bool { return a.can("training:manage") }, func() {
				card(s.Grow(1)).Children(func() {
					ui.Text("登记签到与成绩").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.SelectNamed(a.taSession, a.trainingSessionIDs, a.trainingSessionName).Label("场次").Style(s.Width(180))
						ui.SelectNamed(a.taUser, a.trainingUserIDs, a.trainingUserName).Label("参训人").Style(s.Width(150))
						ui.TextInput(a.taScore).Placeholder("如 85（可留空）").Label("成绩").Style(s.Width(120))
						ui.PrimaryButton("登记签到").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitAttendance)
					})
				})
			})

			card(s.Grow(1), s.MinHeight(180)).Children(func() {
				ui.Text("签到与考试记录").Style(textH2)
				ui.Table(a.trainAtts, func(r dto.TrainingAttendanceDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "场次"}, {Title: "参训人"}, {Title: "状态"}, {Title: "成绩"}, {Title: "备注"}},
					func(r dto.TrainingAttendanceDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.SessionTitle)
						case 1:
							ui.Text(r.UserName)
						case 2:
							ui.Text(attendanceStatusText(r.Status))
						case 3:
							if r.Score != nil {
								ui.Text(fmt.Sprintf("%.1f", *r.Score))
							} else {
								ui.Text("—")
							}
						case 4:
							ui.Text(r.Note)
						}
					}).Style(s.Height(200))
			})
		})
	})
}

// ===== 辅助选项与提交 =====

func (a *app) sopIDs() []string {
	ids := []string{""}
	for _, d := range a.sopDocs.Get() {
		ids = append(ids, strconv.FormatInt(d.ID, 10))
	}
	return ids
}

func (a *app) sopOptionName(id string) string {
	if id == "" {
		return "不关联"
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, d := range a.sopDocs.Get() {
		if d.ID == n {
			return d.Title
		}
	}
	return id
}

func (a *app) trainingSessionIDs() []string {
	ids := []string{""}
	for _, s := range a.trainSessions.Get() {
		ids = append(ids, strconv.FormatInt(s.ID, 10))
	}
	return ids
}

func (a *app) trainingSessionName(id string) string {
	if id == "" {
		return "请选择场次"
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, s := range a.trainSessions.Get() {
		if s.ID == n {
			return s.Title
		}
	}
	return id
}

func (a *app) trainingUserIDs() []string {
	ids := []string{""}
	for _, u := range a.users.Get() {
		ids = append(ids, strconv.FormatInt(u.ID, 10))
	}
	return ids
}

func (a *app) trainingUserName(id string) string {
	if id == "" {
		return "请选择参训人"
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, u := range a.users.Get() {
		if u.ID == n {
			return u.DisplayName
		}
	}
	return id
}

func (a *app) submitSOPDocument() {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	_, err := a.client.CreateSOPDocument(dto.CreateSOPDocumentRequest{
		DocCode: a.tsCode.Peek(), Title: a.tsTitle.Peek(),
		Category: a.tsCategory.Peek(), Content: a.tsContent.Peek(),
	}, fmt.Sprintf("sop-%d", time.Now().UnixNano()))
	if err != nil {
		a.setNotice("新建制度/SOP 失败："+err.Error(), true)
		return
	}
	a.tsCode.Set("")
	a.tsTitle.Set("")
	a.tsContent.Set("")
	a.setNotice("制度/SOP 已创建（草稿）", false)
	a.reloadAsync()
}

func (a *app) publishSOP(id int64) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.PublishSOPDocument(id); err != nil {
		a.setNotice("发布失败："+err.Error(), true)
		return
	}
	a.setNotice("制度/SOP 已发布", false)
	a.reloadAsync()
}

func (a *app) submitTrainingSession() {
	if a.busy.Peek() {
		return
	}
	req := dto.CreateTrainingSessionRequest{
		Title: a.trTitle.Peek(), TrainedOn: a.trDate.Peek(),
	}
	if v := a.trSOP.Peek(); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			req.SOPID = &id
		}
	}
	if v := a.trPass.Peek(); v != "" {
		if p, err := strconv.ParseFloat(v, 64); err == nil {
			req.PassScore = p
		}
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateTrainingSession(req, fmt.Sprintf("train-session-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("新建培训场次失败："+err.Error(), true)
		return
	}
	a.trTitle.Set("")
	a.setNotice("培训场次已创建", false)
	a.reloadAsync()
}

func (a *app) submitAttendance() {
	if a.busy.Peek() {
		return
	}
	sessionID, _ := strconv.ParseInt(a.taSession.Peek(), 10, 64)
	userID, _ := strconv.ParseInt(a.taUser.Peek(), 10, 64)
	if sessionID <= 0 || userID <= 0 {
		a.setNotice("请选择培训场次与参训人", true)
		return
	}
	req := dto.CreateTrainingAttendanceRequest{UserID: userID, Status: "present"}
	if v := a.taScore.Peek(); v != "" {
		if score, err := strconv.ParseFloat(v, 64); err == nil {
			req.Score = &score
		} else {
			a.setNotice("成绩需为数字", true)
			return
		}
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.RecordAttendance(sessionID, req, fmt.Sprintf("train-att-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("签到登记失败："+err.Error(), true)
		return
	}
	a.taScore.Set("")
	a.setNotice("签到已登记", false)
	a.reloadAsync()
}
