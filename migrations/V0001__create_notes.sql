-- V0001: 初始化 notes 示例表。
-- 应用启动不会自动执行迁移；须在确认目标数据库后手动按序执行。

CREATE TABLE notes (
    id TEXT PRIMARY KEY,
    slug TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('ACTIVE', 'ARCHIVED')),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX uq_notes_slug ON notes (slug);
CREATE INDEX idx_notes_created_at_id ON notes (created_at DESC, id DESC);
