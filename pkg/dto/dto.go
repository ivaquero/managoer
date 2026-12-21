// Package dto 定义前后端共享的请求/响应结构体。
package dto

import (
	"encoding/json"
	"fmt"
	"time"
)

// APIResponse 是统一响应包裹。
type APIResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type User struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at,omitempty"`
	Perms       []string  `json:"perms,omitempty"`
}

// CreateUserRequest 是运营增强：新建账号请求。
type CreateUserRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	Password    string `json:"password"`
}

// UpdateUserRequest 是账号资料/角色/启停用的可选更新字段。
type UpdateUserRequest struct {
	DisplayName *string `json:"display_name"`
	Role        *string `json:"role"`
	Active      *bool   `json:"active"`
}

// ResetPasswordRequest 是管理员重置账号密码请求。
type ResetPasswordRequest struct {
	Password string `json:"password"`
}

// ChangePasswordRequest 是当前登录用户自助修改密码请求。
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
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

// ===== M6 库存与采购（P1）=====

// InventoryBatchDTO 是库存批次：农产品/农资统一批次，带当前结存。
type InventoryBatchDTO struct {
	ID          int64     `json:"id"`
	BatchCode   string    `json:"batch_code"`
	Kind        string    `json:"kind"`
	VarietyID   *int64    `json:"variety_id,omitempty"`
	VarietyName string    `json:"variety_name,omitempty"`
	Name        string    `json:"name"`
	Source      string    `json:"source"`
	Unit        string    `json:"unit"`
	InKg        float64   `json:"in_kg"`
	OutKg       float64   `json:"out_kg"`
	LossKg      float64   `json:"loss_kg"`
	BalanceKg   float64   `json:"balance_kg"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
}

// InventoryMovementDTO 是出入库流水。
type InventoryMovementDTO struct {
	ID           int64     `json:"id"`
	BatchID      int64     `json:"batch_id"`
	MovementType string    `json:"movement_type"`
	Quantity     float64   `json:"quantity"`
	HappenedAt   time.Time `json:"happened_at"`
	RefType      string    `json:"ref_type"`
	RefID        *int64    `json:"ref_id,omitempty"`
	OperatorID   *int64    `json:"operator_id,omitempty"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"created_at"`
}

// CreateInventoryBatchRequest 新建库存批次。
type CreateInventoryBatchRequest struct {
	BatchCode string `json:"batch_code"`
	Kind      string `json:"kind,omitempty"`
	VarietyID *int64 `json:"variety_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Source    string `json:"source,omitempty"`
	Unit      string `json:"unit,omitempty"`
	Note      string `json:"note,omitempty"`
}

// CreateInventoryMovementRequest 登记出入库流水；negative 由 movement_type 决定。
type CreateInventoryMovementRequest struct {
	BatchID      int64   `json:"batch_id"`
	MovementType string  `json:"movement_type"`
	Quantity     float64 `json:"quantity"`
	HappenedAt   string  `json:"happened_at,omitempty"`
	RefType      string  `json:"ref_type,omitempty"`
	RefID        *int64  `json:"ref_id,omitempty"`
	Note         string  `json:"note,omitempty"`
}

// ===== M8 加工管理（P1）=====

// ProcessingBatchDTO 是加工批次：领用库存、产出、质检与成本。
type ProcessingBatchDTO struct {
	ID            int64      `json:"id"`
	BatchCode     string     `json:"batch_code"`
	Title         string     `json:"title"`
	VarietyID     *int64     `json:"variety_id,omitempty"`
	VarietyName   string     `json:"variety_name,omitempty"`
	SourceBatchID *int64     `json:"source_batch_id,omitempty"`
	InputKg       float64    `json:"input_kg"`
	IssuedKg      float64    `json:"issued_kg"` // 已领用总量（Σ processing_issues），与 input_kg 口径一致
	OutputKg      float64    `json:"output_kg"`
	YieldRate     float64    `json:"yield_rate"`
	CheckResult   string     `json:"check_result"`
	CheckNote     string     `json:"check_note"`
	CheckedAt     *time.Time `json:"checked_at,omitempty"`
	ShelfLifeDays int        `json:"shelf_life_days"`
	Cost          float64    `json:"cost"`
	ProducedOn    time.Time  `json:"produced_on"`
	Note          string     `json:"note"`
}

// CreateProcessingBatchRequest 新建加工批次。
type CreateProcessingBatchRequest struct {
	BatchCode     string  `json:"batch_code"`
	Title         string  `json:"title,omitempty"`
	VarietyID     *int64  `json:"variety_id,omitempty"`
	SourceBatchID *int64  `json:"source_batch_id,omitempty"`
	InputKg       float64 `json:"input_kg"`
	OutputKg      float64 `json:"output_kg"`
	ShelfLifeDays int     `json:"shelf_life_days,omitempty"`
	Cost          float64 `json:"cost,omitempty"`
	ProducedOn    string  `json:"produced_on,omitempty"`
	Note          string  `json:"note,omitempty"`
}

