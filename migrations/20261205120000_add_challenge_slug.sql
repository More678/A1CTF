-- +goose Up
-- +goose StatementBegin
-- 题库题目标识，用作导出包里的目录名，在题库内唯一
ALTER TABLE challenges ADD COLUMN slug text;

-- 为现有题目按名称生成标识：小写，非字母数字替换为连字符，最长 64 个字符；
-- 名称生成不出时用“分类-题目id”；重复的加 -2、-3 等序号后缀
DO $$
DECLARE
    r record;
    base text;
    candidate text;
    suffix text;
    n int;
BEGIN
    FOR r IN SELECT challenge_id, name, category FROM challenges ORDER BY challenge_id LOOP
        base := left(trim(both '-' from regexp_replace(lower(r.name), '[^a-z0-9]+', '-', 'g')), 64);
        base := trim(trailing '-' from base);
        IF base = '' THEN
            base := trim(both '-' from regexp_replace(lower(r.category::text), '[^a-z0-9]+', '-', 'g')) || '-' || r.challenge_id;
        END IF;
        candidate := base;
        n := 1;
        WHILE EXISTS (SELECT 1 FROM challenges WHERE slug = candidate) LOOP
            n := n + 1;
            suffix := '-' || n;
            candidate := trim(trailing '-' from left(base, 64 - length(suffix))) || suffix;
        END LOOP;
        UPDATE challenges SET slug = candidate WHERE challenge_id = r.challenge_id;
    END LOOP;
END $$;

ALTER TABLE challenges ALTER COLUMN slug SET NOT NULL;
CREATE UNIQUE INDEX challenges_slug_key ON challenges (slug);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS challenges_slug_key;
ALTER TABLE challenges DROP COLUMN slug;
-- +goose StatementEnd
