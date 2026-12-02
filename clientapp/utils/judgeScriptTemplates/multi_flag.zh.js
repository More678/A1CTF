/**
 * 多个 flag 均得分
 *
 * FLAGS 里任意一个 flag 都判对，得整题分数（只算一次），
 * 适合预期解和非预期解对应不同 flag 的题目。比较时忽略首尾空白。
 */
var FLAGS = [
    "flag{intended}",
    "flag{unintended}",
];

function judge(ctx) {
    var flag = ctx.flag.trim();
    return FLAGS.indexOf(flag) !== -1;
}