// ProcessingCheckRequest 加工批次质检结论。
type ProcessingCheckRequest struct {
	Result string `json:"result"` // passed / failed
	Note   string `json:"note,omitempty"`
}

// ProcessingIssueDTO 加工领用记录，movement_id 指向自动生成的库存出库流水。
type ProcessingIssueDTO struct {
	ID            int64     `json:"id"`
	BatchID       int64     `json:"batch_id"`
	SourceBatchID int64     `json:"source_batch_id"`
	BatchCode     string    `json:"batch_code,omitempty"`
	QuantityKg    float64   `json:"quantity_kg"`
	HappenedAt    time.Time `json:"happened_at"`
	MovementID    *int64    `json:"movement_id,omitempty"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"created_at"`
}

// CreateProcessingIssueRequest 加工领用请求：从指定库存批次领用投入量。
type CreateProcessingIssueRequest struct {
	SourceBatchID int64   `json:"source_batch_id"`
	QuantityKg    float64 `json:"quantity_kg"`
	HappenedAt    string  `json:"happened_at,omitempty"`
	Note          string  `json:"note,omitempty"`
}

// ===== M11 试种评估（P1）=====

// TrialBatchDTO 是试种批次：产量、成本、病虫害、市场接受度、复种价值与结论。
type TrialBatchDTO struct {
	ID           int64      `json:"id"`
	TrialCode    string     `json:"trial_code"`
	Title        string     `json:"title"`
	VarietyID    *int64     `json:"variety_id,omitempty"`
	VarietyName  string     `json:"variety_name,omitempty"`
	PlotID       *int64     `json:"plot_id,omitempty"`
	SowDate      *time.Time `json:"sow_date,omitempty"`
	HarvestDate  *time.Time `json:"harvest_date,omitempty"`
	YieldKg      float64    `json:"yield_kg"`
	Cost         float64    `json:"cost"`
	PestScore    int        `json:"pest_score"`
	MarketScore  int        `json:"market_score"`
	ReplantValue int        `json:"replant_value"`
	Result       string     `json:"result"`
	Conclusion   string     `json:"conclusion"`
	DecidedAt    *time.Time `json:"decided_at,omitempty"`
	Note         string     `json:"note"`
}

// CreateTrialBatchRequest 新建试种批次。
type CreateTrialBatchRequest struct {
	TrialCode    string  `json:"trial_code"`
	Title        string  `json:"title,omitempty"`
	VarietyID    *int64  `json:"variety_id,omitempty"`
	PlotID       *int64  `json:"plot_id,omitempty"`
	SowDate      string  `json:"sow_date,omitempty"`
	HarvestDate  string  `json:"harvest_date,omitempty"`
	YieldKg      float64 `json:"yield_kg,omitempty"`
	Cost         float64 `json:"cost,omitempty"`
	PestScore    int     `json:"pest_score,omitempty"`
	MarketScore  int     `json:"market_score,omitempty"`
	ReplantValue int     `json:"replant_value,omitempty"`
	Note         string  `json:"note,omitempty"`
}

// TrialDecisionRequest 试种评估结论。
type TrialDecisionRequest struct {
	Result     string `json:"result"` // success / failed
	Conclusion string `json:"conclusion,omitempty"`
}

// ===== M7 销售与配送（P1）=====

// SalesCustomerDTO 是客户主数据。
type SalesCustomerDTO struct {
	ID           int64     `json:"id"`
	CustomerCode string    `json:"customer_code"`
	Name         string    `json:"name"`
	Contact      string    `json:"contact"`
	Phone        string    `json:"phone"`
	Channel      string    `json:"channel"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"created_at"`
}

// SalesOrderDTO 是销售订单：草稿→确认（回写需求）→配送（自动出库）→取消。
type SalesOrderDTO struct {
	ID               int64      `json:"id"`
	OrderNo          string     `json:"order_no"`
	CustomerID       int64      `json:"customer_id"`
	CustomerName     string     `json:"customer_name"`
	VarietyID        int64      `json:"variety_id"`
	VarietyName      string     `json:"variety_name"`
	InventoryBatchID *int64     `json:"inventory_batch_id,omitempty"`
	BatchCode        string     `json:"batch_code,omitempty"`
	QuantityKg       float64    `json:"quantity_kg"`
	UnitPrice        float64    `json:"unit_price"`
	Amount           float64    `json:"amount"`
	OrderDate        time.Time  `json:"order_date"`
	DeliveryDate     *time.Time `json:"delivery_date,omitempty"`
	Status           string     `json:"status"`
	DemandID         *int64     `json:"demand_id,omitempty"`
	DeliveredAt      *time.Time `json:"delivered_at,omitempty"`
	Note             string     `json:"note"`
	Version          int        `json:"version"`
	CreatedAt        time.Time  `json:"created_at"`
}

