package platform

import (
	"time"

	"gorm.io/gorm"
)

// User 是平台用户，Role 决定 RBAC 权限。
type User struct {
	ID           int64  `gorm:"primaryKey"`
	Username     string `gorm:"uniqueIndex"`
	PasswordHash string
	DisplayName  string
	Role         string
	Active       bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Version      int
	DeletedAt    gorm.DeletedAt `gorm:"index"`
}

func (User) TableName() string { return "users" }

type Plot struct {
	ID          int64 `gorm:"primaryKey"`
	Name        string
	Zone        string
	AreaMu      float64
	OwnerUserID *int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Version     int
	DeletedAt   gorm.DeletedAt `gorm:"index"`
}

func (Plot) TableName() string { return "plots" }

type Variety struct {
	ID            int64 `gorm:"primaryKey"`
	Name          string
	Category      string
	Tier          string
	SafetyStockKg float64
	Unit          string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Version       int
	DeletedAt     gorm.DeletedAt `gorm:"index"`
}

func (Variety) TableName() string { return "varieties" }

type PlantingPlan struct {
	ID                int64 `gorm:"primaryKey"`
	Week              string
	PlotID            int64
	VarietyID         int64
	AreaMu            float64
	SowDate           *time.Time
	TransplantDate    *time.Time
	HarvestStart      *time.Time
	HarvestEnd        *time.Time
	OwnerUserID       *int64
	ExpectedHarvestKg float64
	ActualHarvestKg   *float64
	Destination       string
	CreatedBy         *int64
	UpdatedBy         *int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Version           int
	DeletedAt         gorm.DeletedAt `gorm:"index"`
}

func (PlantingPlan) TableName() string { return "planting_plans" }

// PlanWeek 是周计划头：统一表达周状态（draft/published/closed）与版本号（乐观锁）。
type PlanWeek struct {
	ID               int64 `gorm:"primaryKey"`
	Week             string
	Status           string
	DemandSnapshotAt *time.Time
	DemandSnapshotBy *int64
	PublishedAt      *time.Time
	PublishedBy      *int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Version          int
}

func (PlanWeek) TableName() string { return "plan_weeks" }

// PlanDemandSnapshot 是发布/刷新时冻结的「周 × 品种」需求快照。
type PlanDemandSnapshot struct {
	ID            int64 `gorm:"primaryKey"`
	Week          string
	VarietyID     int64
	DemandKg      float64
	SalesKg       float64
	ProcessingKg  float64
	DiningKg      float64
	OtherKg       float64
	SafetyStockKg float64
	EntryCount    int
	CapturedAt    time.Time
	CapturedBy    *int64
}

func (PlanDemandSnapshot) TableName() string { return "plan_demand_snapshots" }

type Task struct {
	ID          int64 `gorm:"primaryKey"`
	PlanID      *int64
	Title       string
	TaskType    string
	AssigneeID  int64
	CheckerID   *int64
	DueDate     time.Time `gorm:"type:date"`
	Status      string
	CompletedAt *time.Time
	Note        string
	SourceKey   *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Version     int
	DeletedAt   gorm.DeletedAt `gorm:"index"`
}

func (Task) TableName() string { return "tasks" }

type ExecutionRecord struct {
	ID         int64 `gorm:"primaryKey"`
	TaskID     int64
	BatchCode  string
	InputItems string
	Photos     string `gorm:"type:jsonb"`
	Abnormal   string
	WorkDate   time.Time `gorm:"type:date"`
	QuantityKg float64
	RecordedBy *int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Version    int
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}

func (ExecutionRecord) TableName() string { return "execution_records" }

// Inspection 是 M4 检查单头：日检/周检、关联地块/任务/责任人、现场问题照片与销项状态（open/closed）。
type Inspection struct {
	ID           int64     `gorm:"primaryKey"`
	CheckDate    time.Time `gorm:"type:date"`
	CheckType    string
	Title        string
	PlotID       *int64
	TaskID       *int64
	TargetUserID *int64
	InspectorID  int64
	Status       string
	Note         string
	Photos       string `gorm:"type:jsonb"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Version      int
	DeletedAt    gorm.DeletedAt `gorm:"index"`
}

func (Inspection) TableName() string { return "inspections" }

// InspectionItem 是检查单下的检查项；result 取 pass（合格）/ fail（异常）/ na（不适用）。
type InspectionItem struct {
	ID           int64 `gorm:"primaryKey"`
	InspectionID int64
	Seq          int
	Name         string
	Result       string
	Remark       string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Version      int
	DeletedAt    gorm.DeletedAt `gorm:"index"`
}

func (InspectionItem) TableName() string { return "inspection_items" }

// Rectification 是整改单：由异常检查项下发，经整改提交、复查销项或退回整改闭环，可升级督办。
type Rectification struct {
	ID            int64 `gorm:"primaryKey"`
	InspectionID  int64
	ItemID        *int64
	Title         string
	Issue         string
	Requirement   string
	Photos        string `gorm:"type:jsonb"`
	AssigneeID    int64
	ReviewerID    int64
	DueDate       time.Time `gorm:"type:date"`
	Status        string
	RectifyNote   string
	RectifyPhotos string `gorm:"type:jsonb"`
	RectifiedBy   *int64
	RectifiedAt   *time.Time
	ReviewedBy    *int64
	ReviewedAt    *time.Time
	ReviewNote    string
	Escalated     bool
	EscalatedBy   *int64
	EscalatedAt   *time.Time
	EscalateNote  string
	CreatedBy     *int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Version       int
	DeletedAt     gorm.DeletedAt `gorm:"index"`
}

func (Rectification) TableName() string { return "rectifications" }

// UploadFile 记录已上传文件的元数据；文件本体存放在本地目录或对象存储，不落数据库大字段。
type UploadFile struct {
	ID         int64 `gorm:"primaryKey"`
	URL        string
	Name       string
	Mime       string
	SizeBytes  int64
	SHA256     string
	UploadedBy *int64
	CreatedAt  time.Time
}

func (UploadFile) TableName() string { return "upload_files" }

// AuditLog 记录关键操作，供可追溯性要求使用。
type AuditLog struct {
	ID        int64 `gorm:"primaryKey"`
	UserID    *int64
	Action    string
	Entity    string
	EntityID  string
	Detail    string `gorm:"type:jsonb"`
	CreatedAt time.Time
}

func (AuditLog) TableName() string { return "audit_logs" }

// IdempotencyKey 保存幂等写请求的响应。
type IdempotencyKey struct {
	Key          string `gorm:"primaryKey"`
	Method       string
	Path         string
	StatusCode   int
	ResponseBody string `gorm:"type:jsonb"`
	CreatedAt    time.Time
}

func (IdempotencyKey) TableName() string { return "idempotency_keys" }
