// Package dto 定义前后端共享的请求/响应结构体。
package dto

import "time"

// APIResponse 是统一响应包裹。
type APIResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type User struct {
	ID          int64    `json:"id"`
	Username    string   `json:"username"`
	DisplayName string   `json:"display_name"`
	Role        string   `json:"role"`
	Perms       []string `json:"perms,omitempty"`
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      User      `json:"user"`
}

type Plot struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Zone      string  `json:"zone"`
	AreaMu    float64 `json:"area_mu"`
	OwnerID   *int64  `json:"owner_id,omitempty"`
	OwnerName string  `json:"owner_name"`
}

type Variety struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Category      string  `json:"category"`
	Tier          string  `json:"tier"`
	SafetyStockKg float64 `json:"safety_stock_kg"`
	Unit          string  `json:"unit"`
}

// PlanRow 是周滚动计划明细的一行；行级不再携带需求与供应状态（由周×品种的供需对比 SupplyRow 表达）。
type PlanRow struct {
	ID                int64    `json:"id"`
	Week              string   `json:"week"`
	PlotID            int64    `json:"plot_id"`
	PlotName          string   `json:"plot_name"`
	VarietyID         int64    `json:"variety_id"`
	VarietyName       string   `json:"variety_name"`
	Category          string   `json:"category"`
	Tier              string   `json:"tier"`
	AreaMu            float64  `json:"area_mu"`
	SowDate           string   `json:"sow_date"`
	TransplantDate    string   `json:"transplant_date"`
	HarvestStart      string   `json:"harvest_start"`
	HarvestEnd        string   `json:"harvest_end"`
	HarvestWindow     string   `json:"harvest_window"`
	OwnerUserID       *int64   `json:"owner_user_id,omitempty"`
	OwnerName         string   `json:"owner_name"`
	ExpectedHarvestKg float64  `json:"expected_harvest_kg"`
	ActualHarvestKg   *float64 `json:"actual_harvest_kg,omitempty"`
	Destination       string   `json:"destination"`
	Version           int      `json:"version"`
}

// DemandDrift 描述已发布周的需求漂移：快照值 vs M1 当前值，以及安全库存变化。
type DemandDrift struct {
	VarietyID          int64   `json:"variety_id"`
	VarietyName        string  `json:"variety_name"`
	SnapshotKg         float64 `json:"snapshot_kg"`
	LiveKg             float64 `json:"live_kg"`
	DeltaKg            float64 `json:"delta_kg"`
	SafetyStockDeltaKg float64 `json:"safety_stock_delta_kg"`
}

// DemandRef 描述周计划的需求引用方式（草稿=实时 M1 汇总；已发布=发布快照）与漂移状态。
type DemandRef struct {
	Mode       string        `json:"mode"` // live | snapshot
	CapturedAt *time.Time    `json:"captured_at,omitempty"`
	HasDrift   bool          `json:"has_drift"`
	Drift      []DemandDrift `json:"drift"`
}

// SupplyRow 是「周 × 品种」的供需对比行，Status 取值 ok / risk / shortage。
type SupplyRow struct {
	VarietyID        int64    `json:"variety_id"`
	VarietyName      string   `json:"variety_name"`
	Category         string   `json:"category"`
	Tier             string   `json:"tier"`
	DemandKg         float64  `json:"demand_kg"`
	SalesKg          float64  `json:"sales_kg"`
	ProcessingKg     float64  `json:"processing_kg"`
	DiningKg         float64  `json:"dining_kg"`
	OtherKg          float64  `json:"other_kg"`
	SafetyStockKg    float64  `json:"safety_stock_kg"`
	PlannedHarvestKg float64  `json:"planned_harvest_kg"`
	ActualHarvestKg  float64  `json:"actual_harvest_kg"`
	SupplyKg         float64  `json:"supply_kg"`
	ShortageKg       float64  `json:"shortage_kg"`
	Status           string   `json:"status"`
	Flags            []string `json:"flags"`
	LiveDemandKg     float64  `json:"live_demand_kg"`
}

