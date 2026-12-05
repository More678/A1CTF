-- +goose Up
-- +goose StatementBegin
-- 静态Flag的容器题各队flag相同，不生成队伍flag记录，容器的flag_id允许为空，启动时直接使用题目的静态flag
ALTER TABLE containers ALTER COLUMN flag_id DROP DEFAULT;
ALTER TABLE containers ALTER COLUMN flag_id DROP NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM containers WHERE flag_id IS NULL;
ALTER TABLE containers ALTER COLUMN flag_id SET NOT NULL;
-- +goose StatementEnd