// SalesDeliveryDTO 是配送记录，movement_id 指向自动生成的库存出库流水。
type SalesDeliveryDTO struct {
	ID          int64     `json:"id"`
	OrderID     int64     `json:"order_id"`
	OrderNo     string    `json:"order_no"`
	QuantityKg  float64   `json:"quantity_kg"`
	DeliveredAt time.Time `json:"delivered_at"`
	Driver      string    `json:"driver"`
	Note        string    `json:"note"`
	MovementID  *int64    `json:"movement_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// CreateSalesCustomerRequest 新建客户。
type CreateSalesCustomerRequest struct {
	CustomerCode string `json:"customer_code"`
	Name         string `json:"name"`
	Contact      string `json:"contact,omitempty"`
	Phone        string `json:"phone,omitempty"`
	Channel      string `json:"channel,omitempty"`
	Note         string `json:"note,omitempty"`
}

// CreateSalesOrderRequest 新建销售订单（初始状态为 draft）。
type CreateSalesOrderRequest struct {
	OrderNo          string  `json:"order_no"`
	CustomerID       int64   `json:"customer_id"`
	VarietyID        int64   `json:"variety_id"`
	InventoryBatchID *int64  `json:"inventory_batch_id,omitempty"`
	QuantityKg       float64 `json:"quantity_kg"`
	UnitPrice        float64 `json:"unit_price,omitempty"`
	OrderDate        string  `json:"order_date,omitempty"`
	DeliveryDate     string  `json:"delivery_date,omitempty"`
	Note             string  `json:"note,omitempty"`
}

// SalesDeliverRequest 配送登记；数量留空时按订单数量出库，不得超过订单数量。
type SalesDeliverRequest struct {
	QuantityKg  float64 `json:"quantity_kg,omitempty"`
	DeliveredAt string  `json:"delivered_at,omitempty"`
	Driver      string  `json:"driver,omitempty"`
	Note        string  `json:"note,omitempty"`
}

// ===== M9 知识与培训（P1）=====

// SOPDocumentDTO 是制度/SOP 文档。
type SOPDocumentDTO struct {
	ID          int64      `json:"id"`
	DocCode     string     `json:"doc_code"`
	Title       string     `json:"title"`
	Category    string     `json:"category"`
	DocVersion  string     `json:"doc_version"`
	Content     string     `json:"content"`
	Status      string     `json:"status"`
	EffectiveOn *time.Time `json:"effective_on,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// CreateSOPDocumentRequest 新建制度/SOP 文档。
type CreateSOPDocumentRequest struct {
	DocCode    string `json:"doc_code"`
	Title      string `json:"title"`
	Category   string `json:"category,omitempty"`
	DocVersion string `json:"doc_version,omitempty"`
	Content    string `json:"content,omitempty"`
}

// TrainingSessionDTO 是培训场次，含签到与成绩汇总。
type TrainingSessionDTO struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	SOPID       *int64    `json:"sop_id,omitempty"`
	SOPTitle    string    `json:"sop_title,omitempty"`
	TrainerID   *int64    `json:"trainer_id,omitempty"`
	TrainerName string    `json:"trainer_name,omitempty"`
	TrainedOn   time.Time `json:"trained_on"`
	DurationMin int       `json:"duration_min"`
	Location    string    `json:"location"`
	PassScore   float64   `json:"pass_score"`
	Attendees   int       `json:"attendees"`
	Present     int       `json:"present"`
	Passed      int       `json:"passed"`
	AvgScore    *float64  `json:"avg_score,omitempty"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
}

// CreateTrainingSessionRequest 新建培训场次。
type CreateTrainingSessionRequest struct {
	Title       string  `json:"title"`
	SOPID       *int64  `json:"sop_id,omitempty"`
	TrainerID   *int64  `json:"trainer_id,omitempty"`
	TrainedOn   string  `json:"trained_on,omitempty"`
	DurationMin int     `json:"duration_min,omitempty"`
	Location    string  `json:"location,omitempty"`
	PassScore   float64 `json:"pass_score,omitempty"`
	Note        string  `json:"note,omitempty"`
}

// TrainingAttendanceDTO 是培训签到与考试记录。
type TrainingAttendanceDTO struct {
	ID           int64     `json:"id"`
	SessionID    int64     `json:"session_id"`
	SessionTitle string    `json:"session_title,omitempty"`
	UserID       int64     `json:"user_id"`
	UserName     string    `json:"user_name,omitempty"`
	Status       string    `json:"status"`
	Score        *float64  `json:"score,omitempty"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"created_at"`
}

// CreateTrainingAttendanceRequest 登记培训签到与成绩；同场次同一人重复登记返回 409。
type CreateTrainingAttendanceRequest struct {
	UserID int64    `json:"user_id"`
	Status string   `json:"status,omitempty"` // present / absent
	Score  *float64 `json:"score,omitempty"`
	Note   string   `json:"note,omitempty"`
}

// TrainingStats 是培训汇总：覆盖率 = 有签到记录人数 / 启用员工数；通过率 = 成绩达标人次 / 有成绩人次。
type TrainingStats struct {
	SOPCount     int      `json:"sop_count"`
	PublishedSOP int      `json:"published_sop"`
	SessionCount int      `json:"session_count"`
	Attendees    int      `json:"attendees"`
	PresentRate  *float64 `json:"present_rate,omitempty"`
	PassRate     *float64 `json:"pass_rate,omitempty"`
}

// ===== M10 人员与纪律（P1，只留痕不自动清退）=====

// StaffDutyDTO 是岗位职责与 A/B 角：UserID 为 A 角（主责），BackupUserID 为 B 角（备份）。
type StaffDutyDTO struct {
	ID             int64      `json:"id"`
	UserID         int64      `json:"user_id"`
	UserName       string     `json:"user_name"`
	Post           string     `json:"post"`
	Duty           string     `json:"duty"`
	BackupUserID   *int64     `json:"backup_user_id,omitempty"`
	BackupUserName string     `json:"backup_user_name,omitempty"`
	EffectiveOn    *time.Time `json:"effective_on,omitempty"`
	Note           string     `json:"note"`
	CreatedAt      time.Time  `json:"created_at"`
}

// CreateStaffDutyRequest 新建岗位职责，B 角可留空并在后续补录。
type CreateStaffDutyRequest struct {
	UserID       int64  `json:"user_id"`
	Post         string `json:"post"`
	Duty         string `json:"duty,omitempty"`
	BackupUserID *int64 `json:"backup_user_id,omitempty"`
	EffectiveOn  string `json:"effective_on,omitempty"`
	Note         string `json:"note,omitempty"`
}

// StaffHandoverDTO 是交接清单：pending → confirmed。
type StaffHandoverDTO struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	FromUserID   int64      `json:"from_user_id"`
	FromUserName string     `json:"from_user_name"`
	ToUserID     int64      `json:"to_user_id"`
	ToUserName   string     `json:"to_user_name"`
	HandoverOn   time.Time  `json:"handover_on"`
	Items        string     `json:"items"`
	Status       string     `json:"status"`
	ConfirmedAt  *time.Time `json:"confirmed_at,omitempty"`
	Note         string     `json:"note"`
	CreatedAt    time.Time  `json:"created_at"`
}

// CreateStaffHandoverRequest 新建交接清单，交出人与接收人不可相同。
type CreateStaffHandoverRequest struct {
	Title      string `json:"title"`
	FromUserID int64  `json:"from_user_id"`
	ToUserID   int64  `json:"to_user_id"`
	HandoverOn string `json:"handover_on,omitempty"`
	Items      string `json:"items,omitempty"`
	Note       string `json:"note,omitempty"`
}

// DisciplineWarningDTO 是书面/口头警告，evidence 为证据链条目；issued → acknowledged。
type DisciplineWarningDTO struct {
	ID             int64      `json:"id"`
	WarningNo      string     `json:"warning_no"`
	UserID         int64      `json:"user_id"`
	UserName       string     `json:"user_name"`
	Level          string     `json:"level"` // verbal / written
	Reason         string     `json:"reason"`
	OccurredOn     time.Time  `json:"occurred_on"`
	Evidence       []string   `json:"evidence"`
	Status         string     `json:"status"`
	AcknowledgedAt *time.Time `json:"acknowledged_at,omitempty"`
	Note           string     `json:"note"`
	IssuedBy       *int64     `json:"issued_by,omitempty"`
	IssuerName     string     `json:"issuer_name,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// CreateDisciplineWarningRequest 新建警告留痕，证据条目上限 9 条。
type CreateDisciplineWarningRequest struct {
	WarningNo  string   `json:"warning_no"`
	UserID     int64    `json:"user_id"`
	Level      string   `json:"level,omitempty"` // verbal / written
	Reason     string   `json:"reason"`
	OccurredOn string   `json:"occurred_on,omitempty"`
	Evidence   []string `json:"evidence,omitempty"`
	Note       string   `json:"note,omitempty"`
}

// ImprovementPlanDTO 是改进期：ongoing → passed / failed，只留痕不触发人事动作。
type ImprovementPlanDTO struct {
	ID         int64      `json:"id"`
	WarningID  int64      `json:"warning_id"`
	WarningNo  string     `json:"warning_no"`
	UserID     int64      `json:"user_id"`
	UserName   string     `json:"user_name"`
	Goal       string     `json:"goal"`
	StartOn    time.Time  `json:"start_on"`
	EndOn      time.Time  `json:"end_on"`
	Result     string     `json:"result"` // ongoing / passed / failed
	ReviewedAt *time.Time `json:"reviewed_at,omitempty"`
	ReviewNote string     `json:"review_note"`
	Evidence   []string   `json:"evidence"`
	Note       string     `json:"note"`
	CreatedAt  time.Time  `json:"created_at"`
}

// StartImprovementRequest 为警告启动改进期；同一警告同时只允许一个进行中的改进期。
type StartImprovementRequest struct {
	Goal    string `json:"goal"`
	StartOn string `json:"start_on,omitempty"`
	EndOn   string `json:"end_on"`
	Note    string `json:"note,omitempty"`
}

// ReviewImprovementRequest 复查改进期结论：passed / failed（仅 ongoing 可复查）。
type ReviewImprovementRequest struct {
	Result     string   `json:"result"`
	ReviewNote string   `json:"review_note,omitempty"`
	Evidence   []string `json:"evidence,omitempty"`
}

// PeopleStats 是人员与纪律汇总，全部为留痕计数，不含自动处置。
type PeopleStats struct {
	DutyCount           int `json:"duty_count"`
	BackupCovered       int `json:"backup_covered"`
	HandoverTotal       int `json:"handover_total"`
	HandoverPending     int `json:"handover_pending"`
	WarningCount        int `json:"warning_count"`
	WarningAcknowledged int `json:"warning_acknowledged"`
	ImprovementOngoing  int `json:"improvement_ongoing"`
	ImprovementClosed   int `json:"improvement_closed"`
	ImprovementPassed   int `json:"improvement_passed"`
}

// ===== M12 报表驾驶舱 =====

// ReportKPI 是周报/月报的核心指标：叶菜供应与任务/整改按报表期间统计，P1 比率为累计口径。
type ReportKPI struct {
	LeafSupplyRate   float64  `json:"leaf_supply_rate"`
	LeafItems        int      `json:"leaf_items"`
	LeafMet          int      `json:"leaf_met"`
	ShortageCount    int      `json:"shortage_count"`
	TaskOnTimeRate   float64  `json:"task_on_time_rate"`
	TasksTotal       int      `json:"tasks_total"`
	TasksDone        int      `json:"tasks_done"`
	TasksOverdue     int      `json:"tasks_overdue"`
	ExecRecordRate   float64  `json:"exec_record_rate"`
	RectOnTimeRate   float64  `json:"rect_on_time_rate"`
	RectTotal        int      `json:"rect_total"`
	RectClosed       int      `json:"rect_closed"`
	RectOpen         int      `json:"rect_open"`
	RectSubmitted    int      `json:"rect_submitted"`
	RectOverdue      int      `json:"rect_overdue"`
	LossRate         *float64 `json:"loss_rate"`
	QualityPassRate  *float64 `json:"quality_pass_rate"`
	TrialSuccessRate *float64 `json:"trial_success_rate"`
}

// ReportMetric 是报表展示的一行业务量指标（服务端整理，桌面端直接渲染）。
type ReportMetric struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Value    string `json:"value"`
}

