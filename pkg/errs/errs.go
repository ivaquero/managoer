// Package errs 定义前后端共享的业务错误码与统一错误类型。
package errs

import (
	"errors"
	"fmt"
	"net/http"
)

// 业务错误码：前三位对应 HTTP 语义，后两位为业务细分。
const (
	CodeOK           = 0
	CodeBadRequest   = 40001
	CodeUnauthorized = 40101
	CodeTokenExpired = 40102
	CodeForbidden    = 40301
	CodeNotFound     = 40401
	CodeConflict     = 40901
	CodeInternal     = 50001
)

// Error 是携带业务码与 HTTP 状态码的错误。
type Error struct {
	Code       int
	HTTPStatus int
	Message    string
}

func (e *Error) Error() string { return fmt.Sprintf("[%d] %s", e.Code, e.Message) }

// New 构造一个业务错误。
func New(code, httpStatus int, msg string) *Error {
	return &Error{Code: code, HTTPStatus: httpStatus, Message: msg}
}

func BadRequest(msg string) *Error   { return New(CodeBadRequest, http.StatusBadRequest, msg) }
func Unauthorized(msg string) *Error { return New(CodeUnauthorized, http.StatusUnauthorized, msg) }
func Forbidden(msg string) *Error    { return New(CodeForbidden, http.StatusForbidden, msg) }
func NotFound(msg string) *Error     { return New(CodeNotFound, http.StatusNotFound, msg) }
func Conflict(msg string) *Error     { return New(CodeConflict, http.StatusConflict, msg) }
func Internal(msg string) *Error     { return New(CodeInternal, http.StatusInternalServerError, msg) }

// As 取出 *Error；不是业务错误时返回 nil。
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}
