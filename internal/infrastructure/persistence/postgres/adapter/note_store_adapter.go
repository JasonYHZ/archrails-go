package adapter

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-framework/internal/infrastructure/persistence/postgres/gen"
	"go-framework/internal/ship/contracts/model"
	"go-framework/internal/ship/exception"
)

const pgUniqueViolationCode = "23505"

// PostgresNoteStore 使用 sqlc 生成的强类型查询与 pgxpool 实现 ports.NoteStore。
type PostgresNoteStore struct {
	pool    *pgxpool.Pool
	queries *gen.Queries
}

// NewPostgresNoteStore 构造基于 PostgreSQL 的 NoteStore 适配器。
func NewPostgresNoteStore(pool *pgxpool.Pool) *PostgresNoteStore {
	return &PostgresNoteStore{
		pool:    pool,
		queries: gen.New(pool),
	}
}

// Create 插入新备忘项，并将唯一索引冲突转换为 Conflict 错误。
func (s *PostgresNoteStore) Create(ctx context.Context, note model.Note) (model.Note, error) {
	row, err := s.queries.CreateNote(ctx, gen.CreateNoteParams{
		ID:        note.ID,
		Slug:      note.Slug,
		Title:     note.Title,
		Body:      note.Body,
		Status:    string(note.Status),
		CreatedAt: note.CreatedAt.UTC(),
		UpdatedAt: note.UpdatedAt.UTC(),
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolationCode {
			return model.Note{}, exception.Conflict("NOTE_SLUG_EXISTS", "相同 slug 的备忘项已存在")
		}
		return model.Note{}, exception.Unavailable("NOTE_STORE_UNAVAILABLE", "备忘项持久化失败", err)
	}
	return toModelNote(row), nil
}

// FindByID 按 ID 查询备忘项。
func (s *PostgresNoteStore) FindByID(ctx context.Context, id string) (model.Note, error) {
	row, err := s.queries.FindNoteByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Note{}, exception.NotFound("NOTE_NOT_FOUND", "备忘项不存在")
		}
		return model.Note{}, exception.Unavailable("NOTE_STORE_UNAVAILABLE", "备忘项查询失败", err)
	}
	return toModelNote(row), nil
}

// List 按创建时间倒序分页查询备忘项。
func (s *PostgresNoteStore) List(ctx context.Context, limit, offset int32) ([]model.Note, error) {
	rows, err := s.queries.ListNotes(ctx, gen.ListNotesParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, exception.Unavailable("NOTE_STORE_UNAVAILABLE", "备忘项列表查询失败", err)
	}
	result := make([]model.Note, 0, len(rows))
	for _, row := range rows {
		result = append(result, toModelNote(row))
	}
	return result, nil
}

// Archive 在事务内以条件更新原子归档活跃备忘项，区分不存在与状态冲突。
func (s *PostgresNoteStore) Archive(ctx context.Context, id string, updatedAt time.Time) (model.Note, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Note{}, exception.Unavailable("NOTE_STORE_UNAVAILABLE", "开启数据库事务失败", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	qtx := s.queries.WithTx(tx)
	row, err := qtx.ArchiveActiveNote(ctx, gen.ArchiveActiveNoteParams{
		ID:        id,
		UpdatedAt: updatedAt.UTC(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if _, findErr := qtx.FindNoteByID(ctx, id); errors.Is(findErr, pgx.ErrNoRows) {
				return model.Note{}, exception.NotFound("NOTE_NOT_FOUND", "备忘项不存在")
			} else if findErr != nil {
				return model.Note{}, exception.Unavailable("NOTE_STORE_UNAVAILABLE", "核对备忘项状态失败", findErr)
			}
			return model.Note{}, exception.Conflict("NOTE_ALREADY_ARCHIVED", "备忘项已归档或已被并发更新")
		}
		return model.Note{}, exception.Unavailable("NOTE_STORE_UNAVAILABLE", "备忘项归档更新失败", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return model.Note{}, exception.Unavailable("NOTE_STORE_UNAVAILABLE", "提交归档事务失败", err)
	}
	return toModelNote(row), nil
}

func toModelNote(row gen.Note) model.Note {
	return model.Note{
		ID:        row.ID,
		Slug:      row.Slug,
		Title:     row.Title,
		Body:      row.Body,
		Status:    model.NoteStatus(row.Status),
		CreatedAt: row.CreatedAt.UTC(),
		UpdatedAt: row.UpdatedAt.UTC(),
	}
}