// WeeklyPlans 是某一周的周滚动计划聚合：周状态、需求引用、品种供需对比与计划行明细。
type WeeklyPlans struct {
	Week      string      `json:"week"`
	Status    string      `json:"status"`
	Version   int         `json:"version"`
	DemandRef DemandRef   `json:"demand_ref"`
	Supply    []SupplyRow `json:"supply"`
	Rows      []PlanRow   `json:"rows"`
}

// PlanRowRequest 是新增计划行的请求体。
type PlanRowRequest struct {
	Week              string  `json:"week"`
	PlotID            int64   `json:"plot_id"`
	VarietyID         int64   `json:"variety_id"`
	AreaMu            float64 `json:"area_mu"`
	SowDate           string  `json:"sow_date"`
	TransplantDate    string  `json:"transplant_date"`
	HarvestStart      string  `json:"harvest_start"`
	HarvestEnd        string  `json:"harvest_end"`
	OwnerUserID       *int64  `json:"owner_user_id,omitempty"`
	ExpectedHarvestKg float64 `json:"expected_harvest_kg"`
	Destination       string  `json:"destination"`
}

// UpdatePlanRowRequest 是修改计划行的请求体（字段可选）。
type UpdatePlanRowRequest struct {
	PlotID            *int64   `json:"plot_id,omitempty"`
	VarietyID         *int64   `json:"variety_id,omitempty"`
	AreaMu            *float64 `json:"area_mu,omitempty"`
	SowDate           *string  `json:"sow_date,omitempty"`
	TransplantDate    *string  `json:"transplant_date,omitempty"`
	HarvestStart      *string  `json:"harvest_start,omitempty"`
	HarvestEnd        *string  `json:"harvest_end,omitempty"`
	OwnerUserID       *int64   `json:"owner_user_id,omitempty"`
	ExpectedHarvestKg *float64 `json:"expected_harvest_kg,omitempty"`
	Destination       *string  `json:"destination,omitempty"`
}

// PlanWeekActionRequest 是发布/撤回/刷新需求快照的请求体，version 用于乐观锁校验。
type PlanWeekActionRequest struct {
	Version int `json:"version"`
}

// PublishResult 是发布周计划的返回结果。
type PublishResult struct {
	Week             string   `json:"week"`
	Status           string   `json:"status"`
	Version          int      `json:"version"`
	GeneratedTaskIDs []int64  `json:"generated_task_ids"`
	SkippedTasks     int      `json:"skipped_tasks"`
	Warnings         []string `json:"warnings"`
}

// PlanWeekResult 是撤回发布/刷新需求快照的返回结果。
type PlanWeekResult struct {
	Week      string     `json:"week"`
	Status    string     `json:"status"`
	Version   int        `json:"version"`
	DemandRef *DemandRef `json:"demand_ref,omitempty"`
	Warnings  []string   `json:"warnings,omitempty"`
}

