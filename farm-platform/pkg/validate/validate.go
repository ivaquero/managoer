// Package validate 提供轻量的入参校验辅助函数。
package validate

import (
	"strings"
	"time"

	"farm-platform/pkg/errs"
)

// NotEmpty 校验字符串去空格后非空。
func NotEmpty(field, v string) error {
	if strings.TrimSpace(v) == "" {
		return errs.BadRequest(field + " 不能为空")
	}
	return nil
}

// OneOf 校验字符串属于给定枚举值。
func OneOf(field, v string, allowed ...string) error {
	for _, a := range allowed {
		if v == a {
			return nil
		}
	}
	return errs.BadRequest(field + " 取值不合法")
}

// Date 校验 YYYY-MM-DD 日期。
func Date(field, v string) error {
	if v == "" {
		return errs.BadRequest(field + " 不能为空")
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return errs.BadRequest(field + " 需为 YYYY-MM-DD 格式")
	}
	return nil
}

// Positive 校验数值大于 0。
func Positive(field string, v float64) error {
	if v <= 0 {
		return errs.BadRequest(field + " 必须大于 0")
	}
	return nil
}
