/**
 * Multiple dynamic flags with partial scoring (container challenges)
 *
 * FLAG_TYPE and FLAG declare the challenge flag type (dynamic) and the challenge flag template,
 * so you don't set them in the form. The flag field of each part in PARTS is
 * that part's flag template. The platform generates a separate dynamic flag for every team
 * and part (template variables and Leet work the same as the challenge flag) and injects
 * them into the container as environment variables:
 *   A1CTF_FLAG          the challenge flag (generated from FLAG, as in a normal dynamic flag challenge)
 *   A1CTF_FLAG_PART1    flag of the first part (part id in upper case, other characters become _)
 *   A1CTF_FLAG_PART2    flag of the second part
 * Read the team's flag for a part with ctx.part_flags[part id].
 *
 * Each part scores challenge score x ratio; all ratios must add up to 1. A team solves the
 * challenge once it has submitted every part. See the "partial scoring" template for DECAY / BLOOD.
 */
const FLAG_TYPE = "dynamic";
const FLAG = "flag{main_[random_string_12]}";

const PARTS = [
    { id: "part1", name: "Part 1", ratio: 0.5, flag: "flag{part1_[team_hash]}" },
    { id: "part2", name: "Part 2", ratio: 0.5, flag: "flag{part2_[random_string_12]}" },
];
const DECAY = "whole";
const BLOOD = "whole";

function judge(ctx) {
    var flag = ctx.flag.trim();
    for (var i = 0; i < PARTS.length; i++) {
        var id = PARTS[i].id;
        if (ctx.part_flags[id] && ctx.part_flags[id] === flag) {
            return id;
        }
    }
    return false;
}
