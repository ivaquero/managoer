// Package plan 对应 M2 生产计划：周滚动计划聚合读取、M1 需求引用（草稿实时 / 发布快照）、
// 供需对比、漂移检测，以及周状态机（draft → published → draft）与计划行编辑。
package plan

import (
	"fmt"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
	"farm-platform/pkg/sse"
)

// 周状态枚举。
const (
	StatusDraft     = "draft"
	StatusPublished = "published"
	StatusClosed    = "closed"
)

// Classify 按「可供应量 = 在田可采收量 + 安全库存」判定供应状态：
// shortage 断档（可供应量 < 周需求）、risk 偏紧（可供应量 < 周需求 + 安全库存）、ok 充足。
func Classify(demand, expectedHarvest, safetyStock float64) (shortage float64, status string) {
	supply := expectedHarvest + safetyStock
	if supply < demand {
		return Round1(demand - supply), "shortage"
	}
	if supply < demand+safetyStock {
		return 0, "risk"
	}
	return 0, "ok"
}

// Round1 四舍五入保留 1 位小数，统一 kg 口径。
func Round1(v float64) float64 { return math.Round(v*10) / 10 }

// judgeSupply 统一供需判定：基础公式同 Classify；有需求但未排产（planned=0）按完全断档计、
// 缺口等于周需求（不以安全库存抵减）；无需求但有计划行标 no_demand，不计入达成率与断档数。
func judgeSupply(demand, planned, safety float64) (shortage float64, status string, flags []string) {
	shortage, status = Classify(demand, planned, safety)
	flags = make([]string, 0, 2)
	if planned == 0 && demand > 0 {
		shortage, status = Round1(demand), "shortage"
		flags = append(flags, "unplanned")
	}
	if demand == 0 && planned > 0 {
		flags = append(flags, "no_demand")
	}
	return shortage, status, flags
}

func normalizeWeek(week string) string {
	return strings.ToUpper(strings.TrimSpace(week))
}

// Service 提供周计划聚合读取与写操作。
type Service struct {
	DB  *gorm.DB
	Hub *sse.Hub
}

type varietyInfo struct {
	ID            int64   `gorm:"column:id"`
	Name          string  `gorm:"column:name"`
	Category      string  `gorm:"column:category"`
	Tier          string  `gorm:"column:tier"`
	SafetyStockKg float64 `gorm:"column:safety_stock_kg"`
}

func loadVarieties(db *gorm.DB) ([]varietyInfo, error) {
	vs := make([]varietyInfo, 0)
	err := db.Raw(`SELECT id, name, category, tier, COALESCE(safety_stock_kg, 0) AS safety_stock_kg
		FROM varieties WHERE deleted_at IS NULL
		ORDER BY CASE tier WHEN '第一梯队' THEN 0 WHEN '第二梯队' THEN 1 ELSE 2 END, id`).Scan(&vs).Error
	return vs, err
}

type demandAgg struct {
	VarietyID    int64   `gorm:"column:variety_id"`
	DemandKg     float64 `gorm:"column:demand_kg"`
	SalesKg      float64 `gorm:"column:sales_kg"`
	ProcessingKg float64 `gorm:"column:processing_kg"`
	DiningKg     float64 `gorm:"column:dining_kg"`
	OtherKg      float64 `gorm:"column:other_kg"`
	EntryCount   int     `gorm:"column:entry_count"`
}

