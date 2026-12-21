package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"mancha/pkg/dto"
	"mancha/pkg/sse"
)

var roleNames = map[string]string{
	"boss": "场长/老板", "supervisor": "生产主管", "worker": "分区责任人", "inspector": "检查员",
	"warehouse": "仓管", "processor": "加工/餐饮", "sales": "销售", "employee": "普通员工",
}

func roleName(role string) string {
	if v, ok := roleNames[role]; ok {
		return v
	}
	return role
}

func isoWeek(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%04d-W%02d", y, w)
}

// app 保存桌面端全部 UI 状态（signals）与后端客户端。
type app struct {
	baseURL string
	offline bool
	client  apiClient

	// 会话
	token    *ui.Signal[string]
	userID   *ui.Signal[int64]
	userName *ui.Signal[string]
	userRole *ui.Signal[string]
	perms    *ui.Signal[[]string]
	page     *ui.Signal[string]
	week     *ui.Signal[string]
	weeks    *ui.Signal[[]string]

	// 业务数据
	demands            *ui.Signal[[]dto.DemandEntryDTO]
	demandSummary      *ui.Signal[*dto.DemandSummary]
	demandSummaryItems *ui.Signal[[]dto.DemandSummaryItem]
	plots              *ui.Signal[[]dto.Plot]
	varieties          *ui.Signal[[]dto.Variety]
	users              *ui.Signal[[]dto.User]
	plans              *ui.Signal[[]dto.PlanRow]
	planData           *ui.Signal[*dto.WeeklyPlans]
	planSupply         *ui.Signal[[]dto.SupplyRow]
	reviewDraft        *ui.Signal[*dto.WeekReviewDraft]
	tasks              *ui.Signal[[]dto.TaskDTO]
	executions         *ui.Signal[[]dto.ExecutionRecordDTO]
	inspections        *ui.Signal[[]dto.InspectionDTO]
	rectifications     *ui.Signal[[]dto.RectificationDTO]
	dashboard          *ui.Signal[*dto.DashboardSummary]
	breakdown          *ui.Signal[*dto.PerformanceBreakdown]
	perfByUser         *ui.Signal[[]dto.PerformanceDetail]
	perfByPlot         *ui.Signal[[]dto.PerformanceDetail]
	perfByVariety      *ui.Signal[[]dto.PerformanceDetail]
	updatedAt          *ui.Signal[string]

	// P1 业务数据（M6/M8/M11）
	invBatches   *ui.Signal[[]dto.InventoryBatchDTO]
	invMovements *ui.Signal[[]dto.InventoryMovementDTO]
	invSelected  *ui.Signal[int64]
	procBatches  *ui.Signal[[]dto.ProcessingBatchDTO]
	procIssues   *ui.Signal[[]dto.ProcessingIssueDTO]
	trialBatches *ui.Signal[[]dto.TrialBatchDTO]

	// M7 销售与配送
	salesCustomers  *ui.Signal[[]dto.SalesCustomerDTO]
	salesOrders     *ui.Signal[[]dto.SalesOrderDTO]
	salesDeliveries *ui.Signal[[]dto.SalesDeliveryDTO]
	salesSelected   *ui.Signal[int64]

	// M9 知识与培训
	sopDocs       *ui.Signal[[]dto.SOPDocumentDTO]
	trainSessions *ui.Signal[[]dto.TrainingSessionDTO]
	trainAtts     *ui.Signal[[]dto.TrainingAttendanceDTO]
	trainStats    *ui.Signal[*dto.TrainingStats]

	// M10 人员与纪律
	duties       *ui.Signal[[]dto.StaffDutyDTO]
	handovers    *ui.Signal[[]dto.StaffHandoverDTO]
	warnings     *ui.Signal[[]dto.DisciplineWarningDTO]
	improvements *ui.Signal[[]dto.ImprovementPlanDTO]
	peopleStats  *ui.Signal[*dto.PeopleStats]

	// M12 报表驾驶舱
	reportCockpit    *ui.Signal[*dto.ReportCockpit]
	reportTrend      *ui.Signal[[]dto.ReportTrendPoint]
	reportWeekly     *ui.Signal[*dto.ReportDTO]
	reportMonthly    *ui.Signal[*dto.ReportDTO]
	reportSnapshots  *ui.Signal[[]dto.ReportSnapshotDTO]
	reportWeek       *ui.Signal[string]
	reportMonth      *ui.Signal[string]
	reportExportPath *ui.Signal[string]

	// M13 餐饮休闲
	diningDishes       *ui.Signal[[]dto.DiningDishDTO]
	diningMenu         *ui.Signal[[]dto.DiningMenuEntryDTO]
	diningHygiene      *ui.Signal[[]dto.DiningHygieneDTO]
	diningPurchases    *ui.Signal[[]dto.DiningPurchaseDTO]
	diningReservations *ui.Signal[[]dto.DiningReservationDTO]
	diningStats        *ui.Signal[*dto.DiningStats]

	// 运营增强：账号管理列表（含已停用）
	accounts *ui.Signal[[]dto.User]

	// 运营增强：审计日志
	auditLogs       *ui.Signal[[]dto.AuditLogDTO]
	auditFacets     *ui.Signal[*dto.AuditFacets]
	auditPage       *ui.Signal[int]
	auditPages      *ui.Signal[int]
	auditTotal      *ui.Signal[int]
	auditAction     *ui.Signal[string]
	auditEntity     *ui.Signal[string]
	auditUser       *ui.Signal[string]
	auditFrom       *ui.Signal[string]
	auditTo         *ui.Signal[string]
	auditKeyword    *ui.Signal[string]
	auditExportPath *ui.Signal[string]

	// 登录表单
	loginUser  *ui.Signal[string]
	loginPass  *ui.Signal[string]
	loginError *ui.Signal[string]
	busy       *ui.Signal[bool]

	// 提示与实时状态
	notice       *ui.Signal[string]
	noticeIsErr  *ui.Signal[bool]
	sseConnected *ui.Signal[bool]
	lastEvent    *ui.Signal[string]

	// 需求表单（M1）
	dfSource  *ui.Signal[string]
	dfVariety *ui.Signal[string]
	dfQty     *ui.Signal[string]
	dfNote    *ui.Signal[string]

	// 周计划表单与发布确认（M2）
	pfEditing      *ui.Signal[string] // "" 表示新增，否则为编辑中的计划行 ID
	pfPlot         *ui.Signal[string]
	pfVariety      *ui.Signal[string]
	pfArea         *ui.Signal[string]
	pfSow          *ui.Signal[string]
	pfTransplant   *ui.Signal[string]
	pfHS           *ui.Signal[string]
	pfHE           *ui.Signal[string]
	pfOwner        *ui.Signal[string]
	pfExpected     *ui.Signal[string]
	pfDest         *ui.Signal[string]
	confirmPublish *ui.Signal[bool]
	// 周复盘表单（M2 闭环）
	showReview  *ui.Signal[bool]
	rfDecisions *ui.Signal[string]
	rfKgInputs  map[int64]*ui.Signal[string]

	// P1 表单（M6/M8/M11）
	ibCode    *ui.Signal[string]
	ibKind    *ui.Signal[string]
	ibVariety *ui.Signal[string]
	ibName    *ui.Signal[string]
	imBatch   *ui.Signal[string]
	imType    *ui.Signal[string]
	imQty     *ui.Signal[string]
	imDate    *ui.Signal[string]
	pbCode    *ui.Signal[string]
	pbTitle   *ui.Signal[string]
	pbInput   *ui.Signal[string]
	pbOutput  *ui.Signal[string]
	piBatch   *ui.Signal[string]
	piSource  *ui.Signal[string]
	piQty     *ui.Signal[string]
	tbCode    *ui.Signal[string]
	tbTitle   *ui.Signal[string]
	tbVariety *ui.Signal[string]

	// M7 表单
	scCode     *ui.Signal[string]
	scName     *ui.Signal[string]
	scChannel  *ui.Signal[string]
	soCustomer *ui.Signal[string]
	soVariety  *ui.Signal[string]
	soBatch    *ui.Signal[string]
	soQty      *ui.Signal[string]
	soPrice    *ui.Signal[string]
	soDate     *ui.Signal[string]
	sdQty      *ui.Signal[string]
	sdDriver   *ui.Signal[string]
	sdDate     *ui.Signal[string]

	// M9 表单
	tsCode     *ui.Signal[string]
	tsTitle    *ui.Signal[string]
	tsCategory *ui.Signal[string]
	tsContent  *ui.Signal[string]
	trTitle    *ui.Signal[string]
	trSOP      *ui.Signal[string]
	trTrainer  *ui.Signal[string]
	trDate     *ui.Signal[string]
	trPass     *ui.Signal[string]
	taSession  *ui.Signal[string]
	taUser     *ui.Signal[string]
	taScore    *ui.Signal[string]

	// M10 表单
	pdUser     *ui.Signal[string]
	pdPost     *ui.Signal[string]
	pdDuty     *ui.Signal[string]
	pdBackup   *ui.Signal[string]
	phTitle    *ui.Signal[string]
	phFrom     *ui.Signal[string]
	phTo       *ui.Signal[string]
	phItems    *ui.Signal[string]
	pwNo       *ui.Signal[string]
	pwUser     *ui.Signal[string]
	pwLevel    *ui.Signal[string]
	pwReason   *ui.Signal[string]
	pwEvidence *ui.Signal[string]
	piWarning  *ui.Signal[string]
	piGoal     *ui.Signal[string]
	piEnd      *ui.Signal[string]

	// M13 表单
	ddName     *ui.Signal[string]
	ddCategory *ui.Signal[string]
	ddPrice    *ui.Signal[string]
	ddCost     *ui.Signal[string]
	dmDate     *ui.Signal[string]
	dmMeal     *ui.Signal[string]
	dmDish     *ui.Signal[string]
	dmName     *ui.Signal[string]
	dmPrice    *ui.Signal[string]
	dhArea     *ui.Signal[string]
	dhDate     *ui.Signal[string]
	dhResult   *ui.Signal[string]
	dhIssue    *ui.Signal[string]
	dpItem     *ui.Signal[string]
	dpQty      *ui.Signal[string]
	dpUnit     *ui.Signal[string]
	dpPrice    *ui.Signal[string]
	dpSupplier *ui.Signal[string]
	dpDate     *ui.Signal[string]
	drName     *ui.Signal[string]
	drPhone    *ui.Signal[string]
	drDate     *ui.Signal[string]
	drTime     *ui.Signal[string]
	drParty    *ui.Signal[string]
	drTable    *ui.Signal[string]
	drDeposit  *ui.Signal[string]

	// 运营增强：账号管理表单
	nuUsername *ui.Signal[string]
	nuDisplay  *ui.Signal[string]
	nuRole     *ui.Signal[string]
	nuPassword *ui.Signal[string]
	auUser     *ui.Signal[string]
	auRole     *ui.Signal[string]
	auPassword *ui.Signal[string]
	cpOld      *ui.Signal[string]
	cpNew      *ui.Signal[string]
	cpConfirm  *ui.Signal[string]

	// 任务表单
	tfPlan     *ui.Signal[string]
	tfTitle    *ui.Signal[string]
	tfType     *ui.Signal[string]
	tfAssignee *ui.Signal[string]
	tfChecker  *ui.Signal[string]
	tfDue      *ui.Signal[string]
	tfNote     *ui.Signal[string]

	// 执行记录表单与选中状态（M3）
	efTask      *ui.Signal[int64]  // 选中任务 ID（0 表示未选中）
	efSelExec   *ui.Signal[int64]  // 执行记录列表选中行 ID
	efEditing   *ui.Signal[string] // "" 表示新增，否则为编辑中的执行记录 ID
	efBatch     *ui.Signal[string]
	efInputs    *ui.Signal[string]
	efDate      *ui.Signal[string]
	efQty       *ui.Signal[string]
	efAbnormal  *ui.Signal[string]
	efPhotos    *ui.Signal[[]string] // 已上传照片的 /uploads/... 地址
	efUploading *ui.Signal[bool]

	// 检查单表单（M4）
	ifType      *ui.Signal[string] // daily | weekly
	ifDate      *ui.Signal[string]
	ifTitle     *ui.Signal[string]
	ifPlot      *ui.Signal[string]
	ifTask      *ui.Signal[string]
	ifTarget    *ui.Signal[string]
	ifNote      *ui.Signal[string]
	ifPhotos    *ui.Signal[[]string]
	ifUploading *ui.Signal[bool]
	ifResults   [5]*ui.Signal[string] // 预设 5 个检查项的结果：pass | fail | na
	ifRemarks   [5]*ui.Signal[string]
	ifSelIns    *ui.Signal[int64] // 选中检查单 ID（0 表示未选中）

	// 整改单表单与操作（M4）
	ifFailItem     *ui.Signal[string] // 下发整改的异常检查项 ID（"" 表示整单）
	ifRectTitle    *ui.Signal[string]
	ifRectIssue    *ui.Signal[string]
	ifRectReq      *ui.Signal[string]
	ifRectAssignee *ui.Signal[string]
	ifRectReviewer *ui.Signal[string]
	ifRectDue      *ui.Signal[string]
	rfSelRect      *ui.Signal[int64] // 选中整改单 ID
	rfRectifyNote  *ui.Signal[string]
	rfRectifyPhoto *ui.Signal[[]string]
	rfUploading    *ui.Signal[bool]
	rfReviewNote   *ui.Signal[string]
	rfEscalateNote *ui.Signal[string]

	sseCancel context.CancelFunc
}

