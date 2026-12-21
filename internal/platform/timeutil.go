package platform

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// WeekRange 解析 ISO 周字符串（如 2026-W52）为 [周一 00:00, 下周一 00:00)。
func WeekRange(week string) (time.Time, time.Time, error) {
	parts := strings.Split(strings.ToUpper(strings.TrimSpace(week)), "-W")
	if len(parts) != 2 {
		return time.Time{}, time.Time{}, fmt.Errorf("周格式应为 YYYY-Www")
	}
	y, err1 := strconv.Atoi(parts[0])
	w, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || w < 1 || w > 53 {
		return time.Time{}, time.Time{}, fmt.Errorf("周格式应为 YYYY-Www")
	}
	jan4 := time.Date(y, time.January, 4, 0, 0, 0, 0, time.Local)
	offset := (int(jan4.Weekday()) + 6) % 7 // 周一=0
	week1Mon := jan4.AddDate(0, 0, -offset)
	start := week1Mon.AddDate(0, 0, (w-1)*7)
	return start, start.AddDate(0, 0, 7), nil
}