// ReportDTO 是周报/月报内容，全部由业务数据只读聚合，不手工填数。
type ReportDTO struct {
	Kind               string    `json:"kind"`   // weekly / monthly
	Period             string    `json:"period"` // YYYY-Www / YYYY-MM
	Title              string    `json:"title"`
	StartDate          string    `json:"start_date"`
	EndDate            string    `json:"end_date"`
	Weeks              []string  `json:"weeks"`
	KPI                ReportKPI `json:"kpi"`
	DemandKg           float64   `json:"demand_kg"`
	PlanRows           int       `json:"plan_rows"`
	PlannedHarvestKg   float64   `json:"planned_harvest_kg"`
	ActualHarvestKg    float64   `json:"actual_harvest_kg"`
	Executions         int       `json:"executions"`
	ExecQtyKg          float64   `json:"exec_qty_kg"`
	Inspections        int       `json:"inspections"`
	StockInKg          float64   `json:"stock_in_kg"`
	StockOutKg         float64   `json:"stock_out_kg"`
	StockLossKg        float64   `json:"stock_loss_kg"`
	SalesOrders        int       `json:"sales_orders"`
	SalesAmount        float64   `json:"sales_amount"`
	Deliveries         int       `json:"deliveries"`
	ProcessingBatches  int       `json:"processing_batches"`
	ProcessingOutputKg float64   `json:"processing_output_kg"`
	TrainingSessions   int       `json:"training_sessions"`
	TrainingAttendees  int       `json:"training_attendees"`
	WarningsIssued     int       `json:"warnings_issued"`
	Improvements       int       `json:"improvements"`
	TrialBatches       int       `json:"trial_batches"`
	TrialSuccess       int       `json:"trial_success"`
	Highlights         []string  `json:"highlights"`
	Risks              []string  `json:"risks"`
	GeneratedAt        time.Time `json:"generated_at"`
}

