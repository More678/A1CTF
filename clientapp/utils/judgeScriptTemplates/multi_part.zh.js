/**
 * 多个 flag 分段得分
 *
 * PARTS 声明题目分几段，每段得分 = 题目分数 × ratio，所有 ratio 加起来必须等于 1。
 * judge 返回命中的分段 id，判错返回 false。同一段重复提交不会重复得分，交全所有分段才算解出。
 *
 * DECAY 动态分数衰减方式：
 *   "whole"  按交全所有分段的队伍数衰减，各段按占比跟着整题分数变化
 *   "part"   每段按自己的解出队伍数单独衰减
 * BLOOD 一二三血加分方式（需在比赛题目设置中开启三血加分）：
 *   "whole"  最先交全所有分段的队伍得血分，按整题分数计算
 *   "part"   每段单独计算一二三血，按该段分数计算
 */
const PARTS = [
    { id: "part1", name: "第一段", ratio: 0.3 },
    { id: "part2", name: "第二段", ratio: 0.3 },
    { id: "part3", name: "第三段", ratio: 0.4 },
];
const DECAY = "whole";
const BLOOD = "whole";

// 每段对应的 flag
var ANSWERS = {
    part1: "flag{part_one}",
    part2: "flag{part_two}",
    part3: "flag{part_three}",
};

function judge(ctx) {
    var flag = ctx.flag.trim();
    for (var id in ANSWERS) {
        if (ANSWERS[id] === flag) {
            return id;
        }
    }
    return false;
}