func newApp(baseURL string, offline bool) *app {
	now := time.Now()
	cur := isoWeek(now)
	next := isoWeek(now.AddDate(0, 0, 7))
	a := &app{
		baseURL: baseURL,
		offline: offline,
		client:  newAPIClient(baseURL),

		token:    ui.NewSignal(""),
		userID:   ui.NewSignal(int64(0)),
		userName: ui.NewSignal(""),
		userRole: ui.NewSignal(""),
		perms:    ui.NewSignalFunc([]string(nil), nil),
		page:     ui.NewSignal("demands"),
		week:     ui.NewSignal(cur),
		weeks:    ui.NewSignalFunc([]string{cur, next}, nil),

		demands:            ui.NewSignalFunc([]dto.DemandEntryDTO(nil), nil),
		demandSummary:      ui.NewSignal[*dto.DemandSummary](nil),
		demandSummaryItems: ui.NewSignalFunc([]dto.DemandSummaryItem(nil), nil),
		plots:              ui.NewSignalFunc([]dto.Plot(nil), nil),
		varieties:          ui.NewSignalFunc([]dto.Variety(nil), nil),
		users:              ui.NewSignalFunc([]dto.User(nil), nil),
		plans:              ui.NewSignalFunc([]dto.PlanRow(nil), nil),
		planData:           ui.NewSignal[*dto.WeeklyPlans](nil),
		planSupply:         ui.NewSignalFunc([]dto.SupplyRow(nil), nil),
		reviewDraft:        ui.NewSignal[*dto.WeekReviewDraft](nil),
		tasks:              ui.NewSignalFunc([]dto.TaskDTO(nil), nil),
		executions:         ui.NewSignalFunc([]dto.ExecutionRecordDTO(nil), nil),
		inspections:        ui.NewSignalFunc([]dto.InspectionDTO(nil), nil),
		rectifications:     ui.NewSignalFunc([]dto.RectificationDTO(nil), nil),
		dashboard:          ui.NewSignal[*dto.DashboardSummary](nil),
		breakdown:          ui.NewSignal[*dto.PerformanceBreakdown](nil),
		perfByUser:         ui.NewSignalFunc[[]dto.PerformanceDetail](nil, nil),
		perfByPlot:         ui.NewSignalFunc[[]dto.PerformanceDetail](nil, nil),
		perfByVariety:      ui.NewSignalFunc[[]dto.PerformanceDetail](nil, nil),
		updatedAt:          ui.NewSignal(""),

		invBatches:   ui.NewSignalFunc([]dto.InventoryBatchDTO(nil), nil),
		invMovements: ui.NewSignalFunc([]dto.InventoryMovementDTO(nil), nil),
		invSelected:  ui.NewSignal(int64(0)),
		procBatches:  ui.NewSignalFunc([]dto.ProcessingBatchDTO(nil), nil),
		procIssues:   ui.NewSignalFunc([]dto.ProcessingIssueDTO(nil), nil),
		trialBatches: ui.NewSignalFunc([]dto.TrialBatchDTO(nil), nil),

		salesCustomers:  ui.NewSignalFunc([]dto.SalesCustomerDTO(nil), nil),
		salesOrders:     ui.NewSignalFunc([]dto.SalesOrderDTO(nil), nil),
		salesDeliveries: ui.NewSignalFunc([]dto.SalesDeliveryDTO(nil), nil),
		salesSelected:   ui.NewSignal(int64(0)),

		sopDocs:       ui.NewSignalFunc([]dto.SOPDocumentDTO(nil), nil),
		trainSessions: ui.NewSignalFunc([]dto.TrainingSessionDTO(nil), nil),
		trainAtts:     ui.NewSignalFunc([]dto.TrainingAttendanceDTO(nil), nil),
		trainStats:    ui.NewSignal[*dto.TrainingStats](nil),

		duties:       ui.NewSignalFunc([]dto.StaffDutyDTO(nil), nil),
		handovers:    ui.NewSignalFunc([]dto.StaffHandoverDTO(nil), nil),
		warnings:     ui.NewSignalFunc([]dto.DisciplineWarningDTO(nil), nil),
		improvements: ui.NewSignalFunc([]dto.ImprovementPlanDTO(nil), nil),
		peopleStats:  ui.NewSignal[*dto.PeopleStats](nil),

		reportCockpit:    ui.NewSignal[*dto.ReportCockpit](nil),
		reportTrend:      ui.NewSignalFunc([]dto.ReportTrendPoint(nil), nil),
		reportWeekly:     ui.NewSignal[*dto.ReportDTO](nil),
		reportMonthly:    ui.NewSignal[*dto.ReportDTO](nil),
		reportSnapshots:  ui.NewSignalFunc([]dto.ReportSnapshotDTO(nil), nil),
		reportWeek:       ui.NewSignal(cur),
		reportMonth:      ui.NewSignal(now.Format("2006-01")),
		reportExportPath: ui.NewSignal(""),

		diningDishes:       ui.NewSignalFunc([]dto.DiningDishDTO(nil), nil),
		diningMenu:         ui.NewSignalFunc([]dto.DiningMenuEntryDTO(nil), nil),
		diningHygiene:      ui.NewSignalFunc([]dto.DiningHygieneDTO(nil), nil),
		diningPurchases:    ui.NewSignalFunc([]dto.DiningPurchaseDTO(nil), nil),
		diningReservations: ui.NewSignalFunc([]dto.DiningReservationDTO(nil), nil),
		diningStats:        ui.NewSignal[*dto.DiningStats](nil),

		auditLogs:       ui.NewSignalFunc([]dto.AuditLogDTO(nil), nil),
		auditFacets:     ui.NewSignal[*dto.AuditFacets](nil),
		auditPage:       ui.NewSignal(1),
		auditPages:      ui.NewSignal(0),
		auditTotal:      ui.NewSignal(0),
		auditAction:     ui.NewSignal(""),
		auditEntity:     ui.NewSignal(""),
		auditUser:       ui.NewSignal(""),
		auditFrom:       ui.NewSignal(""),
		auditTo:         ui.NewSignal(""),
		auditKeyword:    ui.NewSignal(""),
		auditExportPath: ui.NewSignal(""),

		accounts: ui.NewSignalFunc([]dto.User(nil), nil),

		loginUser:  ui.NewSignal(""),
		loginPass:  ui.NewSignal(""),
		loginError: ui.NewSignal(""),
		busy:       ui.NewSignal(false),

		notice:       ui.NewSignal(""),
		noticeIsErr:  ui.NewSignal(false),
		sseConnected: ui.NewSignal(false),
		lastEvent:    ui.NewSignal(""),

		dfSource:  ui.NewSignal("sales"),
		dfVariety: ui.NewSignal(""),
		dfQty:     ui.NewSignal(""),
		dfNote:    ui.NewSignal(""),

		pfEditing:      ui.NewSignal(""),
		pfPlot:         ui.NewSignal(""),
		pfVariety:      ui.NewSignal(""),
		pfArea:         ui.NewSignal("1.0"),
		pfSow:          ui.NewSignal(""),
		pfTransplant:   ui.NewSignal(""),
		pfHS:           ui.NewSignal(""),
		pfHE:           ui.NewSignal(""),
		pfOwner:        ui.NewSignal(""),
		pfExpected:     ui.NewSignal("40"),
		pfDest:         ui.NewSignal("销售/配送"),
		confirmPublish: ui.NewSignal(false),
		showReview:     ui.NewSignal(false),
		rfDecisions:    ui.NewSignal(""),
		rfKgInputs:     map[int64]*ui.Signal[string]{},

		ibCode:    ui.NewSignal(""),
		ibKind:    ui.NewSignal("produce"),
		ibVariety: ui.NewSignal(""),
		ibName:    ui.NewSignal(""),
		imBatch:   ui.NewSignal(""),
		imType:    ui.NewSignal("in"),
		imQty:     ui.NewSignal(""),
		imDate:    ui.NewSignal(""),
		pbCode:    ui.NewSignal(""),
		pbTitle:   ui.NewSignal(""),
		pbInput:   ui.NewSignal(""),
		pbOutput:  ui.NewSignal(""),
		piBatch:   ui.NewSignal(""),
		piSource:  ui.NewSignal(""),
		piQty:     ui.NewSignal(""),
		tbCode:    ui.NewSignal(""),
		tbTitle:   ui.NewSignal(""),
		tbVariety: ui.NewSignal(""),

		scCode:     ui.NewSignal(""),
		scName:     ui.NewSignal(""),
		scChannel:  ui.NewSignal("retail"),
		soCustomer: ui.NewSignal(""),
		soVariety:  ui.NewSignal(""),
		soBatch:    ui.NewSignal(""),
		soQty:      ui.NewSignal(""),
		soPrice:    ui.NewSignal(""),
		soDate:     ui.NewSignal(now.Format("2006-01-02")),
		sdQty:      ui.NewSignal(""),
		sdDriver:   ui.NewSignal(""),
		sdDate:     ui.NewSignal(now.Format("2006-01-02")),

		tsCode:     ui.NewSignal(""),
		tsTitle:    ui.NewSignal(""),
		tsCategory: ui.NewSignal(""),
		tsContent:  ui.NewSignal(""),
		trTitle:    ui.NewSignal(""),
		trSOP:      ui.NewSignal(""),
		trTrainer:  ui.NewSignal(""),
		trDate:     ui.NewSignal(now.Format("2006-01-02")),
		trPass:     ui.NewSignal("60"),
		taSession:  ui.NewSignal(""),
		taUser:     ui.NewSignal(""),
		taScore:    ui.NewSignal(""),

		pdUser:     ui.NewSignal(""),
		pdPost:     ui.NewSignal(""),
		pdDuty:     ui.NewSignal(""),
		pdBackup:   ui.NewSignal(""),
		phTitle:    ui.NewSignal(""),
		phFrom:     ui.NewSignal(""),
		phTo:       ui.NewSignal(""),
		phItems:    ui.NewSignal(""),
		pwNo:       ui.NewSignal(""),
		pwUser:     ui.NewSignal(""),
		pwLevel:    ui.NewSignal("written"),
		pwReason:   ui.NewSignal(""),
		pwEvidence: ui.NewSignal(""),
		piWarning:  ui.NewSignal(""),
		piGoal:     ui.NewSignal(""),
		piEnd:      ui.NewSignal(now.AddDate(0, 0, 14).Format("2006-01-02")),

		ddName:     ui.NewSignal(""),
		ddCategory: ui.NewSignal("热菜"),
		ddPrice:    ui.NewSignal(""),
		ddCost:     ui.NewSignal(""),
		dmDate:     ui.NewSignal(now.Format("2006-01-02")),
		dmMeal:     ui.NewSignal("lunch"),
		dmDish:     ui.NewSignal(""),
		dmName:     ui.NewSignal(""),
		dmPrice:    ui.NewSignal(""),
		dhArea:     ui.NewSignal("后厨"),
		dhDate:     ui.NewSignal(now.Format("2006-01-02")),
		dhResult:   ui.NewSignal("pass"),
		dhIssue:    ui.NewSignal(""),
		dpItem:     ui.NewSignal(""),
		dpQty:      ui.NewSignal(""),
		dpUnit:     ui.NewSignal("kg"),
		dpPrice:    ui.NewSignal(""),
		dpSupplier: ui.NewSignal(""),
		dpDate:     ui.NewSignal(now.Format("2006-01-02")),
		drName:     ui.NewSignal(""),
		drPhone:    ui.NewSignal(""),
		drDate:     ui.NewSignal(now.Format("2006-01-02")),
		drTime:     ui.NewSignal(""),
		drParty:    ui.NewSignal("2"),
		drTable:    ui.NewSignal(""),
		drDeposit:  ui.NewSignal(""),

		nuUsername: ui.NewSignal(""),
		nuDisplay:  ui.NewSignal(""),
		nuRole:     ui.NewSignal("worker"),
		nuPassword: ui.NewSignal(""),
		auUser:     ui.NewSignal(""),
		auRole:     ui.NewSignal("supervisor"),
		auPassword: ui.NewSignal(""),
		cpOld:      ui.NewSignal(""),
		cpNew:      ui.NewSignal(""),
		cpConfirm:  ui.NewSignal(""),

		tfPlan:     ui.NewSignal(""),
		tfTitle:    ui.NewSignal(""),
		tfType:     ui.NewSignal("田管"),
		tfAssignee: ui.NewSignal(""),
		tfChecker:  ui.NewSignal(""),
		tfDue:      ui.NewSignal(now.AddDate(0, 0, 1).Format("2006-01-02")),
		tfNote:     ui.NewSignal(""),

		efTask:      ui.NewSignal(int64(0)),
		efSelExec:   ui.NewSignal(int64(0)),
		efEditing:   ui.NewSignal(""),
		efBatch:     ui.NewSignal(""),
		efInputs:    ui.NewSignal(""),
		efDate:      ui.NewSignal(now.Format("2006-01-02")),
		efQty:       ui.NewSignal(""),
		efAbnormal:  ui.NewSignal(""),
		efPhotos:    ui.NewSignalFunc([]string(nil), nil),
		efUploading: ui.NewSignal(false),

		ifType:         ui.NewSignal("daily"),
		ifDate:         ui.NewSignal(now.Format("2006-01-02")),
		ifTitle:        ui.NewSignal(""),
		ifPlot:         ui.NewSignal(""),
		ifTask:         ui.NewSignal(""),
		ifTarget:       ui.NewSignal(""),
		ifNote:         ui.NewSignal(""),
		ifPhotos:       ui.NewSignalFunc([]string(nil), nil),
		ifUploading:    ui.NewSignal(false),
		ifSelIns:       ui.NewSignal(int64(0)),
		ifFailItem:     ui.NewSignal(""),
		ifRectTitle:    ui.NewSignal(""),
		ifRectIssue:    ui.NewSignal(""),
		ifRectReq:      ui.NewSignal(""),
		ifRectAssignee: ui.NewSignal(""),
		ifRectReviewer: ui.NewSignal(""),
		ifRectDue:      ui.NewSignal(now.AddDate(0, 0, 2).Format("2006-01-02")),
		rfSelRect:      ui.NewSignal(int64(0)),
		rfRectifyNote:  ui.NewSignal(""),
		rfRectifyPhoto: ui.NewSignalFunc([]string(nil), nil),
		rfUploading:    ui.NewSignal(false),
		rfReviewNote:   ui.NewSignal(""),
		rfEscalateNote: ui.NewSignal(""),
	}
	for i := range a.ifResults {
		a.ifResults[i] = ui.NewSignal("pass")
		a.ifRemarks[i] = ui.NewSignal("")
	}
	return a
}