// liveDemandByVariety 实时读取 M1 周需求汇总（按品种、按来源拆分）。
func liveDemandByVariety(db *gorm.DB, week string) (map[int64]demandAgg, error) {
	rows := make([]demandAgg, 0)
	err := db.Raw(`SELECT d.variety_id,
		COALESCE(SUM(d.quantity_kg), 0) AS demand_kg,
		COALESCE(SUM(d.quantity_kg) FILTER (WHERE d.source = 'sales'), 0) AS sales_kg,
		COALESCE(SUM(d.quantity_kg) FILTER (WHERE d.source = 'processing'), 0) AS processing_kg,
		COALESCE(SUM(d.quantity_kg) FILTER (WHERE d.source = 'dining'), 0) AS dining_kg,
		COALESCE(SUM(d.quantity_kg) FILTER (WHERE d.source = 'other'), 0) AS other_kg,
		COUNT(*) AS entry_count
		FROM demand_entries d
		WHERE d.deleted_at IS NULL AND d.week = ?
		GROUP BY d.variety_id`, week).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[int64]demandAgg, len(rows))
	for _, r := range rows {
		out[r.VarietyID] = r
	}
	return out, nil
}

type snapshotRow struct {
	VarietyID     int64     `gorm:"column:variety_id"`
	DemandKg      float64   `gorm:"column:demand_kg"`
	SalesKg       float64   `gorm:"column:sales_kg"`
	ProcessingKg  float64   `gorm:"column:processing_kg"`
	DiningKg      float64   `gorm:"column:dining_kg"`
	OtherKg       float64   `gorm:"column:other_kg"`
	SafetyStockKg float64   `gorm:"column:safety_stock_kg"`
	EntryCount    int       `gorm:"column:entry_count"`
	CapturedAt    time.Time `gorm:"column:captured_at"`
}

func loadSnapshots(db *gorm.DB, week string) (map[int64]snapshotRow, error) {
	rows := make([]snapshotRow, 0)
	err := db.Raw(`SELECT variety_id, demand_kg, sales_kg, processing_kg, dining_kg, other_kg,
		safety_stock_kg, entry_count, captured_at
		FROM plan_demand_snapshots WHERE week = ?`, week).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[int64]snapshotRow, len(rows))
	for _, r := range rows {
		out[r.VarietyID] = r
	}
	return out, nil
}

type harvestAgg struct {
	VarietyID int64   `gorm:"column:variety_id"`
	HarvestKg float64 `gorm:"column:harvest_kg"`
	ActualKg  float64 `gorm:"column:actual_kg"`
}

// plannedHarvestByVariety 聚合当周各品种计划行的可采收量：已回写实际采收量的行优先取实际值，
// 未回写的行取预计可采收量（M3 实际采收优先口径）。
func plannedHarvestByVariety(db *gorm.DB, week string) (map[int64]harvestAgg, error) {
	rows := make([]harvestAgg, 0)
	err := db.Raw(`SELECT variety_id,
		COALESCE(SUM(COALESCE(actual_harvest_kg, expected_harvest_kg)), 0) AS harvest_kg,
		COALESCE(SUM(COALESCE(actual_harvest_kg, 0)), 0) AS actual_kg
		FROM planting_plans WHERE week = ? AND deleted_at IS NULL
		GROUP BY variety_id`, week).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[int64]harvestAgg, len(rows))
	for _, r := range rows {
		out[r.VarietyID] = harvestAgg{
			VarietyID: r.VarietyID, HarvestKg: Round1(r.HarvestKg), ActualKg: Round1(r.ActualKg),
		}
	}
	return out, nil
}

type weekRow struct {
	Week             string     `gorm:"column:week"`
	Status           string     `gorm:"column:status"`
	Version          int        `gorm:"column:version"`
	DemandSnapshotAt *time.Time `gorm:"column:demand_snapshot_at"`
	PublishedAt      *time.Time `gorm:"column:published_at"`
}

// ensureWeek 读取周头；不存在时惰性创建草稿周（ON CONFLICT 保证并发安全）。
func ensureWeek(db *gorm.DB, week string) (weekRow, error) {
	if err := db.Exec(`INSERT INTO plan_weeks (week, status, created_at, updated_at, version)
		VALUES (?, 'draft', now(), now(), 1) ON CONFLICT (week) DO NOTHING`, week).Error; err != nil {
		return weekRow{}, err
	}
	var wr weekRow
	if err := db.Raw(`SELECT week, status, version, demand_snapshot_at, published_at
		FROM plan_weeks WHERE week = ?`, week).Scan(&wr).Error; err != nil {
		return weekRow{}, err
	}
	if wr.Week == "" {
		return weekRow{}, fmt.Errorf("plan week %s not initialized", week)
	}
	return wr, nil
}

