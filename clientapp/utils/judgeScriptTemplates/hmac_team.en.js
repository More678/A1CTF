/**
 * HMAC team flag
 *
 * Each team's flag is computed on the fly from SECRET and team_hash:
 *   flag{ first 16 hex chars of hmac_sha256(SECRET, team_hash) }
 * It does not depend on platform-generated team flags. The challenge environment can
 * produce the same flag with the same SECRET and algorithm. Every team gets a different
 * flag, which prevents flag sharing.
 */
var SECRET = "change-me";

function judge(ctx) {
    var expected = "flag{" + utils.hmac_sha256(SECRET, ctx.team_hash).slice(0, 16) + "}";
    return ctx.flag.trim() === expected;
}