// Metrics 将报表业务量整理为展示行，供桌面端报表与驾驶舱直接渲染。
func (r ReportDTO) Metrics() []ReportMetric {
	row := func(cat, name, val string) ReportMetric {
		return ReportMetric{Category: cat, Name: name, Value: val}
	}
	kg := func(v float64) string { return fmt.Sprintf("%.1f kg", v) }
	return []ReportMetric{
		row("需求与计划", "需求合计", kg(r.DemandKg)),
		row("需求与计划", "计划行数", fmt.Sprintf("%d 行", r.PlanRows)),
		row("需求与计划", "预计采收", kg(r.PlannedHarvestKg)),
		row("需求与计划", "实际采收回写", kg(r.ActualHarvestKg)),
		row("农事执行", "执行记录", fmt.Sprintf("%d 条", r.Executions)),
		row("农事执行", "执行完成量", kg(r.ExecQtyKg)),
		row("检查整改", "检查单", fmt.Sprintf("%d 张", r.Inspections)),
		row("检查整改", "整改单", fmt.Sprintf("%d 张", r.KPI.RectTotal)),
		row("库存", "入库", kg(r.StockInKg)),
		row("库存", "出库", kg(r.StockOutKg)),
		row("库存", "损耗", kg(r.StockLossKg)),
		row("销售配送", "销售订单", fmt.Sprintf("%d 单", r.SalesOrders)),
		row("销售配送", "销售金额", fmt.Sprintf("%.1f 元", r.SalesAmount)),
		row("销售配送", "配送次数", fmt.Sprintf("%d 次", r.Deliveries)),
		row("加工管理", "加工批次", fmt.Sprintf("%d 批", r.ProcessingBatches)),
		row("加工管理", "加工产出", kg(r.ProcessingOutputKg)),
		row("知识培训", "培训场次", fmt.Sprintf("%d 场", r.TrainingSessions)),
		row("知识培训", "参训出席", fmt.Sprintf("%d 人次", r.TrainingAttendees)),
		row("人员纪律", "警告留痕", fmt.Sprintf("%d 条", r.WarningsIssued)),
		row("人员纪律", "改进期", fmt.Sprintf("%d 项", r.Improvements)),
		row("试种评估", "试种批次", fmt.Sprintf("%d 批", r.TrialBatches)),
		row("试种评估", "试种成功", fmt.Sprintf("%d 批", r.TrialSuccess)),
	}
}

