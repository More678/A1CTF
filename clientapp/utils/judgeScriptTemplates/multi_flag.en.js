/**
 * Multiple accepted flags
 *
 * Any flag in FLAGS is accepted and earns the full challenge score (once). Useful when the
 * intended and unintended solutions lead to different flags. Surrounding whitespace is ignored.
 */
var FLAGS = [
    "flag{intended}",
    "flag{unintended}",
];

function judge(ctx) {
    var flag = ctx.flag.trim();
    return FLAGS.indexOf(flag) !== -1;
}
