/**
 * Attachment pool
 *
 * FLAG_TYPE sets the challenge flag type to "Dynamic flag (attachment pool)", so you don't
 * pick it in the form. Each team is assigned one file from the pool, and ctx.pool_flag is the
 * flag of the file assigned to this team.
 * (Text match mode already judges this way; use a script to add custom rules on top.)
 */
const FLAG_TYPE = "attachment_pool";

function judge(ctx) {
    if (!ctx.pool_flag) {
        console.log("This challenge has no attachment pool");
        return false;
    }
    return ctx.flag.trim() === ctx.pool_flag;
}