// DemandEntryDTO 是一条需求简表记录（M1）。
type DemandEntryDTO struct {
	ID            int64     `json:"id"`
	Week          string    `json:"week"`
	Source        string    `json:"source"`
	SourceLabel   string    `json:"source_label"`
	VarietyID     int64     `json:"variety_id"`
	VarietyName   string    `json:"variety_name"`
	Category      string    `json:"category"`
	Tier          string    `json:"tier"`
	QuantityKg    float64   `json:"quantity_kg"`
	Note          string    `json:"note"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
}

// DemandSummaryItem 是某品种的周需求汇总（按来源拆分）。
type DemandSummaryItem struct {
	VarietyID    int64   `json:"variety_id"`
	VarietyName  string  `json:"variety_name"`
	Category     string  `json:"category"`
	Tier         string  `json:"tier"`
	SalesKg      float64 `json:"sales_kg"`
	ProcessingKg float64 `json:"processing_kg"`
	DiningKg     float64 `json:"dining_kg"`
	OtherKg      float64 `json:"other_kg"`
	DemandKg     float64 `json:"demand_kg"`
}

// DemandSummary 是周需求汇总，供 M2 排产引用；不直接修改种植计划。
type DemandSummary struct {
	Week        string              `json:"week"`
	Items       []DemandSummaryItem `json:"items"`
	TotalKg     float64             `json:"total_kg"`
	EntryCount  int                 `json:"entry_count"`
	GeneratedAt time.Time           `json:"generated_at"`
}

// CreateDemandRequest 是需求简表录入请求体。
type CreateDemandRequest struct {
	Week       string  `json:"week"`
	Source     string  `json:"source"`
	VarietyID  int64   `json:"variety_id"`
	QuantityKg float64 `json:"quantity_kg"`
	Note       string  `json:"note,omitempty"`
}

// UpdateDemandRequest 是需求记录修改请求体（字段可选）。
type UpdateDemandRequest struct {
	Source     *string  `json:"source,omitempty"`
	VarietyID  *int64   `json:"variety_id,omitempty"`
	QuantityKg *float64 `json:"quantity_kg,omitempty"`
	Note       *string  `json:"note,omitempty"`
}

// TaskDTO 是任务单的读取模型。
type TaskDTO struct {
	ID                int64      `json:"id"`
	PlanID            *int64     `json:"plan_id,omitempty"`
	Title             string     `json:"title"`
	TaskType          string     `json:"task_type"`
	AssigneeID        int64      `json:"assignee_id"`
	AssigneeName      string     `json:"assignee_name"`
	CheckerID         *int64     `json:"checker_id,omitempty"`
	CheckerName       string     `json:"checker_name"`
	DueDate           string     `json:"due_date"`
	Status            string     `json:"status"`
	Overdue           bool       `json:"overdue"`
	CompletedAt       *time.Time `json:"completed_at,omitempty"`
	Note              string     `json:"note"`
	ExecutionCount    int        `json:"execution_count"`
	LastExecutionDate string     `json:"last_execution_date"`
	ExecutedKg        float64    `json:"executed_kg"`
	CreatedAt         time.Time  `json:"created_at"`
}

// CreateTaskRequest 是任务表单的提交体。
type CreateTaskRequest struct {
	PlanID     *int64 `json:"plan_id,omitempty"`
	Title      string `json:"title"`
	TaskType   string `json:"task_type"`
	AssigneeID int64  `json:"assignee_id"`
	CheckerID  *int64 `json:"checker_id,omitempty"`
	DueDate    string `json:"due_date"`
	Note       string `json:"note,omitempty"`
}

// TaskStatusRequest 是任务状态流转（开始执行/完成/重新打开）的请求体。
type TaskStatusRequest struct {
	Status string `json:"status"`
}

// ExecutionRecordDTO 是执行记录的读取模型（含任务标题、执行人等展示字段）。
type ExecutionRecordDTO struct {
	ID             int64     `json:"id"`
	TaskID         int64     `json:"task_id"`
	TaskTitle      string    `json:"task_title"`
	TaskType       string    `json:"task_type"`
	TaskStatus     string    `json:"task_status"`
	BatchCode      string    `json:"batch_code"`
	InputItems     string    `json:"input_items"`
	Photos         []string  `json:"photos"`
	Abnormal       string    `json:"abnormal"`
	WorkDate       string    `json:"work_date"`
	QuantityKg     float64   `json:"quantity_kg"`
	RecordedBy     int64     `json:"recorded_by"`
	RecordedByName string    `json:"recorded_by_name"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	Version        int       `json:"version"`
}

// CreateExecutionRequest 是填报执行记录的请求体（批次码留空时服务端自动生成）。
type CreateExecutionRequest struct {
	BatchCode  string   `json:"batch_code,omitempty"`
	InputItems string   `json:"input_items,omitempty"`
	Photos     []string `json:"photos,omitempty"`
	Abnormal   string   `json:"abnormal,omitempty"`
	WorkDate   string   `json:"work_date,omitempty"`
	QuantityKg float64  `json:"quantity_kg"`
}

// UpdateExecutionRequest 是修改执行记录的请求体（字段可选）。
type UpdateExecutionRequest struct {
	BatchCode  *string   `json:"batch_code,omitempty"`
	InputItems *string   `json:"input_items,omitempty"`
	Photos     *[]string `json:"photos,omitempty"`
	Abnormal   *string   `json:"abnormal,omitempty"`
	WorkDate   *string   `json:"work_date,omitempty"`
	QuantityKg *float64  `json:"quantity_kg,omitempty"`
}

