/**
 * Static flag (ignores surrounding whitespace and case)
 *
 * Available fields on ctx:
 *   ctx.flag           the submitted content (raw, unmodified)
 *   ctx.team_flag      this team's dynamic flag (empty string for static-flag challenges)
 *   ctx.flag_template  the flag template declared by the FLAG constant below
 *   ctx.pool_flag      flag of the attachment pool entry assigned to this team (empty if no pool)
 *   ctx.team_id / ctx.team_name / ctx.team_hash
 *   ctx.game_id / ctx.challenge_id / ctx.submitter_id
 *
 * Built-in helpers on utils: md5 / sha1 / sha256 / hmac_sha256(key, s)
 *   base64_encode / base64_decode / hex_encode / hex_decode
 *   render_flag(s)  replaces [team_hash], [team_name] and [game_id] in s with this team's values
 * Output of console.log(...) goes to the server log.
 *
 * judge must return a boolean: true = correct, false = wrong.
 * A timeout (1 second) or a thrown exception is recorded as a judge error.
 */

// Flag template, supports [team_hash], [team_name], [game_id], [uuid], [random_string_??]
// Dynamic-flag challenges generate each team's flag (ctx.team_flag) from it; static-flag challenges compare it as is
const FLAG = "flag{example}";

function judge(ctx) {
    // Compare against the team flag for dynamic-flag challenges, otherwise the flag template
    var answer = ctx.team_flag || ctx.flag_template;
    return ctx.flag.trim().toLowerCase() === answer.trim().toLowerCase();
}