// PeriodLabel 返回报表区间文本。
func (r ReportDTO) PeriodLabel() string {
	return r.StartDate + " ~ " + r.EndDate
}

// ReportTrendPoint 是管理驾驶舱的周趋势点。
type ReportTrendPoint struct {
	Week           string   `json:"week"`
	LeafSupplyRate float64  `json:"leaf_supply_rate"`
	LeafItems      int      `json:"leaf_items"`
	LeafMet        int      `json:"leaf_met"`
	ShortageCount  int      `json:"shortage_count"`
	TaskOnTimeRate float64  `json:"task_on_time_rate"`
	TasksTotal     int      `json:"tasks_total"`
	TasksDone      int      `json:"tasks_done"`
	TasksOverdue   int      `json:"tasks_overdue"`
	RectOnTimeRate float64  `json:"rect_on_time_rate"`
	RectClosed     int      `json:"rect_closed"`
	RectOverdue    int      `json:"rect_overdue"`
	LossRate       *float64 `json:"loss_rate"`
	SalesAmount    float64  `json:"sales_amount"`
}

// ReportCockpit 是管理驾驶舱：本周指标 + 近 6 周趋势 + 本周业务量 + 风险提示。
type ReportCockpit struct {
	Week          string             `json:"week"`
	StartDate     string             `json:"start_date"`
	EndDate       string             `json:"end_date"`
	KPI           ReportKPI          `json:"kpi"`
	Trend         []ReportTrendPoint `json:"trend"`
	Metrics       []ReportMetric     `json:"metrics"`
	Risks         []string           `json:"risks"`
	SalesAmount   float64            `json:"sales_amount"`
	SnapshotCount int                `json:"snapshot_count"`
	GeneratedAt   time.Time          `json:"generated_at"`
}

