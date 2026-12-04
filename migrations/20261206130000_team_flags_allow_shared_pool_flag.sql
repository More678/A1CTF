-- +goose Up
-- +goose StatementBegin
-- 附件池队伍数多于条目数时，多支队伍会分到同一个条目、同一个 flag，不能再要求同一题内 flag 唯一。
-- 动态 flag 的唯一性改由生成任务按比赛题目加锁检查保证。
ALTER TABLE team_flags DROP CONSTRAINT IF EXISTS unique_flag_per_game_challenge;
CREATE INDEX IF NOT EXISTS idx_team_flags_game_challenge_flag ON team_flags(game_id, challenge_id, flag_content);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- 已有附件池队伍共用 flag 时重新加约束会失败，需要先处理这些记录
DROP INDEX IF EXISTS idx_team_flags_game_challenge_flag;
ALTER TABLE team_flags ADD CONSTRAINT unique_flag_per_game_challenge UNIQUE (flag_content, game_id, challenge_id);
-- +goose StatementEnd
