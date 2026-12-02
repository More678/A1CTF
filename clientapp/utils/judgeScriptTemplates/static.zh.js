/**
 * 静态 flag（忽略首尾空白和大小写）
 *
 * 可用参数 ctx：
 *   ctx.flag           选手提交的内容（原样，未做处理）
 *   ctx.team_flag      本队动态 flag（静态 flag 题目为空字符串）
 *   ctx.flag_template  比赛题目配置的 flag 模板
 *   ctx.pool_flag      本队分到的附件池 flag（没有附件池时为空字符串）
 *   ctx.team_id / ctx.team_name / ctx.team_hash
 *   ctx.game_id / ctx.challenge_id / ctx.submitter_id
 *
 * 内置工具 utils：md5 / sha1 / sha256 / hmac_sha256(key, s)
 *   base64_encode / base64_decode / hex_encode / hex_decode
 * console.log(...) 的输出会写入服务端日志。
 *
 * judge 必须返回布尔值：true 判对，false 判错；超时（1 秒）或抛异常记为评测错误。
 */
function judge(ctx) {
    // 动态 flag 题目比较本队 flag，否则比较 flag 模板
    var answer = ctx.team_flag || ctx.flag_template;
    return ctx.flag.trim().toLowerCase() === answer.trim().toLowerCase();
}
