package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"mancha/pkg/dto"
	"mancha/pkg/sse"
)

type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// apiClient 是桌面端访问 Gin 后端的 REST + SSE 客户端。
type apiClient struct {
	baseURL string
	hc      *http.Client
	token   string
}

func newAPIClient(baseURL string) apiClient {
	return apiClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		hc:      &http.Client{Timeout: 10 * time.Second},
	}
}

func (c apiClient) withToken(token string) apiClient {
	c.token = token
	return c
}

func (c apiClient) do(method, path string, body, out any, idemKey string) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.baseURL+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	return c.send(req, out)
}

func (c apiClient) send(req *http.Request, out any) error {
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接后端服务：%w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("后端响应格式异常（HTTP %d）", resp.StatusCode)
	}
	if resp.StatusCode >= 400 || env.Code != 0 {
		msg := env.Message
		if msg == "" {
			msg = fmt.Sprintf("请求失败（HTTP %d）", resp.StatusCode)
		}
		return errors.New(msg)
	}
	if out != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("解析响应数据失败：%w", err)
		}
	}
	return nil
}

func (c apiClient) Login(username, password string) (dto.LoginResponse, error) {
	var out dto.LoginResponse
	err := c.do(http.MethodPost, "/api/v1/auth/login", dto.LoginRequest{Username: username, Password: password}, &out, "")
	return out, err
}

func (c apiClient) Plots() ([]dto.Plot, error) {
	var out []dto.Plot
	err := c.do(http.MethodGet, "/api/v1/plots", nil, &out, "")
	return out, err
}

func (c apiClient) Varieties() ([]dto.Variety, error) {
	var out []dto.Variety
	err := c.do(http.MethodGet, "/api/v1/varieties", nil, &out, "")
	return out, err
}

func (c apiClient) Users() ([]dto.User, error) {
	var out []dto.User
	err := c.do(http.MethodGet, "/api/v1/users", nil, &out, "")
	return out, err
}

// UsersAll 返回全部账号（含已停用），供账号管理页使用（需 user:manage）。
func (c apiClient) UsersAll() ([]dto.User, error) {
	var out []dto.User
	err := c.do(http.MethodGet, "/api/v1/users?include_inactive=1", nil, &out, "")
	return out, err
}

func (c apiClient) Plans(week string) (dto.WeeklyPlans, error) {
	var out dto.WeeklyPlans
	err := c.do(http.MethodGet, "/api/v1/plans?week="+url.QueryEscape(week), nil, &out, "")
	return out, err
}

func (c apiClient) CreatePlanRow(req dto.PlanRowRequest) (dto.PlanRow, error) {
	var out dto.PlanRow
	err := c.do(http.MethodPost, "/api/v1/plans", req, &out, "")
	return out, err
}

func (c apiClient) UpdatePlanRow(id int64, req dto.UpdatePlanRowRequest) (dto.PlanRow, error) {
	var out dto.PlanRow
	err := c.do(http.MethodPatch, "/api/v1/plans/"+strconv.FormatInt(id, 10), req, &out, "")
	return out, err
}

func (c apiClient) DeletePlanRow(id int64) error {
	return c.do(http.MethodDelete, "/api/v1/plans/"+strconv.FormatInt(id, 10), nil, nil, "")
}

func (c apiClient) PublishPlanWeek(week string, version int, idemKey string) (dto.PublishResult, error) {
	var out dto.PublishResult
	err := c.do(http.MethodPost, "/api/v1/plan-weeks/"+url.PathEscape(week)+"/publish",
		dto.PlanWeekActionRequest{Version: version}, &out, idemKey)
	return out, err
}

func (c apiClient) UnpublishPlanWeek(week string, version int) (dto.PlanWeekResult, error) {
	var out dto.PlanWeekResult
	err := c.do(http.MethodPost, "/api/v1/plan-weeks/"+url.PathEscape(week)+"/unpublish",
		dto.PlanWeekActionRequest{Version: version}, &out, "")
	return out, err
}

func (c apiClient) RefreshPlanDemand(week string, version int) (dto.PlanWeekResult, error) {
	var out dto.PlanWeekResult
	err := c.do(http.MethodPost, "/api/v1/plan-weeks/"+url.PathEscape(week)+"/refresh-demand",
		dto.PlanWeekActionRequest{Version: version}, &out, "")
	return out, err
}

func (c apiClient) Demands(week string) ([]dto.DemandEntryDTO, error) {
	var out []dto.DemandEntryDTO
	err := c.do(http.MethodGet, "/api/v1/demands?week="+url.QueryEscape(week), nil, &out, "")
	return out, err
}