func newMainApp() *app {
	base := os.Getenv("MANCHA_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	return newApp(base, false)
}

func (a *app) setNotice(msg string, isErr bool) {
	a.notice.Set(msg)
	a.noticeIsErr.Set(isErr)
}

// doLogin 在后台线程调用登录接口，成功后初始化会话、实时流与数据加载。
func (a *app) doLogin() {
	if a.busy.Peek() {
		return
	}
	username := strings.TrimSpace(a.loginUser.Peek())
	password := a.loginPass.Peek()
	if username == "" || password == "" {
		a.loginError.Set("请输入用户名和密码")
		return
	}
	if a.offline {
		return
	}
	a.loginError.Set("")
	a.busy.Set(true)
	c := ui.Current()
	cl := newAPIClient(a.baseURL)
	go func() {
		res, err := cl.Login(username, password)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.loginError.Set(err.Error())
				return
			}
			a.client = cl.withToken(res.Token)
			a.week.Set(isoWeek(time.Now()))
			a.page.Set("demands")
			a.userID.Set(res.User.ID)
			a.userName.Set(res.User.DisplayName)
			a.userRole.Set(res.User.Role)
			a.perms.Set(res.User.Perms)
			a.loginError.Set("")
			a.loginPass.Set("")
			a.setNotice("登录成功，欢迎 "+res.User.DisplayName, false)
			a.token.Set(res.Token)
			a.startSSE(c)
		})
	}()
}

