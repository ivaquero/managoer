package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"farm-platform/pkg/dto"
)

// ===== M10 人员与纪律 =====

func handoverStatusText(status string) string {
	if status == "confirmed" {
		return "已确认"
	}
	return "待确认"
}

func warningLevelText(level string) string {
	if level == "verbal" {
		return "口头"
	}
	return "书面"
}

func warningStatusText(status string) string {
	if status == "acknowledged" {
		return "已知悉"
	}
	return "待知悉"
}

func improvementResultText(result string) string {
	switch result {
	case "passed":
		return "通过"
	case "failed":
		return "未通过"
	default:
		return "进行中"
	}
}

func evidenceText(items []string) string {
	if len(items) == 0 {
		return "—"
	}
	return strings.Join(items, "；")
}

func (a *app) peoplePage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("人员与纪律").Style(textTitle)
				ui.Text("岗位职责、A/B 角、交接、警告与改进期留痕；只记录事实，不自动清退或奖惩").Style(textMuted)
			})

			// 汇总 KPI
			card(s.Grow(1)).Children(func() {
				ui.Text("人员与纪律汇总").Style(textH2)
				ui.Row().Style(s.Gap(24), s.Align(s.Center)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("岗位职责（含 B 角）").Style(textMuted)
						ui.Text(func() string {
							if st := a.peopleStats.Get(); st != nil {
								return fmt.Sprintf("%d（B 角 %d）", st.DutyCount, st.BackupCovered)
							}
							return "—"
						}).Style(textKPI)
					})
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("交接待确认 / 总数").Style(textMuted)
						ui.Text(func() string {
							if st := a.peopleStats.Get(); st != nil {
								return fmt.Sprintf("%d / %d", st.HandoverPending, st.HandoverTotal)
							}
							return "—"
						}).Style(textKPI)
					})
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("警告（已知悉）").Style(textMuted)
						ui.Text(func() string {
							if st := a.peopleStats.Get(); st != nil {
								return fmt.Sprintf("%d（%d）", st.WarningCount, st.WarningAcknowledged)
							}
							return "—"
						}).Style(textKPI)
					})
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("改进期（进行中 / 已结）").Style(textMuted)
						ui.Text(func() string {
							if st := a.peopleStats.Get(); st != nil {
								return fmt.Sprintf("%d / %d", st.ImprovementOngoing, st.ImprovementClosed)
							}
							return "—"
						}).Style(textKPI)
					})
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("改进期通过").Style(textMuted)
						ui.Text(func() string {
							if st := a.peopleStats.Get(); st != nil {
								return strconv.Itoa(st.ImprovementPassed)
							}
							return "—"
						}).Style(textKPI)
					})
				})
			})

			ui.Show(func() bool { return a.can("people:manage") }, func() {
				card(s.Grow(1)).Children(func() {
					ui.Text("新建岗位职责（A/B 角）").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.SelectNamed(a.pdUser, a.trainingUserIDs, a.trainingUserName).Label("A 角").Style(s.Width(140))
						ui.TextInput(a.pdPost).Placeholder("如 叶菜区责任人").Label("岗位").Style(s.Width(160))
						ui.TextInput(a.pdDuty).Placeholder("职责描述").Label("职责").Style(s.Grow(1))
						ui.SelectNamed(a.pdBackup, a.backupUserIDs, a.backupUserName).Label("B 角").Style(s.Width(140))
						ui.PrimaryButton("新建职责").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitStaffDuty)
					})
					ui.Text("新建交接清单").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.phTitle).Placeholder("如 班次交接").Label("标题").Style(s.Grow(1))
						ui.SelectNamed(a.phFrom, a.trainingUserIDs, a.trainingUserName).Label("交出人").Style(s.Width(140))
						ui.SelectNamed(a.phTo, a.trainingUserIDs, a.trainingUserName).Label("接收人").Style(s.Width(140))
						ui.TextInput(a.phItems).Placeholder("清单项（可用「；」分隔）").Label("交接清单").Style(s.Grow(1))
						ui.PrimaryButton("新建交接").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitStaffHandover)
					})
				})
			})

			card(s.Grow(1), s.MinHeight(170)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("岗位职责与 A/B 角").Style(textH2)
					ui.Text("A 角主责、B 角备份").Style(textMuted)
				})
				ui.Table(a.duties, func(r dto.StaffDutyDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "岗位"}, {Title: "A 角"}, {Title: "B 角"}, {Title: "职责"}, {Title: "生效日"}, {Title: "备注"}},
					func(r dto.StaffDutyDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.Post)
						case 1:
							ui.Text(r.UserName)
						case 2:
							if r.BackupUserName == "" {
								ui.Text("未指定")
							} else {
								ui.Text(r.BackupUserName)
							}
						case 3:
							ui.Text(r.Duty)
						case 4:
							if r.EffectiveOn != nil {
								ui.Text(r.EffectiveOn.Format("2006-01-02"))
							} else {
								ui.Text("—")
							}
						case 5:
							ui.Text(r.Note)
						}
					}).Style(s.Height(190))
			})

			card(s.Grow(1), s.MinHeight(170)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("交接清单").Style(textH2)
					ui.Text("确认仅表示接收方已核对清单").Style(textMuted)
				})
				ui.Table(a.handovers, func(r dto.StaffHandoverDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "标题"}, {Title: "交出 → 接收"}, {Title: "日期"}, {Title: "清单项"}, {Title: "状态"}, {Title: "操作"}},
					func(r dto.StaffHandoverDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.Title)
						case 1:
							ui.Text(r.FromUserName + " → " + r.ToUserName)
						case 2:
							ui.Text(r.HandoverOn.Format("2006-01-02"))
						case 3:
							ui.Text(strings.ReplaceAll(r.Items, "\n", "；"))
						case 4:
							ui.Text(handoverStatusText(r.Status))
						case 5:
							ui.Show(func() bool { return a.can("people:manage") && r.Status == "pending" }, func() {
								ui.Button("确认交接").OnClick(func() { a.confirmHandover(r.ID) })
							})
						}
					}).Style(s.Height(190))
			})

			ui.Show(func() bool { return a.can("people:manage") }, func() {
				card(s.Grow(1)).Children(func() {
					ui.Text("记录警告留痕").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.pwNo).Placeholder("如 W-2026-003").Label("警告编号").Style(s.Width(140))
						ui.SelectNamed(a.pwUser, a.trainingUserIDs, a.trainingUserName).Label("当事人").Style(s.Width(140))
						ui.SelectNamed(a.pwLevel, warningLevelIDs, warningLevelName).Label("级别").Style(s.Width(110))
						ui.TextInput(a.pwReason).Placeholder("事实描述").Label("事由").Style(s.Grow(1))
						ui.TextInput(a.pwEvidence).Placeholder("证据条目（「；」分隔，上限 9 条）").Label("证据链").Style(s.Grow(1))
						ui.PrimaryButton("记录警告").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitDisciplineWarning)
					})
					ui.Text("启动改进期").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.SelectNamed(a.piWarning, a.peopleWarningIDs, a.peopleWarningName).Label("关联警告").Style(s.Width(200))
						ui.TextInput(a.piGoal).Placeholder("可核查的改进目标").Label("改进目标").Style(s.Grow(1))
						ui.TextInput(a.piEnd).Placeholder("YYYY-MM-DD").Label("截止日").Style(s.Width(130))
						ui.PrimaryButton("启动改进期").Disabled(func() bool { return a.busy.Get() }).OnClick(a.startImprovement)
					})
				})
			})

			card(s.Grow(1), s.MinHeight(190)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("警告留痕与证据链").Style(textH2)
					ui.Text("只留痕，不自动触发停岗或清退").Style(textMuted)
				})
				ui.Table(a.warnings, func(r dto.DisciplineWarningDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "编号"}, {Title: "当事人"}, {Title: "级别"}, {Title: "事由"}, {Title: "发生日"}, {Title: "证据链"}, {Title: "状态"}, {Title: "操作"}},
					func(r dto.DisciplineWarningDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.WarningNo)
						case 1:
							ui.Text(r.UserName)
						case 2:
							ui.Text(warningLevelText(r.Level))
						case 3:
							ui.Text(r.Reason)
						case 4:
							ui.Text(r.OccurredOn.Format("2006-01-02"))
						case 5:
							ui.Text(evidenceText(r.Evidence))
						case 6:
							ui.Text(warningStatusText(r.Status))
						case 7:
							ui.Show(func() bool { return a.can("people:manage") && r.Status == "issued" }, func() {
								ui.Button("确认知悉").OnClick(func() { a.acknowledgeWarning(r.ID) })
							})
						}
					}).Style(s.Height(200))
			})

			card(s.Grow(1), s.MinHeight(190)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("改进期").Style(textH2)
					ui.Text("复查结论只留痕，供管理参考").Style(textMuted)
				})
				ui.Table(a.improvements, func(r dto.ImprovementPlanDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "关联警告"}, {Title: "当事人"}, {Title: "改进目标"}, {Title: "起止"}, {Title: "结论"}, {Title: "复查意见 / 证据"}, {Title: "操作"}},
					func(r dto.ImprovementPlanDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.WarningNo)
						case 1:
							ui.Text(r.UserName)
						case 2:
							ui.Text(r.Goal)
						case 3:
							ui.Text(r.StartOn.Format("2006-01-02") + " ~ " + r.EndOn.Format("2006-01-02"))
						case 4:
							ui.Text(improvementResultText(r.Result))
						case 5:
							detail := r.ReviewNote
							if ev := evidenceText(r.Evidence); ev != "—" {
								if detail != "" {
									detail += "；"
								}
								detail += ev
							}
							if detail == "" {
								detail = "—"
							}
							ui.Text(detail)
						case 6:
							ui.Show(func() bool { return a.can("people:manage") && r.Result == "ongoing" }, func() {
								ui.Button("通过").OnClick(func() { a.reviewImprovement(r.ID, "passed") })
								ui.Button("未通过").OnClick(func() { a.reviewImprovement(r.ID, "failed") })
							})
						}
					}).Style(s.Height(200))
			})
		})
	})
}