// ReportSnapshotDTO 是已保存的周报/月报快照；payload 为完整 ReportDTO。
type ReportSnapshotDTO struct {
	ID            int64           `json:"id"`
	Kind          string          `json:"kind"`
	Period        string          `json:"period"`
	Title         string          `json:"title"`
	Payload       json.RawMessage `json:"payload"`
	GeneratedBy   *int64          `json:"generated_by,omitempty"`
	GeneratorName string          `json:"generator_name"`
	GeneratedAt   time.Time       `json:"generated_at"`
	Version       int             `json:"version"`
}

// CreateReportSnapshotRequest 生成或刷新指定报表快照；period 省略时取当前周/当前月。
type CreateReportSnapshotRequest struct {
	Kind   string `json:"kind"`             // weekly / monthly
	Period string `json:"period,omitempty"` // YYYY-Www / YYYY-MM
}

// KindLabel 返回报表类型中文名。
func KindLabel(kind string) string {
	if kind == "monthly" {
		return "月报"
	}
	return "周报"
}

// ===== M13 餐饮休闲 =====

// DiningDishDTO 是菜品（菜单基础数据），附带毛利与成本率（成本率 = 成本 / 售价）。
type DiningDishDTO struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Category      string    `json:"category"`
	Price         float64   `json:"price"`
	Cost          float64   `json:"cost"`
	Margin        float64   `json:"margin"`
	CostRate      *float64  `json:"cost_rate"`
	Note          string    `json:"note"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
}

// CreateDiningDishRequest 新建菜品；分类与备注可省略（默认「热菜」）。
type CreateDiningDishRequest struct {
	Name     string  `json:"name"`
	Category string  `json:"category,omitempty"`
	Price    float64 `json:"price"`
	Cost     float64 `json:"cost"`
	Note     string  `json:"note,omitempty"`
}

// DiningMenuEntryDTO 是某日某餐次的一道菜单项；Cost 为引用菜品的成本（自定义菜名为 0）。
type DiningMenuEntryDTO struct {
	ID            int64   `json:"id"`
	MenuDate      string  `json:"menu_date"` // YYYY-MM-DD
	Meal          string  `json:"meal"`      // breakfast / lunch / dinner
	DishID        *int64  `json:"dish_id,omitempty"`
	DishName      string  `json:"dish_name"`
	Price         float64 `json:"price"`
	Cost          float64 `json:"cost"`
	Note          string  `json:"note"`
	CreatedByName string  `json:"created_by_name"`
}

// CreateDiningMenuRequest 排入每日菜单；dish_id 与 dish_name 至少填一项，price=0 时沿用菜品售价。
type CreateDiningMenuRequest struct {
	MenuDate string  `json:"menu_date,omitempty"` // 默认今天
	Meal     string  `json:"meal"`                // breakfast / lunch / dinner
	DishID   *int64  `json:"dish_id,omitempty"`
	DishName string  `json:"dish_name,omitempty"`
	Price    float64 `json:"price,omitempty"`
	Note     string  `json:"note,omitempty"`
}

// DiningHygieneDTO 是餐饮卫生检查单；不合格需登记问题说明，整改后 rectified=true。
type DiningHygieneDTO struct {
	ID            int64      `json:"id"`
	Area          string     `json:"area"`
	CheckedOn     string     `json:"checked_on"` // YYYY-MM-DD
	Result        string     `json:"result"`     // pass / fail
	Issue         string     `json:"issue"`
	Rectified     bool       `json:"rectified"`
	RectifiedAt   *time.Time `json:"rectified_at,omitempty"`
	Note          string     `json:"note"`
	CreatedByName string     `json:"created_by_name"`
}

// CreateDiningHygieneRequest 登记卫生检查；checked_on 省略时取今天，fail 时必须填写 issue。
type CreateDiningHygieneRequest struct {
	Area      string `json:"area"`
	CheckedOn string `json:"checked_on,omitempty"`
	Result    string `json:"result"` // pass / fail
	Issue     string `json:"issue,omitempty"`
	Note      string `json:"note,omitempty"`
}

// DiningPurchaseDTO 是餐饮采购记录；Amount = Qty * UnitPrice（两位小数）。
type DiningPurchaseDTO struct {
	ID            int64   `json:"id"`
	ItemName      string  `json:"item_name"`
	Qty           float64 `json:"qty"`
	Unit          string  `json:"unit"`
	UnitPrice     float64 `json:"unit_price"`
	Amount        float64 `json:"amount"`
	Supplier      string  `json:"supplier"`
	PurchasedOn   string  `json:"purchased_on"` // YYYY-MM-DD
	Note          string  `json:"note"`
	CreatedByName string  `json:"created_by_name"`
}

// CreateDiningPurchaseRequest 登记餐饮采购；purchased_on 省略时取今天。
type CreateDiningPurchaseRequest struct {
	ItemName    string  `json:"item_name"`
	Qty         float64 `json:"qty"`
	Unit        string  `json:"unit,omitempty"`
	UnitPrice   float64 `json:"unit_price"`
	Supplier    string  `json:"supplier,omitempty"`
	PurchasedOn string  `json:"purchased_on,omitempty"`
	Note        string  `json:"note,omitempty"`
}

// DiningReservationDTO 是餐饮预订；状态 booked → confirmed → served，或 booked/confirmed → cancelled。
type DiningReservationDTO struct {
	ID            int64     `json:"id"`
	CustomerName  string    `json:"customer_name"`
	Phone         string    `json:"phone"`
	PartySize     int       `json:"party_size"`
	ResDate       string    `json:"res_date"` // YYYY-MM-DD
	ResTime       string    `json:"res_time"` // HH:MM，可空
	TableNo       string    `json:"table_no"`
	Status        string    `json:"status"` // booked / confirmed / served / cancelled
	Deposit       float64   `json:"deposit"`
	Note          string    `json:"note"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
}

