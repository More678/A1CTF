/**
 * 附件池
 *
 * 题目的 Flag 类型选「动态Flag（附件池）」，每支队伍会分到池中的一个文件，
 * ctx.pool_flag 就是本队分到的那个文件对应的 flag。
 * （文字匹配模式下平台会自动这样判定，用脚本可以在此基础上加自定义规则。）
 */
function judge(ctx) {
    if (!ctx.pool_flag) {
        console.log("题目没有配置附件池");
        return false;
    }
    return ctx.flag.trim() === ctx.pool_flag;
}
