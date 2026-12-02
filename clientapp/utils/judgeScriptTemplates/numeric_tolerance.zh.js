/**
 * 数值容差
 *
 * 从提交内容中取出第一个数字（支持 flag{3.14159} 或直接 3.14159），
 * 与标准答案的差的绝对值不超过 EPSILON 即判对。适合计算题。
 */
var ANSWER = 3.14159;
var EPSILON = 0.001;

function judge(ctx) {
    var match = ctx.flag.match(/-?\d+(\.\d+)?([eE][-+]?\d+)?/);
    if (!match) {
        return false;
    }
    var value = parseFloat(match[0]);
    return Math.abs(value - ANSWER) <= EPSILON;
}