// UploadResult 是图片上传成功后的元数据。
type UploadResult struct {
	URL       string `json:"url"`
	Name      string `json:"name"`
	Mime      string `json:"mime"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}

// InspectionItemDTO 是检查单下的一个检查项；异常项可关联一张整改单。
type InspectionItemDTO struct {
	ID                  int64  `json:"id"`
	Seq                 int    `json:"seq"`
	Name                string `json:"name"`
	Result              string `json:"result"` // pass | fail | na
	Remark              string `json:"remark"`
	RectificationID     *int64 `json:"rectification_id,omitempty"`
	RectificationStatus string `json:"rectification_status,omitempty"`
}

// InspectionDTO 是检查单的读取模型（含检查项、异常统计与整改汇总）。
type InspectionDTO struct {
	ID             int64               `json:"id"`
	CheckDate      string              `json:"check_date"`
	CheckType      string              `json:"check_type"` // daily | weekly
	Title          string              `json:"title"`
	PlotID         *int64              `json:"plot_id,omitempty"`
	PlotName       string              `json:"plot_name"`
	TaskID         *int64              `json:"task_id,omitempty"`
	TaskTitle      string              `json:"task_title"`
	TargetUserID   *int64              `json:"target_user_id,omitempty"`
	TargetUserName string              `json:"target_user_name"`
	InspectorID    int64               `json:"inspector_id"`
	InspectorName  string              `json:"inspector_name"`
	Status         string              `json:"status"` // open | closed
	Note           string              `json:"note"`
	Photos         []string            `json:"photos"`
	ItemCount      int                 `json:"item_count"`
	FailCount      int                 `json:"fail_count"`
	RectTotal      int                 `json:"rect_total"`
	RectClosed     int                 `json:"rect_closed"`
	RectOverdue    int                 `json:"rect_overdue"`
	Items          []InspectionItemDTO `json:"items"`
	CreatedAt      time.Time           `json:"created_at"`
	UpdatedAt      time.Time           `json:"updated_at"`
	Version        int                 `json:"version"`
}

// InspectionItemRequest 是检查项的录入口径。
type InspectionItemRequest struct {
	Name   string `json:"name"`
	Result string `json:"result"`
	Remark string `json:"remark,omitempty"`
}

// CreateInspectionRequest 是新建检查单的请求体（日检/周检预设检查项由客户端提交为 items）。
type CreateInspectionRequest struct {
	CheckDate    string                  `json:"check_date,omitempty"`
	CheckType    string                  `json:"check_type"`
	Title        string                  `json:"title"`
	PlotID       *int64                  `json:"plot_id,omitempty"`
	TaskID       *int64                  `json:"task_id,omitempty"`
	TargetUserID *int64                  `json:"target_user_id,omitempty"`
	Note         string                  `json:"note,omitempty"`
	Photos       []string                `json:"photos,omitempty"`
	Items        []InspectionItemRequest `json:"items"`
}

// UpdateInspectionRequest 是修改检查单的请求体（仅标题、说明与照片）。
type UpdateInspectionRequest struct {
	Title  *string   `json:"title,omitempty"`
	Note   *string   `json:"note,omitempty"`
	Photos *[]string `json:"photos,omitempty"`
}

// RectificationDTO 是整改单的读取模型。
type RectificationDTO struct {
	ID              int64      `json:"id"`
	InspectionID    int64      `json:"inspection_id"`
	InspectionTitle string     `json:"inspection_title"`
	CheckType       string     `json:"check_type"`
	CheckDate       string     `json:"check_date"`
	ItemID          *int64     `json:"item_id,omitempty"`
	ItemName        string     `json:"item_name"`
	Title           string     `json:"title"`
	Issue           string     `json:"issue"`
	Requirement     string     `json:"requirement"`
	Photos          []string   `json:"photos"`
	AssigneeID      int64      `json:"assignee_id"`
	AssigneeName    string     `json:"assignee_name"`
	ReviewerID      int64      `json:"reviewer_id"`
	ReviewerName    string     `json:"reviewer_name"`
	DueDate         string     `json:"due_date"`
	Status          string     `json:"status"` // pending | submitted | closed
	Overdue         bool       `json:"overdue"`
	Escalated       bool       `json:"escalated"`
	EscalatedBy     *int64     `json:"escalated_by,omitempty"`
	EscalatedByName string     `json:"escalated_by_name"`
	EscalatedAt     *time.Time `json:"escalated_at,omitempty"`
	EscalateNote    string     `json:"escalate_note"`
	RectifyNote     string     `json:"rectify_note"`
	RectifyPhotos   []string   `json:"rectify_photos"`
	RectifiedBy     *int64     `json:"rectified_by,omitempty"`
	RectifiedByName string     `json:"rectified_by_name"`
	RectifiedAt     *time.Time `json:"rectified_at,omitempty"`
	ReviewedBy      *int64     `json:"reviewed_by,omitempty"`
	ReviewedByName  string     `json:"reviewed_by_name"`
	ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
	ReviewNote      string     `json:"review_note"`
	CreatedBy       *int64     `json:"created_by,omitempty"`
	CreatedByName   string     `json:"created_by_name"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	Version         int        `json:"version"`
}

