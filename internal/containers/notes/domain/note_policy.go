package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"archrails-go/internal/ship/contracts/model"
	"archrails-go/internal/ship/exception"
)

const (
	// MaxTitleLength 是备忘项标题允许的最大字符数。
	MaxTitleLength = 120
	// MaxBodyLength 是备忘项正文允许的最大字符数。
	MaxBodyLength = 4000
	// MaxSlugLength 是备忘项唯一标识 slug 的最大长度。
	MaxSlugLength = 64
	// DefaultListLimit 是列表查询缺省页大小。
	DefaultListLimit int32 = 20
	// MaxListLimit 是列表查询允许的最大单页条数。
	MaxListLimit int32 = 100
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// NormalizedDraft 表示通过纯领域规则归一化后的新建备忘项草稿。
type NormalizedDraft struct {
	Slug  string
	Title string
	Body  string
}

// ValidateAndNormalize 校验并归一化新建备忘项的业务字段，不依赖任何端口或框架。
func ValidateAndNormalize(slug, title, body string) (NormalizedDraft, error) {
	cleanSlug := strings.ToLower(strings.TrimSpace(slug))
	if cleanSlug == "" || len(cleanSlug) > MaxSlugLength || !slugPattern.MatchString(cleanSlug) {
		return NormalizedDraft{}, exception.Validation(
			"INVALID_NOTE_SLUG",
			"slug 必须由小写字母、数字和连字符组成，长度在 1 到 64 之间",
		)
	}

	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" || utf8.RuneCountInString(cleanTitle) > MaxTitleLength {
		return NormalizedDraft{}, exception.Validation(
			"INVALID_NOTE_TITLE",
			"标题不能为空且长度不能超过 120 个字符",
		)
	}

	cleanBody := strings.TrimSpace(body)
	if utf8.RuneCountInString(cleanBody) > MaxBodyLength {
		return NormalizedDraft{}, exception.Validation(
			"INVALID_NOTE_BODY",
			"正文长度不能超过 4000 个字符",
		)
	}

	return NormalizedDraft{
		Slug:  cleanSlug,
		Title: cleanTitle,
		Body:  cleanBody,
	}, nil
}

// NormalizePagination 校验并约束列表查询的分页参数。
func NormalizePagination(limit, offset int32) (int32, int32, error) {
	if limit < 0 || offset < 0 {
		return 0, 0, exception.Validation("INVALID_PAGINATION", "分页参数 limit 和 offset 不能为负数")
	}
	if limit == 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		return 0, 0, exception.Validation("LIST_LIMIT_EXCEEDED", "单页查询条数不能超过 100")
	}
	return limit, offset, nil
}

// ValidateNoteID 校验备忘项 ID 非空且去除首尾空白。
func ValidateNoteID(rawID string) (string, error) {
	id := strings.TrimSpace(rawID)
	if id == "" {
		return "", exception.Validation("INVALID_NOTE_ID", "备忘项 ID 不能为空")
	}
	return id, nil
}

// CanArchive 判断给定状态的备忘项是否允许执行归档流转。
func CanArchive(status model.NoteStatus) error {
	if status != model.NoteStatusActive {
		return exception.Conflict("NOTE_ALREADY_ARCHIVED", "仅活跃状态的备忘项允许归档")
	}
	return nil
}