type supplyCalc struct {
	Ref    dto.DemandRef
	Supply []dto.SupplyRow
}

// computeSupply 计算「周 × 品种」供需对比与需求漂移。
// 草稿周读 M1 实时汇总与当前安全库存；已发布周读发布快照，同时对比 M1 实时值给出漂移。
func computeSupply(db *gorm.DB, wr weekRow) (supplyCalc, error) {
	varieties, err := loadVarieties(db)
	if err != nil {
		return supplyCalc{}, err
	}
	live, err := liveDemandByVariety(db, wr.Week)
	if err != nil {
		return supplyCalc{}, err
	}
	planned, err := plannedHarvestByVariety(db, wr.Week)
	if err != nil {
		return supplyCalc{}, err
	}
	published := wr.Status == StatusPublished || wr.Status == StatusClosed

	out := supplyCalc{
		Ref:    dto.DemandRef{Mode: "live", HasDrift: false, Drift: []dto.DemandDrift{}},
		Supply: make([]dto.SupplyRow, 0, len(varieties)),
	}
	var snaps map[int64]snapshotRow
	if published {
		if snaps, err = loadSnapshots(db, wr.Week); err != nil {
			return supplyCalc{}, err
		}
		out.Ref.Mode = "snapshot"
		out.Ref.CapturedAt = wr.DemandSnapshotAt
	}

	driftByVariety := map[int64]dto.DemandDrift{}
	for _, v := range varieties {
		liveD := Round1(live[v.ID].DemandKg)
		if published {
			sn, ok := snaps[v.ID]
			snapDemand, snapSafety := 0.0, 0.0
			if ok {
				snapDemand, snapSafety = Round1(sn.DemandKg), Round1(sn.SafetyStockKg)
			} else {
				// 发布后新增的品种：无快照行；仅当出现实时需求时视为漂移，安全库存不比较。
				snapSafety = Round1(v.SafetyStockKg)
			}
			delta := Round1(liveD - snapDemand)
			safetyDelta := Round1(Round1(v.SafetyStockKg) - snapSafety)
			if delta != 0 || safetyDelta != 0 {
				d := dto.DemandDrift{
					VarietyID: v.ID, VarietyName: v.Name,
					SnapshotKg: snapDemand, LiveKg: liveD,
					DeltaKg: delta, SafetyStockDeltaKg: safetyDelta,
				}
				driftByVariety[v.ID] = d
				out.Ref.Drift = append(out.Ref.Drift, d)
			}
		}
	}
	out.Ref.HasDrift = len(out.Ref.Drift) > 0

	for _, v := range varieties {
		var (
			demand, sales, processing, dining, other, safety float64
			liveD                                            = Round1(live[v.ID].DemandKg)
		)
		if published {
			if sn, ok := snaps[v.ID]; ok {
				demand = Round1(sn.DemandKg)
				sales = Round1(sn.SalesKg)
				processing = Round1(sn.ProcessingKg)
				dining = Round1(sn.DiningKg)
				other = Round1(sn.OtherKg)
				safety = Round1(sn.SafetyStockKg)
			}
		} else {
			agg := live[v.ID]
			demand = Round1(agg.DemandKg)
			sales = Round1(agg.SalesKg)
			processing = Round1(agg.ProcessingKg)
			dining = Round1(agg.DiningKg)
			other = Round1(agg.OtherKg)
			safety = Round1(v.SafetyStockKg)
		}
		plannedKg := planned[v.ID].HarvestKg
		actualKg := planned[v.ID].ActualKg
		supplyKg := Round1(plannedKg + safety)
		shortage, status, flags := judgeSupply(demand, plannedKg, safety)
		if _, ok := driftByVariety[v.ID]; ok {
			flags = append(flags, "drift")
		}
		out.Supply = append(out.Supply, dto.SupplyRow{
			VarietyID: v.ID, VarietyName: v.Name, Category: v.Category, Tier: v.Tier,
			DemandKg: demand, SalesKg: sales, ProcessingKg: processing, DiningKg: dining, OtherKg: other,
			SafetyStockKg: safety, PlannedHarvestKg: plannedKg, ActualHarvestKg: actualKg, SupplyKg: supplyKg,
			ShortageKg: shortage, Status: status, Flags: flags, LiveDemandKg: liveD,
		})
	}
	return out, nil
}