// ===== 选项辅助 =====

func warningLevelIDs() []string { return []string{"written", "verbal"} }

func warningLevelName(id string) string {
	switch id {
	case "verbal":
		return "口头"
	case "written":
		return "书面"
	default:
		return id
	}
}

// backupUserIDs 允许 B 角留空（由空串表示「未指定」）。
func (a *app) backupUserIDs() []string {
	return append([]string{""}, a.trainingUserIDs()[1:]...)
}

func (a *app) backupUserName(id string) string {
	if id == "" {
		return "未指定"
	}
	return a.trainingUserName(id)
}

func (a *app) peopleWarningIDs() []string {
	ids := []string{""}
	for _, w := range a.warnings.Get() {
		ids = append(ids, strconv.FormatInt(w.ID, 10))
	}
	return ids
}

func (a *app) peopleWarningName(id string) string {
	if id == "" {
		return "请选择警告"
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, w := range a.warnings.Get() {
		if w.ID == n {
			return w.WarningNo + " · " + w.UserName
		}
	}
	return id
}

// splitEvidence 将输入框中的证据条目按「；」/「;」/换行拆分为数组。
func splitEvidence(raw string) []string {
	raw = strings.ReplaceAll(raw, ";", "；")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	parts := []string{}
	for _, seg := range strings.FieldsFunc(raw, func(r rune) bool { return r == '；' || r == '\n' }) {
		if v := strings.TrimSpace(seg); v != "" {
			parts = append(parts, v)
		}
	}
	return parts
}

// ===== 提交动作 =====

func (a *app) submitStaffDuty() {
	if a.busy.Peek() {
		return
	}
	uid, _ := strconv.ParseInt(a.pdUser.Peek(), 10, 64)
	if uid <= 0 {
		a.setNotice("请选择 A 角人员", true)
		return
	}
	req := dto.CreateStaffDutyRequest{UserID: uid, Post: a.pdPost.Peek(), Duty: a.pdDuty.Peek()}
	if v := a.pdBackup.Peek(); v != "" {
		if bid, err := strconv.ParseInt(v, 10, 64); err == nil && bid > 0 {
			req.BackupUserID = &bid
		}
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateStaffDuty(req, fmt.Sprintf("people-duty-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("新建岗位职责失败："+err.Error(), true)
		return
	}
	a.pdPost.Set("")
	a.pdDuty.Set("")
	a.setNotice("岗位职责已登记", false)
	a.reloadAsync()
}

func (a *app) submitStaffHandover() {
	if a.busy.Peek() {
		return
	}
	from, _ := strconv.ParseInt(a.phFrom.Peek(), 10, 64)
	to, _ := strconv.ParseInt(a.phTo.Peek(), 10, 64)
	if from <= 0 || to <= 0 {
		a.setNotice("请选择交出人与接收人", true)
		return
	}
	req := dto.CreateStaffHandoverRequest{Title: a.phTitle.Peek(), FromUserID: from, ToUserID: to, Items: a.phItems.Peek()}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateStaffHandover(req, fmt.Sprintf("people-ho-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("新建交接清单失败："+err.Error(), true)
		return
	}
	a.phTitle.Set("")
	a.phItems.Set("")
	a.setNotice("交接清单已创建（待确认）", false)
	a.reloadAsync()
}

func (a *app) confirmHandover(id int64) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.ConfirmStaffHandover(id); err != nil {
		a.setNotice("确认交接失败："+err.Error(), true)
		return
	}
	a.setNotice("交接清单已确认", false)
	a.reloadAsync()
}

func (a *app) submitDisciplineWarning() {
	if a.busy.Peek() {
		return
	}
	uid, _ := strconv.ParseInt(a.pwUser.Peek(), 10, 64)
	if uid <= 0 {
		a.setNotice("请选择当事人", true)
		return
	}
	req := dto.CreateDisciplineWarningRequest{
		WarningNo: a.pwNo.Peek(), UserID: uid, Level: a.pwLevel.Peek(),
		Reason: a.pwReason.Peek(), Evidence: splitEvidence(a.pwEvidence.Peek()),
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateDisciplineWarning(req, fmt.Sprintf("people-warn-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("记录警告失败："+err.Error(), true)
		return
	}
	a.pwNo.Set("")
	a.pwReason.Set("")
	a.pwEvidence.Set("")
	a.setNotice("警告留痕已记录", false)
	a.reloadAsync()
}

func (a *app) acknowledgeWarning(id int64) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.AcknowledgeDisciplineWarning(id); err != nil {
		a.setNotice("确认知悉失败："+err.Error(), true)
		return
	}
	a.setNotice("已记录当事人知悉", false)
	a.reloadAsync()
}

func (a *app) startImprovement() {
	if a.busy.Peek() {
		return
	}
	wid, _ := strconv.ParseInt(a.piWarning.Peek(), 10, 64)
	if wid <= 0 {
		a.setNotice("请选择关联警告", true)
		return
	}
	req := dto.StartImprovementRequest{Goal: a.piGoal.Peek(), EndOn: a.piEnd.Peek()}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.StartImprovement(wid, req, fmt.Sprintf("people-imp-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("启动改进期失败："+err.Error(), true)
		return
	}
	a.piGoal.Set("")
	a.setNotice("改进期已启动", false)
	a.reloadAsync()
}

func (a *app) reviewImprovement(id int64, result string) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	note := "复查结论：" + improvementResultText(result)
	if _, err := a.client.ReviewImprovement(id, dto.ReviewImprovementRequest{Result: result, ReviewNote: note}); err != nil {
		a.setNotice("复查改进期失败："+err.Error(), true)
		return
	}
	a.setNotice("改进期已复查留痕", false)
	a.reloadAsync()
}