func (a *app) logout() {
	if a.sseCancel != nil {
		a.sseCancel()
		a.sseCancel = nil
	}
	a.token.Set("")
	a.userID.Set(0)
	a.userName.Set("")
	a.userRole.Set("")
	a.perms.Set(nil)
	a.demands.Set(nil)
	a.demandSummary.Set(nil)
	a.demandSummaryItems.Set(nil)
	a.dfVariety.Set("")
	a.dfQty.Set("")
	a.dfNote.Set("")
	a.sseConnected.Set(false)
	a.lastEvent.Set("")
	a.dashboard.Set(nil)
	a.breakdown.Set(nil)
	a.perfByUser.Set(nil)
	a.perfByPlot.Set(nil)
	a.perfByVariety.Set(nil)
	a.invBatches.Set(nil)
	a.invMovements.Set(nil)
	a.invSelected.Set(0)
	a.procBatches.Set(nil)
	a.procIssues.Set(nil)
	a.trialBatches.Set(nil)
	a.plans.Set(nil)
	a.planData.Set(nil)
	a.planSupply.Set(nil)
	a.reviewDraft.Set(nil)
	a.confirmPublish.Set(false)
	a.showReview.Set(false)
	a.rfDecisions.Set("")
	a.rfKgInputs = map[int64]*ui.Signal[string]{}
	a.ibCode.Set("")
	a.ibVariety.Set("")
	a.ibName.Set("")
	a.imQty.Set("")
	a.pbCode.Set("")
	a.pbTitle.Set("")
	a.piQty.Set("")
	a.tsCode.Set("")
	a.tsTitle.Set("")
	a.trTitle.Set("")
	a.taScore.Set("")
	a.pdPost.Set("")
	a.pdDuty.Set("")
	a.phTitle.Set("")
	a.phItems.Set("")
	a.pwNo.Set("")
	a.pwReason.Set("")
	a.pwEvidence.Set("")
	a.piGoal.Set("")
	a.tbCode.Set("")
	a.tbTitle.Set("")
	a.pfEditing.Set("")
	a.tasks.Set(nil)
	a.executions.Set(nil)
	a.resetExecForm()
	a.efTask.Set(0)
	a.efSelExec.Set(0)
	a.inspections.Set(nil)
	a.rectifications.Set(nil)
	a.resetInspectForm()
	a.resetRectForm()
	a.ifSelIns.Set(0)
	a.rfSelRect.Set(0)
	a.plots.Set(nil)
	a.varieties.Set(nil)
	a.users.Set(nil)
	a.sopDocs.Set(nil)
	a.trainSessions.Set(nil)
	a.trainAtts.Set(nil)
	a.trainStats.Set(nil)
	a.duties.Set(nil)
	a.handovers.Set(nil)
	a.warnings.Set(nil)
	a.improvements.Set(nil)
	a.peopleStats.Set(nil)
	a.reportCockpit.Set(nil)
	a.reportTrend.Set(nil)
	a.reportWeekly.Set(nil)
	a.reportMonthly.Set(nil)
	a.reportSnapshots.Set(nil)
	a.reportWeek.Set(a.week.Peek())
	a.reportMonth.Set(time.Now().Format("2006-01"))
	a.reportExportPath.Set("")
	a.diningDishes.Set(nil)
	a.diningMenu.Set(nil)
	a.diningHygiene.Set(nil)
	a.diningPurchases.Set(nil)
	a.diningReservations.Set(nil)
	a.diningStats.Set(nil)
	a.auditLogs.Set(nil)
	a.auditFacets.Set(nil)
	a.auditPage.Set(1)
	a.auditPages.Set(0)
	a.auditTotal.Set(0)
	a.auditAction.Set("")
	a.auditEntity.Set("")
	a.auditUser.Set("")
	a.auditFrom.Set("")
	a.auditTo.Set("")
	a.auditKeyword.Set("")
	a.auditExportPath.Set("")
	a.accounts.Set(nil)
	a.ddName.Set("")
	a.ddPrice.Set("")
	a.ddCost.Set("")
	a.dmDish.Set("")
	a.dmName.Set("")
	a.dmPrice.Set("")
	a.dhIssue.Set("")
	a.dpItem.Set("")
	a.dpQty.Set("")
	a.dpPrice.Set("")
	a.dpSupplier.Set("")
	a.drName.Set("")
	a.drPhone.Set("")
	a.drTime.Set("")
	a.drTable.Set("")
	a.drDeposit.Set("")
	a.nuUsername.Set("")
	a.nuDisplay.Set("")
	a.nuRole.Set("worker")
	a.nuPassword.Set("")
	a.auUser.Set("")
	a.auRole.Set("supervisor")
	a.auPassword.Set("")
	a.cpOld.Set("")
	a.cpNew.Set("")
	a.cpConfirm.Set("")
	a.dmDate.Set(time.Now().Format("2006-01-02"))
	a.dhDate.Set(time.Now().Format("2006-01-02"))
	a.dpDate.Set(time.Now().Format("2006-01-02"))
	a.drDate.Set(time.Now().Format("2006-01-02"))
	a.notice.Set("")
	a.page.Set("demands")
}