func (c apiClient) DemandSummary(week string) (dto.DemandSummary, error) {
	var out dto.DemandSummary
	err := c.do(http.MethodGet, "/api/v1/demands/summary?week="+url.QueryEscape(week), nil, &out, "")
	return out, err
}

func (c apiClient) CreateDemand(req dto.CreateDemandRequest) (dto.DemandEntryDTO, error) {
	var out dto.DemandEntryDTO
	err := c.do(http.MethodPost, "/api/v1/demands", req, &out, "")
	return out, err
}

func (c apiClient) DeleteDemand(id int64) error {
	return c.do(http.MethodDelete, "/api/v1/demands/"+strconv.FormatInt(id, 10), nil, nil, "")
}

func (c apiClient) Tasks(week string) ([]dto.TaskDTO, error) {
	var out []dto.TaskDTO
	path := "/api/v1/tasks"
	if week != "" {
		path += "?week=" + url.QueryEscape(week)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) CreateTask(req dto.CreateTaskRequest, idemKey string) (dto.TaskDTO, error) {
	var out dto.TaskDTO
	err := c.do(http.MethodPost, "/api/v1/tasks", req, &out, idemKey)
	return out, err
}

func (c apiClient) SetTaskStatus(id int64, status string, idemKey string) (dto.TaskDTO, error) {
	var out dto.TaskDTO
	err := c.do(http.MethodPatch, "/api/v1/tasks/"+strconv.FormatInt(id, 10)+"/status",
		dto.TaskStatusRequest{Status: status}, &out, idemKey)
	return out, err
}

// Executions 查询执行记录；taskID=0 表示全部任务，week 非空时按任务截止日期所在周筛选。
func (c apiClient) Executions(taskID int64, week string) ([]dto.ExecutionRecordDTO, error) {
	var out []dto.ExecutionRecordDTO
	q := url.Values{}
	if taskID > 0 {
		q.Set("task_id", strconv.FormatInt(taskID, 10))
	}
	if week != "" {
		q.Set("week", week)
	}
	path := "/api/v1/executions"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) CreateExecution(taskID int64, req dto.CreateExecutionRequest, idemKey string) (dto.ExecutionRecordDTO, error) {
	var out dto.ExecutionRecordDTO
	err := c.do(http.MethodPost, "/api/v1/tasks/"+strconv.FormatInt(taskID, 10)+"/executions", req, &out, idemKey)
	return out, err
}

func (c apiClient) UpdateExecution(id int64, req dto.UpdateExecutionRequest) (dto.ExecutionRecordDTO, error) {
	var out dto.ExecutionRecordDTO
	err := c.do(http.MethodPatch, "/api/v1/executions/"+strconv.FormatInt(id, 10), req, &out, "")
	return out, err
}

func (c apiClient) DeleteExecution(id int64) error {
	return c.do(http.MethodDelete, "/api/v1/executions/"+strconv.FormatInt(id, 10), nil, nil, "")
}

// Inspections 查询检查单；week 非空时按检查日期所在 ISO 周筛选。
func (c apiClient) Inspections(week string) ([]dto.InspectionDTO, error) {
	var out []dto.InspectionDTO
	path := "/api/v1/inspections"
	if week != "" {
		path += "?week=" + url.QueryEscape(week)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) CreateInspection(req dto.CreateInspectionRequest, idemKey string) (dto.InspectionDTO, error) {
	var out dto.InspectionDTO
	err := c.do(http.MethodPost, "/api/v1/inspections", req, &out, idemKey)
	return out, err
}

func (c apiClient) UpdateInspection(id int64, req dto.UpdateInspectionRequest) (dto.InspectionDTO, error) {
	var out dto.InspectionDTO
	err := c.do(http.MethodPatch, "/api/v1/inspections/"+strconv.FormatInt(id, 10), req, &out, "")
	return out, err
}

func (c apiClient) DeleteInspection(id int64) error {
	return c.do(http.MethodDelete, "/api/v1/inspections/"+strconv.FormatInt(id, 10), nil, nil, "")
}

// Rectifications 查询整改单；inspectionID=0 表示全部检查单。
func (c apiClient) Rectifications(inspectionID int64) ([]dto.RectificationDTO, error) {
	var out []dto.RectificationDTO
	path := "/api/v1/rectifications"
	if inspectionID > 0 {
		path += "?inspection_id=" + strconv.FormatInt(inspectionID, 10)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) CreateRectification(req dto.CreateRectificationRequest, idemKey string) (dto.RectificationDTO, error) {
	var out dto.RectificationDTO
	err := c.do(http.MethodPost, "/api/v1/rectifications", req, &out, idemKey)
	return out, err
}

func (c apiClient) Rectify(id int64, req dto.RectifyRequest) (dto.RectificationDTO, error) {
	var out dto.RectificationDTO
	err := c.do(http.MethodPatch, "/api/v1/rectifications/"+strconv.FormatInt(id, 10)+"/rectify", req, &out, "")
	return out, err
}

func (c apiClient) ReviewRectification(id int64, req dto.ReviewRequest) (dto.RectificationDTO, error) {
	var out dto.RectificationDTO
	err := c.do(http.MethodPatch, "/api/v1/rectifications/"+strconv.FormatInt(id, 10)+"/review", req, &out, "")
	return out, err
}

func (c apiClient) EscalateRectification(id int64, req dto.EscalateRequest) (dto.RectificationDTO, error) {
	var out dto.RectificationDTO
	err := c.do(http.MethodPatch, "/api/v1/rectifications/"+strconv.FormatInt(id, 10)+"/escalate", req, &out, "")
	return out, err
}

func (c apiClient) DeleteRectification(id int64) error {
	return c.do(http.MethodDelete, "/api/v1/rectifications/"+strconv.FormatInt(id, 10), nil, nil, "")
}

// UploadImage 直接上传本地图片文件（不压缩，供接口测试与大尺寸原图使用）。
func (c apiClient) UploadImage(path string) (dto.UploadResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return dto.UploadResult{}, fmt.Errorf("读取图片失败：%w", err)
	}
	return c.UploadImageBytes(filepath.Base(path), data)
}

// UploadImageBytes 以 multipart/form-data（字段 file）上传图片字节。
func (c apiClient) UploadImageBytes(name string, data []byte) (dto.UploadResult, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		return dto.UploadResult{}, err
	}
	if _, err := fw.Write(data); err != nil {
		return dto.UploadResult{}, err
	}
	if err := mw.Close(); err != nil {
		return dto.UploadResult{}, err
	}
	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v1/uploads", &buf)
	if err != nil {
		return dto.UploadResult{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	var out dto.UploadResult
	if err := c.send(req, &out); err != nil {
		return dto.UploadResult{}, err
	}
	return out, nil
}

func (c apiClient) Summary(week string) (dto.DashboardSummary, error) {
	var out dto.DashboardSummary
	err := c.do(http.MethodGet, "/api/v1/dashboard/summary?week="+url.QueryEscape(week), nil, &out, "")
	return out, err
}

// Breakdown 拉取 M5 按人/地块/品种的绩效明细（只读）。
func (c apiClient) Breakdown(week string) (dto.PerformanceBreakdown, error) {
	var out dto.PerformanceBreakdown
	err := c.do(http.MethodGet, "/api/v1/dashboard/breakdown?week="+url.QueryEscape(week), nil, &out, "")
	return out, err
}

// ReviewDraft 读取周复盘草案（M1-M5 汇总，只读）。
func (c apiClient) ReviewDraft(week string) (dto.WeekReviewDraft, error) {
	var out dto.WeekReviewDraft
	err := c.do(http.MethodGet, "/api/v1/plan-weeks/"+url.PathEscape(week)+"/review", nil, &out, "")
	return out, err
}

// SubmitReview 提交周复盘：确认采收量回写 M2 并关闭周。
func (c apiClient) SubmitReview(week string, req dto.WeekReviewSubmitRequest, idemKey string) (dto.WeekReviewResult, error) {
	var out dto.WeekReviewResult
	err := c.do(http.MethodPost, "/api/v1/plan-weeks/"+url.PathEscape(week)+"/review", req, &out, idemKey)
	return out, err
}

// ReopenWeek 撤回复盘：closed → published，以便重新提交复盘。
func (c apiClient) ReopenWeek(week string, version int) (dto.PlanWeekResult, error) {
	var out dto.PlanWeekResult
	err := c.do(http.MethodPost, "/api/v1/plan-weeks/"+url.PathEscape(week)+"/reopen",
		dto.PlanWeekActionRequest{Version: version}, &out, "")
	return out, err
}

// ===== M6 库存 / M8 加工 / M11 试种（P1）=====

func (c apiClient) InventoryBatches(kind string) ([]dto.InventoryBatchDTO, error) {
	var out []dto.InventoryBatchDTO
	path := "/api/v1/inventory/batches"
	if kind != "" {
		path += "?kind=" + url.QueryEscape(kind)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) InventoryMovements(batchID int64) ([]dto.InventoryMovementDTO, error) {
	var out []dto.InventoryMovementDTO
	err := c.do(http.MethodGet, "/api/v1/inventory/movements?batch_id="+strconv.FormatInt(batchID, 10), nil, &out, "")
	return out, err
}

func (c apiClient) CreateInventoryBatch(req dto.CreateInventoryBatchRequest, idemKey string) (dto.InventoryBatchDTO, error) {
	var out dto.InventoryBatchDTO
	err := c.do(http.MethodPost, "/api/v1/inventory/batches", req, &out, idemKey)
	return out, err
}

func (c apiClient) CreateInventoryMovement(req dto.CreateInventoryMovementRequest, idemKey string) (dto.InventoryMovementDTO, error) {
	var out dto.InventoryMovementDTO
	err := c.do(http.MethodPost, "/api/v1/inventory/movements", req, &out, idemKey)
	return out, err
}

func (c apiClient) ProcessingBatches() ([]dto.ProcessingBatchDTO, error) {
	var out []dto.ProcessingBatchDTO
	err := c.do(http.MethodGet, "/api/v1/processing/batches", nil, &out, "")
	return out, err
}

func (c apiClient) CreateProcessingBatch(req dto.CreateProcessingBatchRequest, idemKey string) (dto.ProcessingBatchDTO, error) {
	var out dto.ProcessingBatchDTO
	err := c.do(http.MethodPost, "/api/v1/processing/batches", req, &out, idemKey)
	return out, err
}

func (c apiClient) CheckProcessingBatch(id int64, req dto.ProcessingCheckRequest) (dto.ProcessingBatchDTO, error) {
	var out dto.ProcessingBatchDTO
	err := c.do(http.MethodPost, "/api/v1/processing/batches/"+strconv.FormatInt(id, 10)+"/check", req, &out, "")
	return out, err
}

func (c apiClient) ProcessingIssues(batchID int64) ([]dto.ProcessingIssueDTO, error) {
	var out []dto.ProcessingIssueDTO
	path := "/api/v1/processing/issues"
	if batchID > 0 {
		path += "?batch_id=" + strconv.FormatInt(batchID, 10)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) IssueProcessingBatch(id int64, req dto.CreateProcessingIssueRequest, idemKey string) (dto.ProcessingBatchDTO, error) {
	var out dto.ProcessingBatchDTO
	err := c.do(http.MethodPost, "/api/v1/processing/batches/"+strconv.FormatInt(id, 10)+"/issue", req, &out, idemKey)
	return out, err
}

func (c apiClient) SOPDocuments() ([]dto.SOPDocumentDTO, error) {
	var out []dto.SOPDocumentDTO
	err := c.do(http.MethodGet, "/api/v1/training/sop", nil, &out, "")
	return out, err
}

func (c apiClient) CreateSOPDocument(req dto.CreateSOPDocumentRequest, idemKey string) (dto.SOPDocumentDTO, error) {
	var out dto.SOPDocumentDTO
	err := c.do(http.MethodPost, "/api/v1/training/sop", req, &out, idemKey)
	return out, err
}

func (c apiClient) PublishSOPDocument(id int64) (dto.SOPDocumentDTO, error) {
	var out dto.SOPDocumentDTO
	err := c.do(http.MethodPost, "/api/v1/training/sop/"+strconv.FormatInt(id, 10)+"/publish", nil, &out, "")
	return out, err
}

func (c apiClient) TrainingSessions() ([]dto.TrainingSessionDTO, error) {
	var out []dto.TrainingSessionDTO
	err := c.do(http.MethodGet, "/api/v1/training/sessions", nil, &out, "")
	return out, err
}

func (c apiClient) CreateTrainingSession(req dto.CreateTrainingSessionRequest, idemKey string) (dto.TrainingSessionDTO, error) {
	var out dto.TrainingSessionDTO
	err := c.do(http.MethodPost, "/api/v1/training/sessions", req, &out, idemKey)
	return out, err
}

func (c apiClient) TrainingAttendances(sessionID int64) ([]dto.TrainingAttendanceDTO, error) {
	var out []dto.TrainingAttendanceDTO
	path := "/api/v1/training/attendances"
	if sessionID > 0 {
		path += "?session_id=" + strconv.FormatInt(sessionID, 10)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) RecordAttendance(sessionID int64, req dto.CreateTrainingAttendanceRequest, idemKey string) (dto.TrainingAttendanceDTO, error) {
	var out dto.TrainingAttendanceDTO
	err := c.do(http.MethodPost, "/api/v1/training/sessions/"+strconv.FormatInt(sessionID, 10)+"/attendances", req, &out, idemKey)
	return out, err
}

func (c apiClient) TrainingStats() (dto.TrainingStats, error) {
	var out dto.TrainingStats
	err := c.do(http.MethodGet, "/api/v1/training/stats", nil, &out, "")
	return out, err
}

func (c apiClient) StaffDuties() ([]dto.StaffDutyDTO, error) {
	var out []dto.StaffDutyDTO
	err := c.do(http.MethodGet, "/api/v1/people/duties", nil, &out, "")
	return out, err
}

func (c apiClient) CreateStaffDuty(req dto.CreateStaffDutyRequest, idemKey string) (dto.StaffDutyDTO, error) {
	var out dto.StaffDutyDTO
	err := c.do(http.MethodPost, "/api/v1/people/duties", req, &out, idemKey)
	return out, err
}

func (c apiClient) StaffHandovers() ([]dto.StaffHandoverDTO, error) {
	var out []dto.StaffHandoverDTO
	err := c.do(http.MethodGet, "/api/v1/people/handovers", nil, &out, "")
	return out, err
}

func (c apiClient) CreateStaffHandover(req dto.CreateStaffHandoverRequest, idemKey string) (dto.StaffHandoverDTO, error) {
	var out dto.StaffHandoverDTO
	err := c.do(http.MethodPost, "/api/v1/people/handovers", req, &out, idemKey)
	return out, err
}

func (c apiClient) ConfirmStaffHandover(id int64) (dto.StaffHandoverDTO, error) {
	var out dto.StaffHandoverDTO
	err := c.do(http.MethodPost, "/api/v1/people/handovers/"+strconv.FormatInt(id, 10)+"/confirm", nil, &out, "")
	return out, err
}

func (c apiClient) DisciplineWarnings() ([]dto.DisciplineWarningDTO, error) {
	var out []dto.DisciplineWarningDTO
	err := c.do(http.MethodGet, "/api/v1/people/warnings", nil, &out, "")
	return out, err
}

func (c apiClient) CreateDisciplineWarning(req dto.CreateDisciplineWarningRequest, idemKey string) (dto.DisciplineWarningDTO, error) {
	var out dto.DisciplineWarningDTO
	err := c.do(http.MethodPost, "/api/v1/people/warnings", req, &out, idemKey)
	return out, err
}

func (c apiClient) AcknowledgeDisciplineWarning(id int64) (dto.DisciplineWarningDTO, error) {
	var out dto.DisciplineWarningDTO
	err := c.do(http.MethodPost, "/api/v1/people/warnings/"+strconv.FormatInt(id, 10)+"/acknowledge", nil, &out, "")
	return out, err
}

func (c apiClient) ImprovementPlans() ([]dto.ImprovementPlanDTO, error) {
	var out []dto.ImprovementPlanDTO
	err := c.do(http.MethodGet, "/api/v1/people/improvements", nil, &out, "")
	return out, err
}

func (c apiClient) StartImprovement(warningID int64, req dto.StartImprovementRequest, idemKey string) (dto.ImprovementPlanDTO, error) {
	var out dto.ImprovementPlanDTO
	err := c.do(http.MethodPost, "/api/v1/people/warnings/"+strconv.FormatInt(warningID, 10)+"/improvements", req, &out, idemKey)
	return out, err
}

func (c apiClient) ReviewImprovement(id int64, req dto.ReviewImprovementRequest) (dto.ImprovementPlanDTO, error) {
	var out dto.ImprovementPlanDTO
	err := c.do(http.MethodPost, "/api/v1/people/improvements/"+strconv.FormatInt(id, 10)+"/review", req, &out, "")
	return out, err
}

func (c apiClient) PeopleStats() (dto.PeopleStats, error) {
	var out dto.PeopleStats
	err := c.do(http.MethodGet, "/api/v1/people/stats", nil, &out, "")
	return out, err
}

func (c apiClient) TrialBatches() ([]dto.TrialBatchDTO, error) {
	var out []dto.TrialBatchDTO
	err := c.do(http.MethodGet, "/api/v1/trial/batches", nil, &out, "")
	return out, err
}

func (c apiClient) CreateTrialBatch(req dto.CreateTrialBatchRequest, idemKey string) (dto.TrialBatchDTO, error) {
	var out dto.TrialBatchDTO
	err := c.do(http.MethodPost, "/api/v1/trial/batches", req, &out, idemKey)
	return out, err
}

func (c apiClient) DecideTrialBatch(id int64, req dto.TrialDecisionRequest) (dto.TrialBatchDTO, error) {
	var out dto.TrialBatchDTO
	err := c.do(http.MethodPost, "/api/v1/trial/batches/"+strconv.FormatInt(id, 10)+"/decide", req, &out, "")
	return out, err
}

// ===== M7 销售与配送 =====

func (c apiClient) SalesCustomers() ([]dto.SalesCustomerDTO, error) {
	var out []dto.SalesCustomerDTO
	err := c.do(http.MethodGet, "/api/v1/sales/customers", nil, &out, "")
	return out, err
}

func (c apiClient) CreateSalesCustomer(req dto.CreateSalesCustomerRequest, idemKey string) (dto.SalesCustomerDTO, error) {
	var out dto.SalesCustomerDTO
	err := c.do(http.MethodPost, "/api/v1/sales/customers", req, &out, idemKey)
	return out, err
}

func (c apiClient) SalesOrders(status string) ([]dto.SalesOrderDTO, error) {
	var out []dto.SalesOrderDTO
	path := "/api/v1/sales/orders"
	if status != "" {
		path += "?status=" + url.QueryEscape(status)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) CreateSalesOrder(req dto.CreateSalesOrderRequest, idemKey string) (dto.SalesOrderDTO, error) {
	var out dto.SalesOrderDTO
	err := c.do(http.MethodPost, "/api/v1/sales/orders", req, &out, idemKey)
	return out, err
}

func (c apiClient) SalesOrderAction(id int64, action string) (dto.SalesOrderDTO, error) {
	var out dto.SalesOrderDTO
	path := "/api/v1/sales/orders/" + strconv.FormatInt(id, 10) + "/" + action
	err := c.do(http.MethodPost, path, struct{}{}, &out, "")
	return out, err
}

func (c apiClient) DeliverSalesOrder(id int64, req dto.SalesDeliverRequest) (dto.SalesOrderDTO, error) {
	var out dto.SalesOrderDTO
	path := "/api/v1/sales/orders/" + strconv.FormatInt(id, 10) + "/deliver"
	err := c.do(http.MethodPost, path, req, &out, "")
	return out, err
}

func (c apiClient) SalesDeliveries(orderID int64) ([]dto.SalesDeliveryDTO, error) {
	var out []dto.SalesDeliveryDTO
	path := "/api/v1/sales/deliveries"
	if orderID > 0 {
		path += "?order_id=" + strconv.FormatInt(orderID, 10)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

// ===== M12 报表驾驶舱 =====

func (c apiClient) ReportCockpit(week string) (dto.ReportCockpit, error) {
	var out dto.ReportCockpit
	path := "/api/v1/reports/cockpit"
	if week != "" {
		path += "?week=" + url.QueryEscape(week)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) ReportWeekly(week string) (dto.ReportDTO, error) {
	var out dto.ReportDTO
	path := "/api/v1/reports/weekly"
	if week != "" {
		path += "?week=" + url.QueryEscape(week)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) ReportMonthly(month string) (dto.ReportDTO, error) {
	var out dto.ReportDTO
	path := "/api/v1/reports/monthly"
	if month != "" {
		path += "?month=" + url.QueryEscape(month)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) ReportSnapshots(kind string, limit int) ([]dto.ReportSnapshotDTO, error) {
	var out []dto.ReportSnapshotDTO
	q := url.Values{}
	if kind != "" {
		q.Set("kind", kind)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/api/v1/reports/snapshots"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) GenerateReportSnapshot(kind, period, idemKey string) (dto.ReportSnapshotDTO, error) {
	var out dto.ReportSnapshotDTO
	err := c.do(http.MethodPost, "/api/v1/reports/snapshots", dto.CreateReportSnapshotRequest{Kind: kind, Period: period}, &out, idemKey)
	return out, err
}

// ReportExport 下载报表 CSV（接口返回 text/csv 附件，不包 JSON envelope）；返回文件名与内容。
func (c apiClient) ReportExport(kind, period string) (string, []byte, error) {
	q := url.Values{}
	q.Set("kind", kind)
	if period != "" {
		q.Set("period", period)
	}
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/reports/export?"+q.Encode(), nil)
	if err != nil {
		return "", nil, err
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("无法连接后端服务：%w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", nil, err
	}
	if resp.StatusCode >= 400 {
		var env envelope
		if json.Unmarshal(raw, &env) == nil && env.Message != "" {
			return "", nil, errors.New(env.Message)
		}
		return "", nil, fmt.Errorf("导出失败（HTTP %d）", resp.StatusCode)
	}
	name := kind + "-" + period + ".csv"
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if i := strings.Index(cd, `filename="`); i >= 0 {
			rest := cd[i+len(`filename="`):]
			if j := strings.Index(rest, `"`); j >= 0 && j > 0 {
				name = rest[:j]
			}
		}
	}
	return name, raw, nil
}

// ===== M13 餐饮休闲 =====

func (c apiClient) DiningDishes() ([]dto.DiningDishDTO, error) {
	var out []dto.DiningDishDTO
	err := c.do(http.MethodGet, "/api/v1/dining/dishes", nil, &out, "")
	return out, err
}

func (c apiClient) CreateDiningDish(req dto.CreateDiningDishRequest, idemKey string) (dto.DiningDishDTO, error) {
	var out dto.DiningDishDTO
	err := c.do(http.MethodPost, "/api/v1/dining/dishes", req, &out, idemKey)
	return out, err
}

func (c apiClient) DiningMenu(date string) ([]dto.DiningMenuEntryDTO, error) {
	var out []dto.DiningMenuEntryDTO
	path := "/api/v1/dining/menu"
	if date != "" {
		path += "?date=" + url.QueryEscape(date)
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) AddDiningMenu(req dto.CreateDiningMenuRequest, idemKey string) (dto.DiningMenuEntryDTO, error) {
	var out dto.DiningMenuEntryDTO
	err := c.do(http.MethodPost, "/api/v1/dining/menu", req, &out, idemKey)
	return out, err
}

func (c apiClient) RemoveDiningMenu(id int64) ([]dto.DiningMenuEntryDTO, error) {
	var out []dto.DiningMenuEntryDTO
	err := c.do(http.MethodDelete, "/api/v1/dining/menu/"+strconv.FormatInt(id, 10), nil, &out, "")
	return out, err
}

func (c apiClient) DiningHygiene() ([]dto.DiningHygieneDTO, error) {
	var out []dto.DiningHygieneDTO
	err := c.do(http.MethodGet, "/api/v1/dining/hygiene", nil, &out, "")
	return out, err
}

func (c apiClient) CreateDiningHygiene(req dto.CreateDiningHygieneRequest, idemKey string) (dto.DiningHygieneDTO, error) {
	var out dto.DiningHygieneDTO
	err := c.do(http.MethodPost, "/api/v1/dining/hygiene", req, &out, idemKey)
	return out, err
}

func (c apiClient) RectifyDiningHygiene(id int64) (dto.DiningHygieneDTO, error) {
	var out dto.DiningHygieneDTO
	err := c.do(http.MethodPost, "/api/v1/dining/hygiene/"+strconv.FormatInt(id, 10)+"/rectify", nil, &out, "")
	return out, err
}

func (c apiClient) DiningPurchases() ([]dto.DiningPurchaseDTO, error) {
	var out []dto.DiningPurchaseDTO
	err := c.do(http.MethodGet, "/api/v1/dining/purchases", nil, &out, "")
	return out, err
}

func (c apiClient) CreateDiningPurchase(req dto.CreateDiningPurchaseRequest, idemKey string) (dto.DiningPurchaseDTO, error) {
	var out dto.DiningPurchaseDTO
	err := c.do(http.MethodPost, "/api/v1/dining/purchases", req, &out, idemKey)
	return out, err
}

func (c apiClient) DiningReservations(date, status string) ([]dto.DiningReservationDTO, error) {
	var out []dto.DiningReservationDTO
	q := url.Values{}
	if date != "" {
		q.Set("date", date)
	}
	if status != "" {
		q.Set("status", status)
	}
	path := "/api/v1/dining/reservations"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) CreateDiningReservation(req dto.CreateDiningReservationRequest, idemKey string) (dto.DiningReservationDTO, error) {
	var out dto.DiningReservationDTO
	err := c.do(http.MethodPost, "/api/v1/dining/reservations", req, &out, idemKey)
	return out, err
}

func (c apiClient) SetDiningReservationStatus(id int64, status string) (dto.DiningReservationDTO, error) {
	var out dto.DiningReservationDTO
	err := c.do(http.MethodPost, "/api/v1/dining/reservations/"+strconv.FormatInt(id, 10)+"/status",
		dto.DiningReservationStatusRequest{Status: status}, &out, "")
	return out, err
}

func (c apiClient) DiningStats() (dto.DiningStats, error) {
	var out dto.DiningStats
	err := c.do(http.MethodGet, "/api/v1/dining/stats", nil, &out, "")
	return out, err
}

// ===== 运营增强：审计日志 =====

// auditQuery 组装审计日志过滤参数；空值不发送，由服务端取默认。
func auditQuery(action, entity, userID, from, to, keyword string) url.Values {
	q := url.Values{}
	if action != "" {
		q.Set("action", action)
	}
	if entity != "" {
		q.Set("entity", entity)
	}
	if userID != "" {
		q.Set("user_id", userID)
	}
	if from != "" {
		q.Set("from", from)
	}
	if to != "" {
		q.Set("to", to)
	}
	if keyword != "" {
		q.Set("q", keyword)
	}
	return q
}

func (c apiClient) AuditLogs(action, entity, userID, from, to, keyword string, page, pageSize int) (dto.AuditLogPage, error) {
	var out dto.AuditLogPage
	q := auditQuery(action, entity, userID, from, to, keyword)
	if page > 0 {
		q.Set("page", strconv.Itoa(page))
	}
	if pageSize > 0 {
		q.Set("page_size", strconv.Itoa(pageSize))
	}
	path := "/api/v1/audit-logs"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	err := c.do(http.MethodGet, path, nil, &out, "")
	return out, err
}

func (c apiClient) AuditFacets() (dto.AuditFacets, error) {
	var out dto.AuditFacets
	err := c.do(http.MethodGet, "/api/v1/audit-logs/facets", nil, &out, "")
	return out, err
}

// AuditExport 下载审计日志 CSV（接口返回 text/csv 附件，不包 JSON envelope）；返回文件名与内容。
func (c apiClient) AuditExport(action, entity, userID, from, to, keyword string) (string, []byte, error) {
	path := "/api/v1/audit-logs/export"
	if enc := auditQuery(action, entity, userID, from, to, keyword).Encode(); enc != "" {
		path += "?" + enc
	}
	req, err := http.NewRequest(http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return "", nil, err
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("无法连接后端服务：%w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", nil, err
	}
	if resp.StatusCode >= 400 {
		var env envelope
		if json.Unmarshal(raw, &env) == nil && env.Message != "" {
			return "", nil, errors.New(env.Message)
		}
		return "", nil, fmt.Errorf("导出失败（HTTP %d）", resp.StatusCode)
	}
	name := "audit-logs.csv"
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if i := strings.Index(cd, `filename="`); i >= 0 {
			rest := cd[i+len(`filename="`):]
			if j := strings.Index(rest, `"`); j >= 0 && j > 0 {
				name = rest[:j]
			}
		}
	}
	return name, raw, nil
}

// ===== 运营增强：账号管理 =====

// CreateUser 新建账号（需 user:manage）；返回创建后的账号资料。
func (c apiClient) CreateUser(req dto.CreateUserRequest) (dto.User, error) {
	var out dto.User
	err := c.do(http.MethodPost, "/api/v1/users", req, &out, "")
	return out, err
}

// UpdateUser 修改账号姓名、角色或启停用状态（需 user:manage）。
func (c apiClient) UpdateUser(id int64, req dto.UpdateUserRequest) (dto.User, error) {
	var out dto.User
	err := c.do(http.MethodPatch, "/api/v1/users/"+strconv.FormatInt(id, 10), req, &out, "")
	return out, err
}

// ResetUserPassword 管理员重置指定账号密码（需 user:manage）。
func (c apiClient) ResetUserPassword(id int64, password string) error {
	return c.do(http.MethodPost, "/api/v1/users/"+strconv.FormatInt(id, 10)+"/reset-password",
		dto.ResetPasswordRequest{Password: password}, nil, "")
}

// ChangePassword 当前登录用户自助修改密码。
func (c apiClient) ChangePassword(oldPassword, newPassword string) error {
	return c.do(http.MethodPost, "/api/v1/auth/password",
		dto.ChangePasswordRequest{OldPassword: oldPassword, NewPassword: newPassword}, nil, "")
}

// streamEvents 建立 SSE 长连接，断线后自动重连，直到 ctx 取消。
// onStatus / onEvent 在读取 goroutine 中回调，调用方需自行切回 UI 主线程。
func (c apiClient) streamEvents(ctx context.Context, topics string, onStatus func(bool), onEvent func(sse.Event)) {
	sc := &http.Client{Transport: &http.Transport{Proxy: nil}}
	endpoint := c.baseURL + "/api/v1/events?topics=" + url.QueryEscape(topics)
	for ctx.Err() == nil {
		err := c.readStream(ctx, sc, endpoint, onStatus, onEvent)
		onStatus(false)
		if ctx.Err() != nil {
			return
		}
		_ = err
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (c apiClient) readStream(ctx context.Context, hc *http.Client, endpoint string, onStatus func(bool), onEvent func(sse.Event)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("sse: http %d", resp.StatusCode)
	}
	onStatus(true)
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	eventName := ""
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if eventName == "hello" || data == "" {
				continue
			}
			var ev sse.Event
			if json.Unmarshal([]byte(data), &ev) == nil {
				onEvent(ev)
			}
		case line == "":
			eventName = ""
		}
	}
	return scanner.Err()
}