// BuildWarnings 根据供需对比与漂移生成预警文案（断档/偏紧/漂移），供看板与发布/刷新返回使用。
func BuildWarnings(supply []dto.SupplyRow, ref dto.DemandRef) []string {
	out := make([]string, 0)
	for _, r := range supply {
		switch r.Status {
		case "shortage":
			if HasFlag(r.Flags, "unplanned") {
				out = append(out, fmt.Sprintf("断档预警：%s 缺口 %.1f kg（未排产）", r.VarietyName, r.ShortageKg))
			} else {
				out = append(out, fmt.Sprintf("断档预警：%s 缺口 %.1f kg", r.VarietyName, r.ShortageKg))
			}
		case "risk":
			out = append(out, fmt.Sprintf("供应偏紧：%s 安全库存将被消耗", r.VarietyName))
		}
	}
	for _, d := range ref.Drift {
		if d.DeltaKg != 0 {
			msg := fmt.Sprintf("M1 需求已变化（%s %+.1f kg）", d.VarietyName, d.DeltaKg)
			if d.SafetyStockDeltaKg != 0 {
				msg += fmt.Sprintf("，安全库存 %+.1f kg", d.SafetyStockDeltaKg)
			}
			out = append(out, msg)
		} else if d.SafetyStockDeltaKg != 0 {
			out = append(out, fmt.Sprintf("品种安全库存已变化（%s %+.1f kg）", d.VarietyName, d.SafetyStockDeltaKg))
		}
	}
	return out
}

// HasFlag 判断标记是否存在于 flags 中。
func HasFlag(flags []string, flag string) bool {
	for _, f := range flags {
		if f == flag {
			return true
		}
	}
	return false
}

type planRowDB struct {
	ID                int64      `gorm:"column:id"`
	Week              string     `gorm:"column:week"`
	PlotID            int64      `gorm:"column:plot_id"`
	PlotName          string     `gorm:"column:plot_name"`
	VarietyID         int64      `gorm:"column:variety_id"`
	VarietyName       string     `gorm:"column:variety_name"`
	Category          string     `gorm:"column:category"`
	Tier              string     `gorm:"column:tier"`
	AreaMu            float64    `gorm:"column:area_mu"`
	SowDate           *time.Time `gorm:"column:sow_date"`
	TransplantDate    *time.Time `gorm:"column:transplant_date"`
	HarvestStart      *time.Time `gorm:"column:harvest_start"`
	HarvestEnd        *time.Time `gorm:"column:harvest_end"`
	OwnerUserID       *int64     `gorm:"column:owner_user_id"`
	OwnerName         string     `gorm:"column:owner_name"`
	ExpectedHarvestKg float64    `gorm:"column:expected_harvest_kg"`
	ActualHarvestKg   *float64   `gorm:"column:actual_harvest_kg"`
	Destination       string     `gorm:"column:destination"`
	Version           int        `gorm:"column:version"`
}

