/**
 * HMAC 队伍 flag
 *
 * 每支队伍的 flag 由 SECRET 和 team_hash 现场计算：
 *   flag{ hmac_sha256(SECRET, team_hash) 的前 16 位 }
 * 不依赖平台生成的 TeamFlag，题目环境用同样的 SECRET 和算法即可生成本队 flag，
 * 各队 flag 不同，可以防止互抄。
 */
var SECRET = "change-me";

function judge(ctx) {
    var expected = "flag{" + utils.hmac_sha256(SECRET, ctx.team_hash).slice(0, 16) + "}";
    return ctx.flag.trim() === expected;
}
