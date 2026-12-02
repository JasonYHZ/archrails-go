package domain_test

import (
	"errors"
	"strings"
	"testing"

	"go-framework/internal/containers/notes/domain"
	"go-framework/internal/ship/contracts/model"
	"go-framework/internal/ship/exception"
)

func TestValidateAndNormalize(t *testing.T) {
	draft, err := domain.ValidateAndNormalize("  Arch-Check-01 ", "  Porto 架构  ", "  正文内容  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if draft.Slug != "arch-check-01" || draft.Title != "Porto 架构" || draft.Body != "正文内容" {
		t.Fatalf("unexpected normalized draft: %+v", draft)
	}

	cases := []struct {
		name  string
		slug  string
		title string
		body  string
		code  string
	}{
		{"invalid slug", "Bad_Slug!", "标题", "", "INVALID_NOTE_SLUG"},
		{"blank title", "valid-slug", "   ", "", "INVALID_NOTE_TITLE"},
		{"oversized body", "valid-slug", "标题", strings.Repeat("a", domain.MaxBodyLength+1), "INVALID_NOTE_BODY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := domain.ValidateAndNormalize(tc.slug, tc.title, tc.body)
			var appErr *exception.Error
			if !errors.As(err, &appErr) || appErr.Code != tc.code {
				t.Fatalf("expected validation error %s, got %v", tc.code, err)
			}
		})
	}
}

func TestCanArchive(t *testing.T) {
	if err := domain.CanArchive(model.NoteStatusActive); err != nil {
		t.Fatalf("expected ACTIVE to be archivable, got %v", err)
	}
	err := domain.CanArchive(model.NoteStatusArchived)
	var appErr *exception.Error
	if !errors.As(err, &appErr) || appErr.Kind != exception.KindConflict {
		t.Fatalf("expected Conflict error for ARCHIVED, got %v", err)
	}
}