// CreateRectificationRequest 是下发整改单的请求体；复查人留空时默认取检查单检查人。
type CreateRectificationRequest struct {
	InspectionID int64    `json:"inspection_id"`
	ItemID       *int64   `json:"item_id,omitempty"`
	Title        string   `json:"title"`
	Issue        string   `json:"issue,omitempty"`
	Requirement  string   `json:"requirement,omitempty"`
	Photos       []string `json:"photos,omitempty"`
	AssigneeID   int64    `json:"assignee_id"`
	ReviewerID   *int64   `json:"reviewer_id,omitempty"`
	DueDate      string   `json:"due_date"`
}

// RectifyRequest 是整改责任人提交整改的请求体。
type RectifyRequest struct {
	RectifyNote   string   `json:"rectify_note"`
	RectifyPhotos []string `json:"rectify_photos,omitempty"`
}

// ReviewRequest 是复查人复检销项/退回整改的请求体。
type ReviewRequest struct {
	Approved   bool   `json:"approved"`
	ReviewNote string `json:"review_note,omitempty"`
}

// EscalateRequest 是异常升级督办的请求体。
type EscalateRequest struct {
	Note string `json:"note,omitempty"`
}

// DashboardSummary 是绩效看板的只读汇总，全部由业务数据实时计算。
type DashboardSummary struct {
	Week             string    `json:"week"`
	LeafSupplyRate   float64   `json:"leaf_supply_rate"`
	LeafItems        int       `json:"leaf_items"`
	LeafMet          int       `json:"leaf_met"`
	ShortageCount    int       `json:"shortage_count"`
	TaskOnTimeRate   float64   `json:"task_on_time_rate"`
	TasksTotal       int       `json:"tasks_total"`
	TasksDone        int       `json:"tasks_done"`
	TasksOverdue     int       `json:"tasks_overdue"`
	ExecRecordRate   float64   `json:"exec_record_rate"`
	RectOnTimeRate   float64   `json:"rect_on_time_rate"`
	RectTotal        int       `json:"rect_total"`
	RectClosed       int       `json:"rect_closed"`
	RectOpen         int       `json:"rect_open"`
	RectSubmitted    int       `json:"rect_submitted"`
	RectOverdue      int       `json:"rect_overdue"`
	LossRate         *float64  `json:"loss_rate"`
	QualityPassRate  *float64  `json:"quality_pass_rate"`
	TrialSuccessRate *float64  `json:"trial_success_rate"`
	Warnings         []string  `json:"warnings"`
	GeneratedAt      time.Time `json:"generated_at"`
}

// PerformanceDetail 是 M5 绩效明细的一行，按人/地块/品种维度聚合，全部只读业务数据。
type PerformanceDetail struct {
	DimID          int64   `json:"dim_id"`
	DimName        string  `json:"dim_name"`
	TasksTotal     int     `json:"tasks_total"`
	TasksDone      int     `json:"tasks_done"`
	TasksOverdue   int     `json:"tasks_overdue"`
	TaskOnTimeRate float64 `json:"task_on_time_rate"`
	ExecRecordRate float64 `json:"exec_record_rate"`
	ExecKg         float64 `json:"exec_kg"`
	RectTotal      int     `json:"rect_total"`
	RectClosed     int     `json:"rect_closed"`
	RectOnTimeRate float64 `json:"rect_on_time_rate"`
	// 供应口径仅品种维度填写，其余维度为 nil。
	DemandKg     *float64 `json:"demand_kg,omitempty"`
	ExpectedKg   *float64 `json:"expected_kg,omitempty"`
	SupplyKg     *float64 `json:"supply_kg,omitempty"`
	ShortageKg   *float64 `json:"shortage_kg,omitempty"`
	SupplyStatus string   `json:"supply_status,omitempty"`
}

