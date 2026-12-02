/**
 * Numeric tolerance
 *
 * Takes the first number from the submission (flag{3.14159} or just 3.14159)
 * and accepts it if it is within EPSILON of the answer. Useful for calculation challenges.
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
