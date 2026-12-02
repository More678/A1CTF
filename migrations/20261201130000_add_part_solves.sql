-- +goose Up
-- +goose StatementBegin
-- 分段得分题目：每个队伍每个分段一条解题记录，交全所有分段后再写入 solves 表
CREATE TABLE IF NOT EXISTS "part_solves" (
    "part_solve_id" uuid NOT NULL,
    "judge_id" uuid NOT NULL,
    "ingame_id" int8 NOT NULL,
    "game_id" int8 NOT NULL,
    "challenge_id" int8 NOT NULL,
    "team_id" int8 NOT NULL,
    "part_id" varchar(64) NOT NULL,
    "solver_id" uuid NOT NULL,
    "solve_time" timestamp NOT NULL,
    "rank" int4 NOT NULL,
    PRIMARY KEY (part_solve_id),
    CONSTRAINT part_solves_judge_id_fkey FOREIGN KEY (judge_id)
        REFERENCES judges(judge_id) ON DELETE CASCADE,
    CONSTRAINT part_solves_ingame_id_fkey FOREIGN KEY (ingame_id)
        REFERENCES game_challenges(ingame_id) ON DELETE CASCADE,
    CONSTRAINT part_solves_game_id_fkey FOREIGN KEY (game_id)
        REFERENCES games(game_id) ON DELETE CASCADE,
    CONSTRAINT part_solves_challenge_id_fkey FOREIGN KEY (challenge_id)
        REFERENCES challenges(challenge_id) ON DELETE CASCADE,
    CONSTRAINT part_solves_team_id_fkey FOREIGN KEY (team_id)
        REFERENCES teams(team_id) ON DELETE CASCADE,
    CONSTRAINT part_solves_team_part_unique UNIQUE (ingame_id, team_id, part_id)
);
CREATE INDEX IF NOT EXISTS part_solves_game_id_idx ON part_solves (game_id);

-- 各分段当前分数（part_id -> score），由定时任务更新
ALTER TABLE game_challenges
    ADD COLUMN IF NOT EXISTS part_scores jsonb;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE game_challenges
    DROP COLUMN IF EXISTS part_scores;
DROP TABLE IF EXISTS part_solves;
-- +goose StatementEnd