const planRowSelect = `SELECT pp.id, pp.week, pp.plot_id, pl.name AS plot_name,
	pp.variety_id, v.name AS variety_name, v.category, v.tier, pp.area_mu,
	pp.sow_date, pp.transplant_date, pp.harvest_start, pp.harvest_end,
	pp.owner_user_id, COALESCE(u.display_name, '') AS owner_name,
	pp.expected_harvest_kg, pp.actual_harvest_kg, pp.destination, pp.version
	FROM planting_plans pp
	JOIN plots pl ON pl.id = pp.plot_id
	JOIN varieties v ON v.id = pp.variety_id
	LEFT JOIN users u ON u.id = pp.owner_user_id
	WHERE pp.deleted_at IS NULL`

func fmtDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

func toPlanRowDTO(r planRowDB) dto.PlanRow {
	win := "—"
	if r.HarvestStart != nil && r.HarvestEnd != nil {
		win = r.HarvestStart.Format("01-02") + " ~ " + r.HarvestEnd.Format("01-02")
	}
	return dto.PlanRow{
		ID: r.ID, Week: r.Week, PlotID: r.PlotID, PlotName: r.PlotName,
		VarietyID: r.VarietyID, VarietyName: r.VarietyName, Category: r.Category, Tier: r.Tier,
		AreaMu: r.AreaMu, SowDate: fmtDate(r.SowDate), TransplantDate: fmtDate(r.TransplantDate),
		HarvestStart: fmtDate(r.HarvestStart), HarvestEnd: fmtDate(r.HarvestEnd), HarvestWindow: win,
		OwnerUserID: r.OwnerUserID, OwnerName: r.OwnerName,
		ExpectedHarvestKg: r.ExpectedHarvestKg, ActualHarvestKg: r.ActualHarvestKg,
		Destination: r.Destination, Version: r.Version,
	}
}

func loadPlanRows(db *gorm.DB, week string) ([]dto.PlanRow, error) {
	rows := make([]planRowDB, 0)
	err := db.Raw(planRowSelect+` AND pp.week = ?
		ORDER BY CASE v.tier WHEN '第一梯队' THEN 0 WHEN '第二梯队' THEN 1 ELSE 2 END, v.id, pp.id`, week).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]dto.PlanRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPlanRowDTO(r))
	}
	return out, nil
}

func (s *Service) rowByID(id int64) (dto.PlanRow, error) {
	var r planRowDB
	if err := s.DB.Raw(planRowSelect+` AND pp.id = ?`, id).Scan(&r).Error; err != nil {
		return dto.PlanRow{}, err
	}
	if r.ID == 0 {
		return dto.PlanRow{}, errs.NotFound("计划行不存在")
	}
	return toPlanRowDTO(r), nil
}

func (s *Service) buildWeekly(db *gorm.DB, wr weekRow) (dto.WeeklyPlans, error) {
	calc, err := computeSupply(db, wr)
	if err != nil {
		return dto.WeeklyPlans{}, err
	}
	rows, err := loadPlanRows(db, wr.Week)
	if err != nil {
		return dto.WeeklyPlans{}, err
	}
	return dto.WeeklyPlans{
		Week: wr.Week, Status: wr.Status, Version: wr.Version,
		DemandRef: calc.Ref, Supply: calc.Supply, Rows: rows,
	}, nil
}

// Weekly 返回指定周的完整计划聚合（周状态、需求引用、供需对比、计划行明细）。
func (s *Service) Weekly(week string) (dto.WeeklyPlans, error) {
	week = normalizeWeek(week)
	if _, _, err := platform.WeekRange(week); err != nil {
		return dto.WeeklyPlans{}, errs.BadRequest("业务周格式应为 YYYY-Www")
	}
	wr, err := ensureWeek(s.DB, week)
	if err != nil {
		return dto.WeeklyPlans{}, fmt.Errorf("ensure plan week: %w", err)
	}
	wp, err := s.buildWeekly(s.DB, wr)
	if err != nil {
		return dto.WeeklyPlans{}, fmt.Errorf("build weekly plans: %w", err)
	}
	return wp, nil
}
