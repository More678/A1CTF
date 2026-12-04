-- +goose Up
-- +goose StatementBegin
-- 管理员保存题目时更新，用于检测多人同时编辑造成的覆盖保存
ALTER TABLE challenges ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE game_challenges ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE challenges DROP COLUMN updated_at;
ALTER TABLE game_challenges DROP COLUMN updated_at;
-- +goose StatementEnd