// CreateDiningReservationRequest 新建预订；res_date 省略时取今天，res_time 需为 HH:MM。
type CreateDiningReservationRequest struct {
	CustomerName string  `json:"customer_name"`
	Phone        string  `json:"phone,omitempty"`
	PartySize    int     `json:"party_size"`
	ResDate      string  `json:"res_date,omitempty"`
	ResTime      string  `json:"res_time,omitempty"`
	TableNo      string  `json:"table_no,omitempty"`
	Deposit      float64 `json:"deposit,omitempty"`
	Note         string  `json:"note,omitempty"`
}

// DiningReservationStatusRequest 推进预订状态（confirmed / served / cancelled）。
type DiningReservationStatusRequest struct {
	Status string `json:"status"`
}

// DiningStats 是餐饮休闲汇总：菜品成本率、卫生合格率与未整改问题、本月采购金额、预订情况。
type DiningStats struct {
	DishCount              int      `json:"dish_count"`
	AvgCostRate            *float64 `json:"avg_cost_rate"`
	HygieneTotal           int      `json:"hygiene_total"`
	HygienePass            int      `json:"hygiene_pass"`
	HygienePassRate        *float64 `json:"hygiene_pass_rate"`
	HygieneOpenIssues      int      `json:"hygiene_open_issues"`
	PurchaseCountMonth     int      `json:"purchase_count_month"`
	PurchaseAmountMonth    float64  `json:"purchase_amount_month"`
	ReservationTotal       int      `json:"reservation_total"`
	ReservationActive      int      `json:"reservation_active"`
	ReservationUpcoming    int      `json:"reservation_upcoming"`
	ReservationUpcomingPax int      `json:"reservation_upcoming_pax"`
}

// ===== 运营增强：审计日志 =====

// AuditLogDTO 是一条关键写操作的留痕记录；user_id 为空表示系统写入。
type AuditLogDTO struct {
	ID        int64           `json:"id"`
	UserID    *int64          `json:"user_id"`
	UserName  string          `json:"user_name"`
	UserRole  string          `json:"user_role"`
	Action    string          `json:"action"`
	Entity    string          `json:"entity"`
	EntityID  string          `json:"entity_id"`
	Detail    json.RawMessage `json:"detail"`
	CreatedAt time.Time       `json:"created_at"`
}

// AuditLogPage 是审计日志分页结果；Items 为按时间倒序的当前页。
type AuditLogPage struct {
	Items    []AuditLogDTO `json:"items"`
	Total    int64         `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
	Pages    int           `json:"pages"`
}

// AuditUserOption 是审计筛选中的操作用户选项。
type AuditUserOption struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// AuditFacets 返回审计筛选可选项：动作、实体、有留痕的用户，以及是否存在系统写入。
type AuditFacets struct {
	Actions   []string          `json:"actions"`
	Entities  []string          `json:"entities"`
	Users     []AuditUserOption `json:"users"`
	HasSystem bool              `json:"has_system"`
}
