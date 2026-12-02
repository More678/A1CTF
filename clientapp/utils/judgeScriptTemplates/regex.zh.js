/**
 * 正则匹配
 *
 * 提交内容匹配 PATTERN 即判对。适合答案格式固定、只要格式正确就算对的题目。
 * 注意写上 ^ 和 $，否则只要包含匹配片段就会判对。
 */
var PATTERN = /^flag\{[0-9a-f]{32}\}$/;

function judge(ctx) {
    return PATTERN.test(ctx.flag.trim());
}
