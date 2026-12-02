package exception

import "fmt"

// Kind 表示可识别的业务或端口错误分类。
type Kind string

const (
	// KindValidation 表示输入不满足业务规则或边界约束。
	KindValidation Kind = "VALIDATION"
	// KindNotFound 表示目标资源不存在。
	KindNotFound Kind = "NOT_FOUND"
	// KindConflict 表示违反唯一约束、版本条件或状态前置条件。
	KindConflict Kind = "CONFLICT"
	// KindUnavailable 表示下游依赖暂不可用或执行结果不确定。
	KindUnavailable Kind = "UNAVAILABLE"
)

// Error 表示具备明确对外语义与错误码的业务或端口异常。
type Error struct {
	Kind    Kind
	Code    string
	Message string
	Cause   error
}

// Error 返回供日志记录的错误摘要，不包含原始 SQL 或敏感信息。
func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s (%s): %s: %v", e.Kind, e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s (%s): %s", e.Kind, e.Code, e.Message)
}

// Unwrap 暴露底层原因，支持 errors.Is 和 errors.As。
func (e *Error) Unwrap() error {
	return e.Cause
}

// Validation 构造参数或业务规则校验失败错误。
func Validation(code, message string) *Error {
	return &Error{Kind: KindValidation, Code: code, Message: message}
}

// NotFound 构造资源不存在错误。
func NotFound(code, message string) *Error {
	return &Error{Kind: KindNotFound, Code: code, Message: message}
}

// Conflict 构造唯一约束或状态冲突错误。
func Conflict(code, message string) *Error {
	return &Error{Kind: KindConflict, Code: code, Message: message}
}

// Unavailable 构造下游不可用错误，仅在 Cause 中保留内部原因。
func Unavailable(code, message string, cause error) *Error {
	return &Error{Kind: KindUnavailable, Code: code, Message: message, Cause: cause}
}
