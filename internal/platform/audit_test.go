package platform

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func auditTestContext(rawQuery string) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/audit-logs?"+rawQuery, nil)
	return c
}

func TestParseAuditFilter(t *testing.T) {
	f, err := parseAuditFilter(auditTestContext(""))
	if err != nil {
		t.Fatalf("默认参数应合法：%v", err)
	}
	if f.Page != 1 || f.PageSize != auditDefaultPageSize || f.UserID != "" || f.From != "" || f.To != "" {
		t.Fatalf("默认过滤条件异常：%+v", f)
	}

	f, err = parseAuditFilter(auditTestContext("action=auth.login&entity=user&user_id=3&from=2026-12-01&to=2026-12-21&q=login&page=2&page_size=50"))
	if err != nil {
		t.Fatalf("完整参数应合法：%v", err)
	}
	if f.Action != "auth.login" || f.Entity != "user" || f.UserID != "3" || f.From != "2026-12-01" || f.To != "2026-12-21" ||
		f.Keyword != "login" || f.Page != 2 || f.PageSize != 50 {
		t.Fatalf("过滤条件解析异常：%+v", f)
	}

	// user_id=0 表示系统写入；负数与非法值拒绝。
	if f, err = parseAuditFilter(auditTestContext("user_id=0")); err != nil || f.UserID != "0" {
		t.Fatalf("user_id=0 应表示系统：%+v err=%v", f, err)
	}
	for _, q := range []string{
		"page=0", "page=-1", "page=abc", "page_size=0", "page_size=101", "page_size=x",
		"user_id=-2", "user_id=boss", "from=2026-13-01", "to=2026-12-32", "from=2026-12-22&to=2026-12-21",
	} {
		if _, err := parseAuditFilter(auditTestContext(q)); err == nil {
			t.Fatalf("非法参数 %q 应报错", q)
		}
	}
}

func TestAuditWhere(t *testing.T) {
	where, args := auditWhere(auditFilter{})
	if where != "TRUE" || len(args) != 0 {
		t.Fatalf("无过滤条件应返回 TRUE，得到 %q %v", where, args)
	}

	where, args = auditWhere(auditFilter{Action: "auth.login", Entity: "user", UserID: "0"})
	if !strings.Contains(where, "al.action = ?") || !strings.Contains(where, "al.entity = ?") || !strings.Contains(where, "al.user_id IS NULL") {
		t.Fatalf("系统写入过滤 SQL 异常：%s", where)
	}
	if len(args) != 2 || args[0] != "auth.login" || args[1] != "user" {
		t.Fatalf("过滤参数异常：%v", args)
	}

	where, args = auditWhere(auditFilter{UserID: "7"})
	if !strings.Contains(where, "al.user_id = ?") || len(args) != 1 || args[0] != "7" {
		t.Fatalf("用户过滤异常：%s %v", where, args)
	}

	// 日期按本地日界含首含尾：to 次日零点开区间。
	where, args = auditWhere(auditFilter{From: "2026-12-21", To: "2026-12-21"})
	if len(args) != 2 {
		t.Fatalf("日期参数数量异常：%v", args)
	}
	start, ok1 := args[0].(time.Time)
	end, ok2 := args[1].(time.Time)
	if !ok1 || !ok2 {
		t.Fatalf("日期参数应为 time.Time：%#v", args)
	}
	if start.Format("2006-01-02 15:04") != "2026-12-21 00:00" {
		t.Fatalf("起始时间异常：%s", start)
	}
	if end.Format("2006-01-02 15:04") != "2026-12-22 00:00" {
		t.Fatalf("结束时间应为次日零点开区间：%s", end)
	}
	if !strings.Contains(where, "al.created_at >= ?") || !strings.Contains(where, "al.created_at < ?") {
		t.Fatalf("日期条件 SQL 异常：%s", where)
	}

	// 关键词转义通配符：% _ \ 按字面匹配。
	where, args = auditWhere(auditFilter{Keyword: `a%_b\c`})
	if !strings.Contains(where, "al.detail::text") || len(args) != 4 {
		t.Fatalf("关键词条件异常：%s %v", where, args)
	}
	wantLike := `%a\%\_b\\c%`
	for _, a := range args {
		if a != wantLike {
			t.Fatalf("关键词转义异常：%v want %s", a, wantLike)
		}
	}
}

