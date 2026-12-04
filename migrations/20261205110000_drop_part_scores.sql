-- +goose Up
-- +goose StatementBegin
-- 分段当前分数改为按分值设置和解题数现算，不再缓存，避免修改分值后分数不更新
ALTER TABLE game_challenges DROP COLUMN IF EXISTS part_scores;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE game_challenges ADD COLUMN IF NOT EXISTS part_scores jsonb;
-- +goose StatementEnd
