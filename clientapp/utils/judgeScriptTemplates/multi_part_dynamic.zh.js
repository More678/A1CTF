/**
 * 多个动态 flag 分段得分（容器题）
 *
 * FLAG_TYPE 和 FLAG 已声明题目的 Flag 类型（动态 Flag）和题目 flag 模板，表单里不用再设置。
 * PARTS 里每段的 flag 是该段的 flag 模板，
 * 平台会为每支队伍每段单独生成一个动态 flag（和题目 flag 一样支持模板变量和 Leet），
 * 并注入容器环境变量：
 *   A1CTF_FLAG          题目 flag（按 FLAG 生成，和普通动态 flag 题一样）
 *   A1CTF_FLAG_PART1    第一段的 flag（分段 id 转大写，字母数字以外的字符换成 _）
 *   A1CTF_FLAG_PART2    第二段的 flag
 * 脚本里通过 ctx.part_flags[分段 id] 读取本队该段的 flag。
 *
 * 每段得分 = 题目分数 × ratio，所有 ratio 加起来必须等于 1；交全所有分段才算解出。
 * DECAY / BLOOD 的含义见「多个 flag 分段得分」模板。
 */
const FLAG_TYPE = "dynamic";
const FLAG = "flag{main_[random_string_12]}";

const PARTS = [
    { id: "part1", name: "第一段", ratio: 0.5, flag: "flag{part1_[team_hash]}" },
    { id: "part2", name: "第二段", ratio: 0.5, flag: "flag{part2_[random_string_12]}" },
];
const DECAY = "whole";
const BLOOD = "whole";

function judge(ctx) {
    var flag = ctx.flag.trim();
    for (var i = 0; i < PARTS.length; i++) {
        var id = PARTS[i].id;
        if (ctx.part_flags[id] && ctx.part_flags[id] === flag) {
            return id;
        }
    }
    return false;
}