func TestAuditRowToDTO(t *testing.T) {
	uid := int64(3)
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)

	d := auditRow{ID: 1, UserID: nil, Action: "plan.publish", Entity: "plan_week", EntityID: "2026-W52", Detail: "{}", CreatedAt: now}.toDTO()
	if d.UserName != "系统" || d.UserID != nil || string(d.Detail) != "{}" {
		t.Fatalf("系统写入 DTO 异常：%+v", d)
	}
	if d.EntityID != "2026-W52" || !d.CreatedAt.Equal(now) {
		t.Fatalf("字段透传异常：%+v", d)
	}

	// 用户存在但姓名缺失（软删/未填显示名）时回退「用户#ID」；非法 detail 归一为 {}。
	d = auditRow{ID: 2, UserID: &uid, UserName: "", Detail: "not-json"}.toDTO()
	if d.UserName != "用户#3" || string(d.Detail) != "{}" {
		t.Fatalf("回退值异常：%+v", d)
	}
	d = auditRow{ID: 3, UserID: &uid, UserName: "阿明", UserRole: "worker", Detail: `{"k":1}`}.toDTO()
	if d.UserName != "阿明" || string(d.Detail) != `{"k":1}` {
		t.Fatalf("正常用户 DTO 异常：%+v", d)
	}
}

func TestAuditCSV(t *testing.T) {
	uid := int64(1)
	now := time.Date(2026, 12, 21, 17, 30, 0, 0, time.Local)
	rows := []auditRow{
		{ID: 10, UserID: &uid, UserName: "陈场长", UserRole: "boss", Action: "auth.login", Entity: "user", EntityID: "1",
			Detail: `{"username": "boss", "note": "a,b\"c"}`, CreatedAt: time.Date(2026, 12, 21, 17, 29, 0, 0, time.Local)},
		{ID: 11, UserID: nil, Action: "plan.publish", Entity: "plan_week", EntityID: "2026-W52",
			Detail: "{}", CreatedAt: time.Date(2026, 12, 21, 17, 28, 0, 0, time.Local)},
	}
	name, data, err := auditCSV(rows, now)
	if err != nil {
		t.Fatalf("生成 CSV 失败：%v", err)
	}
	if name != "mancha-audit-20261221-173000.csv" {
		t.Fatalf("文件名异常：%s", name)
	}
	if len(data) < 3 || string(data[:3]) != "\xEF\xBB\xBF" {
		t.Fatal("CSV 应以 UTF-8 BOM 开头")
	}
	recs, err := csv.NewReader(strings.NewReader(string(data[3:]))).ReadAll()
	if err != nil {
		t.Fatalf("CSV 解析失败：%v", err)
	}
	if len(recs) != 3 {
		t.Fatalf("应有一行表头两行记录，得到 %d 行", len(recs))
	}
	wantHeader := []string{"日志ID", "时间", "操作人", "角色", "动作", "实体", "实体ID", "详情"}
	for i, h := range wantHeader {
		if recs[0][i] != h {
			t.Fatalf("表头第 %d 列应为 %q，得到 %q", i, h, recs[0][i])
		}
	}
	if recs[1][0] != "10" || recs[1][1] != "2026-12-21 17:29:00" || recs[1][2] != "陈场长" || recs[1][3] != RoleLabel("boss") || recs[1][4] != "auth.login" {
		t.Fatalf("首行内容异常：%v", recs[1])
	}
	if recs[1][7] != `{"username": "boss", "note": "a,b\"c"}` {
		t.Fatalf("详情应原样保留：%q", recs[1][7])
	}
	if recs[2][2] != "系统" || recs[2][3] != "" || recs[2][5] != "plan_week" {
		t.Fatalf("系统行内容异常：%v", recs[2])
	}
}
