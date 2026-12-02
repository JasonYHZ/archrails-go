package http

import (
	"errors"
	"fmt"
	stdhttp "net/http"

	"github.com/danielgtaylor/huma/v2"

	"go-framework/internal/ship/exception"
)

// MapError 仅将语义明确的 ship/exception 错误映射为 HTTP Problem Details，不对外泄漏未知内部错误。
func MapError(err error) error {
	if err == nil {
		return nil
	}
	var appErr *exception.Error
	if !errors.As(err, &appErr) {
		return huma.Error500InternalServerError("服务器内部错误")
	}

	detail := fmt.Sprintf("[%s] %s", appErr.Code, appErr.Message)
	switch appErr.Kind {
	case exception.KindValidation:
		return huma.Error400BadRequest(detail)
	case exception.KindNotFound:
		return huma.Error404NotFound(detail)
	case exception.KindConflict:
		return huma.Error409Conflict(detail)
	case exception.KindUnavailable:
		return huma.NewError(stdhttp.StatusServiceUnavailable, detail)
	default:
		return huma.Error500InternalServerError("服务器内部错误")
	}
}
