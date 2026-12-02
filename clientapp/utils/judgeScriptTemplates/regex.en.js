/**
 * Regex match
 *
 * The submission is accepted if it matches PATTERN. Useful when any answer in the right
 * format is correct. Remember ^ and $, otherwise any submission containing a match passes.
 */
var PATTERN = /^flag\{[0-9a-f]{32}\}$/;

function judge(ctx) {
    return PATTERN.test(ctx.flag.trim());
}