// PerformanceBreakdown 是 M5 按人/地块/品种的绩效明细，供看板下钻。
type PerformanceBreakdown struct {
	Week      string              `json:"week"`
	ByUser    []PerformanceDetail `json:"by_user"`
	ByPlot    []PerformanceDetail `json:"by_plot"`
	ByVariety []PerformanceDetail `json:"by_variety"`
	// 损耗率/质量合格率/试种成功率依赖 M6/M8/M11（P1），此处保留空值口径。
	LossRate         *float64  `json:"loss_rate"`
	QualityPassRate  *float64  `json:"quality_pass_rate"`
	TrialSuccessRate *float64  `json:"trial_success_rate"`
	GeneratedAt      time.Time `json:"generated_at"`
}

// ReviewHarvest 是周复盘汇总中的一条计划行采收确认：实际值优先，管理者可覆盖。
type ReviewHarvest struct {
	PlanID       int64    `json:"plan_id"`
	PlotName     string   `json:"plot_name"`
	VarietyName  string   `json:"variety_name"`
	ExpectedKg   float64  `json:"expected_kg"`
	AutoActualKg *float64 `json:"auto_actual_kg,omitempty"`
	ConfirmedKg  *float64 `json:"confirmed_kg,omitempty"`
	SuggestedKg  float64  `json:"suggested_kg"`
}

// WeekReviewDraft 是周复盘草案：汇总 M1-M5 当周数据，只读实时计算。
type WeekReviewDraft struct {
	Week           string          `json:"week"`
	WeekStatus     string          `json:"week_status"`
	Version        int             `json:"version"`
	Reviewed       bool            `json:"reviewed"`
	ReviewedAt     *time.Time      `json:"reviewed_at,omitempty"`
	Decisions      string          `json:"decisions"`
	DemandRef      DemandRef       `json:"demand_ref"`
	Supply         []SupplyRow     `json:"supply"`
	Harvests       []ReviewHarvest `json:"harvests"`
	TasksTotal     int             `json:"tasks_total"`
	TasksDone      int             `json:"tasks_done"`
	TasksOverdue   int             `json:"tasks_overdue"`
	TaskOnTimeRate float64         `json:"task_on_time_rate"`
	ExecRecordRate float64         `json:"exec_record_rate"`
	RectTotal      int             `json:"rect_total"`
	RectClosed     int             `json:"rect_closed"`
	RectOverdue    int             `json:"rect_overdue"`
	RectOnTimeRate float64         `json:"rect_on_time_rate"`
	Warnings       []string        `json:"warnings"`
	GeneratedAt    time.Time       `json:"generated_at"`
}

// HarvestConfirm 是周复盘提交时对单条计划行实际采收量的确认/覆盖（kg）。
type HarvestConfirm struct {
	PlanID int64   `json:"plan_id"`
	Kg     float64 `json:"kg"`
}

// WeekReviewSubmitRequest 是提交周复盘的请求体；version 为周计划乐观锁，harvest_confirms 回写 M2。
type WeekReviewSubmitRequest struct {
	Version         int              `json:"version"`
	Decisions       string           `json:"decisions,omitempty"`
	HarvestConfirms []HarvestConfirm `json:"harvest_confirms,omitempty"`
}

// WeekReviewResult 是提交周复盘的返回结果。
type WeekReviewResult struct {
	Week          string    `json:"week"`
	Status        string    `json:"status"`
	Version       int       `json:"version"`
	ReviewedAt    time.Time `json:"reviewed_at"`
	ConfirmedRows int       `json:"confirmed_rows"`
	Warnings      []string  `json:"warnings"`
}
