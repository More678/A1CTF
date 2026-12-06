-- +goose Up
-- +goose StatementBegin
-- 隐藏队伍：仍可正常做题，但不出现在排行榜上，解题不计入解出人数、分值衰减和一二三血
ALTER TABLE teams ADD COLUMN hidden BOOLEAN NOT NULL DEFAULT FALSE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE teams DROP COLUMN hidden;
-- +goose StatementEnd
