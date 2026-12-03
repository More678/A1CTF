-- +goose Up
-- +goose StatementBegin
-- 分段得分题目每段单独生成的动态 flag（分段 id -> flag），注入容器环境变量 A1CTF_FLAG_<ID>
ALTER TABLE team_flags ADD COLUMN part_flags jsonb;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE team_flags DROP COLUMN part_flags;
-- +goose StatementEnd