// can 判断当前登录用户是否拥有权限点（权限由服务端随登录响应下发）。
func (a *app) can(perm string) bool {
	for _, p := range a.perms.Peek() {
		if p == perm {
			return true
		}
	}
	return false
}

// startSSE 连接 /api/v1/events 并在主线程更新连接状态与最新事件。
func (a *app) startSSE(c *ui.Context) {
	if a.sseCancel != nil {
		a.sseCancel()
		a.sseCancel = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.sseCancel = cancel
	a.sseConnected.Set(false)
	cl := a.client
	go cl.streamEvents(ctx, "warning,task,rectification",
		func(ok bool) {
			c.Post(func() {
				if a.token.Peek() != "" {
					a.sseConnected.Set(ok)
				}
			})
		},
		func(ev sse.Event) {
			c.Post(func() {
				if a.token.Peek() == "" {
					return
				}
				msg := ev.Title
				if ev.Body != "" {
					msg += " · " + ev.Body
				}
				a.lastEvent.Set(msg)
				a.reloadAsync()
			})
		})
}

// reloadAsync 拉取当前周的周计划、任务、绩效看板，以及首次登录后的基础数据。
func (a *app) reloadAsync() {
	if a.offline || a.client.token == "" {
		return
	}
	c := ui.Current()
	week := a.week.Peek()
	month := a.reportMonth.Peek()
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	needBase := len(a.plots.Peek()) == 0 || len(a.users.Peek()) == 0
	canDashboard := a.can("dashboard:view")
	canInspect := a.can("inspect:view")
	canRect := a.can("rect:view")
	canPlanView := a.can("plan:view")
	canInventory := a.can("inventory:view")
	canProcessing := a.can("processing:view")
	canTrial := a.can("trial:view")
	canSales := a.can("sales:view")
	canTraining := a.can("training:view")
	canPeople := a.can("people:view")
	canReport := a.can("report:view")
	canDining := a.can("dining:view")
	canAudit := a.can("audit:view")
	canUsers := a.can("user:manage")
	cl := a.client
	go func() {
		var (
			plots     []dto.Plot
			varieties []dto.Variety
			users     []dto.User
			err       error
		)
		if needBase {
			if plots, err = cl.Plots(); err == nil {
				if varieties, err = cl.Varieties(); err == nil {
					users, err = cl.Users()
				}
			}
			if err != nil {
				c.Post(func() { a.setNotice("加载基础数据失败："+err.Error(), true) })
				return
			}
		}
		demands, err := cl.Demands(week)
		if err != nil {
			c.Post(func() { a.setNotice("加载需求失败："+err.Error(), true) })
			return
		}
		demandSum, err := cl.DemandSummary(week)
		if err != nil {
			c.Post(func() { a.setNotice("加载周需求汇总失败："+err.Error(), true) })
			return
		}
		plans, err := cl.Plans(week)
		if err != nil {
			c.Post(func() { a.setNotice("加载周计划失败："+err.Error(), true) })
			return
		}
		tasks, err := cl.Tasks(week)
		if err != nil {
			c.Post(func() { a.setNotice("加载任务失败："+err.Error(), true) })
			return
		}
		executions, err := cl.Executions(0, week)
		if err != nil {
			c.Post(func() { a.setNotice("加载执行记录失败："+err.Error(), true) })
			return
		}
		var inspections []dto.InspectionDTO
		if canInspect {
			if inspections, err = cl.Inspections(week); err != nil {
				c.Post(func() { a.setNotice("加载检查单失败："+err.Error(), true) })
				return
			}
		}
		var rects []dto.RectificationDTO
		if canRect {
			if rects, err = cl.Rectifications(0); err != nil {
				c.Post(func() { a.setNotice("加载整改单失败："+err.Error(), true) })
				return
			}
		}
		var review *dto.WeekReviewDraft
		if canPlanView && (plans.Status == "published" || plans.Status == "closed") {
			if rd, rerr := cl.ReviewDraft(week); rerr == nil {
				review = &rd
			} else {
				c.Post(func() { a.setNotice("加载周复盘草案失败："+rerr.Error(), true) })
			}
		}
		var invBatches []dto.InventoryBatchDTO
		var procBatches []dto.ProcessingBatchDTO
		var procIssues []dto.ProcessingIssueDTO
		var trialBatches []dto.TrialBatchDTO
		var salesCustomers []dto.SalesCustomerDTO
		var salesOrders []dto.SalesOrderDTO
		var salesDeliveries []dto.SalesDeliveryDTO
		var sopDocs []dto.SOPDocumentDTO
		var trainSessions []dto.TrainingSessionDTO
		var trainAtts []dto.TrainingAttendanceDTO
		var trainStats dto.TrainingStats
		var duties []dto.StaffDutyDTO
		var handovers []dto.StaffHandoverDTO
		var warnings []dto.DisciplineWarningDTO
		var improvements []dto.ImprovementPlanDTO
		var peopleStats dto.PeopleStats
		var reportCockpit dto.ReportCockpit
		var reportWeekly dto.ReportDTO
		var reportMonthly dto.ReportDTO
		var reportSnapshots []dto.ReportSnapshotDTO
		var diningDishes []dto.DiningDishDTO
		var diningMenu []dto.DiningMenuEntryDTO
		var diningHygiene []dto.DiningHygieneDTO
		var diningPurchases []dto.DiningPurchaseDTO
		var diningReservations []dto.DiningReservationDTO
		var diningStats dto.DiningStats
		var auditPageData dto.AuditLogPage
		var auditFacets dto.AuditFacets
		var accounts []dto.User
		if canInventory {
			if invBatches, err = cl.InventoryBatches(""); err != nil {
				c.Post(func() { a.setNotice("加载库存批次失败："+err.Error(), true) })
				return
			}
		}
		if canProcessing {
			if procBatches, err = cl.ProcessingBatches(); err != nil {
				c.Post(func() { a.setNotice("加载加工批次失败："+err.Error(), true) })
				return
			}
			if procIssues, err = cl.ProcessingIssues(0); err != nil {
				c.Post(func() { a.setNotice("加载加工领用记录失败："+err.Error(), true) })
				return
			}
		}
		if canTrial {
			if trialBatches, err = cl.TrialBatches(); err != nil {
				c.Post(func() { a.setNotice("加载试种批次失败："+err.Error(), true) })
				return
			}
		}
		if canSales {
			if salesCustomers, err = cl.SalesCustomers(); err != nil {
				c.Post(func() { a.setNotice("加载客户失败："+err.Error(), true) })
				return
			}
			if salesOrders, err = cl.SalesOrders(""); err != nil {
				c.Post(func() { a.setNotice("加载销售订单失败："+err.Error(), true) })
				return
			}
			if salesDeliveries, err = cl.SalesDeliveries(0); err != nil {
				c.Post(func() { a.setNotice("加载配送记录失败："+err.Error(), true) })
				return
			}
		}
		if canTraining {
			if sopDocs, err = cl.SOPDocuments(); err != nil {
				c.Post(func() { a.setNotice("加载制度/SOP 失败："+err.Error(), true) })
				return
			}
			if trainSessions, err = cl.TrainingSessions(); err != nil {
				c.Post(func() { a.setNotice("加载培训场次失败："+err.Error(), true) })
				return
			}
			if trainAtts, err = cl.TrainingAttendances(0); err != nil {
				c.Post(func() { a.setNotice("加载培训签到失败："+err.Error(), true) })
				return
			}
			if trainStats, err = cl.TrainingStats(); err != nil {
				c.Post(func() { a.setNotice("加载培训汇总失败："+err.Error(), true) })
				return
			}
		}
		if canPeople {
			if duties, err = cl.StaffDuties(); err != nil {
				c.Post(func() { a.setNotice("加载岗位职责失败："+err.Error(), true) })
				return
			}
			if handovers, err = cl.StaffHandovers(); err != nil {
				c.Post(func() { a.setNotice("加载交接清单失败："+err.Error(), true) })
				return
			}
			if warnings, err = cl.DisciplineWarnings(); err != nil {
				c.Post(func() { a.setNotice("加载警告留痕失败："+err.Error(), true) })
				return
			}
			if improvements, err = cl.ImprovementPlans(); err != nil {
				c.Post(func() { a.setNotice("加载改进期失败："+err.Error(), true) })
				return
			}
			if peopleStats, err = cl.PeopleStats(); err != nil {
				c.Post(func() { a.setNotice("加载人员汇总失败："+err.Error(), true) })
				return
			}
		}
		if canReport {
			if reportCockpit, err = cl.ReportCockpit(week); err != nil {
				c.Post(func() { a.setNotice("加载报表驾驶舱失败："+err.Error(), true) })
				return
			}
			if reportWeekly, err = cl.ReportWeekly(week); err != nil {
				c.Post(func() { a.setNotice("加载周报失败："+err.Error(), true) })
				return
			}
			if reportMonthly, err = cl.ReportMonthly(month); err != nil {
				c.Post(func() { a.setNotice("加载月报失败："+err.Error(), true) })
				return
			}
			if reportSnapshots, err = cl.ReportSnapshots("", 20); err != nil {
				c.Post(func() { a.setNotice("加载报表快照失败："+err.Error(), true) })
				return
			}
		}
		if canDining {
			today := time.Now().Format("2006-01-02")
			if diningDishes, err = cl.DiningDishes(); err != nil {
				c.Post(func() { a.setNotice("加载菜品失败："+err.Error(), true) })
				return
			}
			if diningMenu, err = cl.DiningMenu(today); err != nil {
				c.Post(func() { a.setNotice("加载当日菜单失败："+err.Error(), true) })
				return
			}
			if diningHygiene, err = cl.DiningHygiene(); err != nil {
				c.Post(func() { a.setNotice("加载卫生检查失败："+err.Error(), true) })
				return
			}
			if diningPurchases, err = cl.DiningPurchases(); err != nil {
				c.Post(func() { a.setNotice("加载餐饮采购失败："+err.Error(), true) })
				return
			}
			if diningReservations, err = cl.DiningReservations("", ""); err != nil {
				c.Post(func() { a.setNotice("加载预订失败："+err.Error(), true) })
				return
			}
			if diningStats, err = cl.DiningStats(); err != nil {
				c.Post(func() { a.setNotice("加载餐饮汇总失败："+err.Error(), true) })
				return
			}
		}
		if canAudit {
			auditPageNo := a.auditPage.Peek()
			if auditPageNo < 1 {
				auditPageNo = 1
			}
			action, entity, userID, from, to, keyword := a.auditAction.Peek(), a.auditEntity.Peek(), a.auditUser.Peek(), a.auditFrom.Peek(), a.auditTo.Peek(), a.auditKeyword.Peek()
			if auditPageData, err = cl.AuditLogs(action, entity, userID, from, to, keyword, auditPageNo, auditPageSize); err != nil {
				c.Post(func() { a.setNotice("加载审计日志失败："+err.Error(), true) })
				return
			}
			if auditFacets, err = cl.AuditFacets(); err != nil {
				c.Post(func() { a.setNotice("加载审计筛选项失败："+err.Error(), true) })
				return
			}
		}
		if canUsers {
			if accounts, err = cl.UsersAll(); err != nil {
				c.Post(func() { a.setNotice("加载账号列表失败："+err.Error(), true) })
				return
			}
		}
		var sum dto.DashboardSummary
		var breakdown dto.PerformanceBreakdown
		if canDashboard {
			if sum, err = cl.Summary(week); err != nil {
				c.Post(func() { a.setNotice("加载绩效看板失败："+err.Error(), true) })
				return
			}
			if breakdown, err = cl.Breakdown(week); err != nil {
				c.Post(func() { a.setNotice("加载绩效明细失败："+err.Error(), true) })
				return
			}
		}
		c.Post(func() {
			if a.token.Peek() == "" || a.week.Peek() != week {
				return
			}
			if needBase {
				a.plots.Set(plots)
				a.varieties.Set(varieties)
				a.users.Set(users)
				a.ensureTaskDefaults(users)
				a.ensureRectDefaults(users)
			}
			a.demands.Set(demands)
			a.demandSummary.Set(&demandSum)
			a.demandSummaryItems.Set(demandSum.Items)
			if a.dfVariety.Peek() == "" && len(a.varieties.Peek()) > 0 {
				a.dfVariety.Set(strconv.FormatInt(a.varieties.Peek()[0].ID, 10))
			}
			a.plans.Set(plans.Rows)
			a.planData.Set(&plans)
			a.planSupply.Set(plans.Supply)
			a.reviewDraft.Set(review)
			a.ensurePlanDefaults(false)
			a.tasks.Set(tasks)
			a.executions.Set(executions)
			a.inspections.Set(inspections)
			a.rectifications.Set(rects)
			a.invBatches.Set(invBatches)
			a.procBatches.Set(procBatches)
			a.procIssues.Set(procIssues)
			a.trialBatches.Set(trialBatches)
			a.salesCustomers.Set(salesCustomers)
			a.salesOrders.Set(salesOrders)
			a.salesDeliveries.Set(salesDeliveries)
			if canTraining {
				a.sopDocs.Set(sopDocs)
				a.trainSessions.Set(trainSessions)
				a.trainAtts.Set(trainAtts)
				st := trainStats
				a.trainStats.Set(&st)
				if a.trSOP.Peek() == "" && len(sopDocs) > 0 {
					a.trSOP.Set(strconv.FormatInt(sopDocs[0].ID, 10))
				}
				if a.taSession.Peek() == "" && len(trainSessions) > 0 {
					a.taSession.Set(strconv.FormatInt(trainSessions[0].ID, 10))
				}
				if a.taUser.Peek() == "" && len(users) > 0 {
					a.taUser.Set(strconv.FormatInt(users[0].ID, 10))
				}
			}
			if canPeople {
				a.duties.Set(duties)
				a.handovers.Set(handovers)
				a.warnings.Set(warnings)
				a.improvements.Set(improvements)
				ps := peopleStats
				a.peopleStats.Set(&ps)
				if a.pdUser.Peek() == "" && len(users) > 0 {
					a.pdUser.Set(strconv.FormatInt(users[0].ID, 10))
				}
				if a.phFrom.Peek() == "" && len(users) > 0 {
					a.phFrom.Set(strconv.FormatInt(users[0].ID, 10))
				}
				if a.phTo.Peek() == "" && len(users) > 1 {
					a.phTo.Set(strconv.FormatInt(users[1].ID, 10))
				}
				if a.pwUser.Peek() == "" && len(users) > 0 {
					a.pwUser.Set(strconv.FormatInt(users[0].ID, 10))
				}
				if a.piWarning.Peek() == "" && len(warnings) > 0 {
					a.piWarning.Set(strconv.FormatInt(warnings[0].ID, 10))
				}
			}
			if canReport {
				cp := reportCockpit
				a.reportCockpit.Set(&cp)
				a.reportTrend.Set(cp.Trend)
				wk := reportWeekly
				a.reportWeekly.Set(&wk)
				a.reportWeek.Set(week)
				mo := reportMonthly
				a.reportMonthly.Set(&mo)
				a.reportSnapshots.Set(reportSnapshots)
			} else {
				a.reportCockpit.Set(nil)
				a.reportTrend.Set(nil)
				a.reportWeekly.Set(nil)
				a.reportMonthly.Set(nil)
				a.reportSnapshots.Set(nil)
			}
			if canDining {
				a.diningDishes.Set(diningDishes)
				a.diningMenu.Set(diningMenu)
				a.diningHygiene.Set(diningHygiene)
				a.diningPurchases.Set(diningPurchases)
				a.diningReservations.Set(diningReservations)
				ds := diningStats
				a.diningStats.Set(&ds)
				if a.dmDish.Peek() == "" && len(diningDishes) > 0 {
					a.dmDish.Set(strconv.FormatInt(diningDishes[0].ID, 10))
				}
			} else {
				a.diningDishes.Set(nil)
				a.diningMenu.Set(nil)
				a.diningHygiene.Set(nil)
				a.diningPurchases.Set(nil)
				a.diningReservations.Set(nil)
				a.diningStats.Set(nil)
			}
			if canAudit {
				af := auditFacets
				a.auditFacets.Set(&af)
				a.auditLogs.Set(auditPageData.Items)
				a.auditTotal.Set(int(auditPageData.Total))
				a.auditPages.Set(auditPageData.Pages)
				a.auditPage.Set(auditPageData.Page)
			} else {
				a.auditFacets.Set(nil)
				a.auditLogs.Set(nil)
				a.auditTotal.Set(0)
				a.auditPages.Set(0)
				a.auditPage.Set(1)
			}
			if canUsers {
				a.accounts.Set(accounts)
				a.ensureUserDefaults(accounts)
			} else {
				a.accounts.Set(nil)
			}
			if a.soCustomer.Peek() == "" && len(salesCustomers) > 0 {
				a.soCustomer.Set(strconv.FormatInt(salesCustomers[0].ID, 10))
			}
			if a.soVariety.Peek() == "" && len(a.varieties.Peek()) > 0 {
				a.soVariety.Set(strconv.FormatInt(a.varieties.Peek()[0].ID, 10))
			}
			if a.soBatch.Peek() == "" {
				for _, b := range invBatches {
					if b.Kind == "produce" {
						a.soBatch.Set(strconv.FormatInt(b.ID, 10))
						break
					}
				}
			}
			if canDashboard {
				a.dashboard.Set(&sum)
				a.breakdown.Set(&breakdown)
				a.perfByUser.Set(breakdown.ByUser)
				a.perfByPlot.Set(breakdown.ByPlot)
				a.perfByVariety.Set(breakdown.ByVariety)
			} else {
				a.dashboard.Set(nil)
				a.breakdown.Set(nil)
				a.perfByUser.Set(nil)
				a.perfByPlot.Set(nil)
				a.perfByVariety.Set(nil)
			}
			a.updatedAt.Set(time.Now().Format("15:04:05"))
		})
	}()
}

func (a *app) ensureTaskDefaults(users []dto.User) {
	if a.tfAssignee.Peek() != "" {
		return
	}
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
	a.tfAssignee.Set(pick)
}

// submitTask 校验任务表单并调用创建接口（带 Idempotency-Key）。
func (a *app) submitTask() {
	if a.busy.Peek() {
		return
	}
	title := strings.TrimSpace(a.tfTitle.Peek())
	due := strings.TrimSpace(a.tfDue.Peek())
	assigneeID, _ := strconv.ParseInt(a.tfAssignee.Peek(), 10, 64)
	if title == "" {
		a.setNotice("请填写任务标题", true)
		return
	}
	if assigneeID <= 0 {
		a.setNotice("请选择责任人", true)
		return
	}
	if _, err := time.Parse("2006-01-02", due); err != nil {
		a.setNotice("截止日期格式应为 YYYY-MM-DD", true)
		return
	}
	req := dto.CreateTaskRequest{
		Title: title, TaskType: a.tfType.Peek(), AssigneeID: assigneeID,
		DueDate: due, Note: strings.TrimSpace(a.tfNote.Peek()),
	}
	if v := a.tfPlan.Peek(); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			req.PlanID = &id
		}
	}
	if v := a.tfChecker.Peek(); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			req.CheckerID = &id
		}
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	// 同一内容在表单未变时复用幂等键，防止重复点击重复建单。
	key := fmt.Sprintf("task-%s-%d", due, time.Now().UnixNano())
	go func() {
		created, err := cl.CreateTask(req, key)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("创建任务失败："+err.Error(), true)
				return
			}
			a.setNotice(fmt.Sprintf("任务已创建：#%d %s", created.ID, created.Title), false)
			a.tfTitle.Set("")
			a.tfNote.Set("")
			a.reloadAsync()
		})
	}()
}
