/**
 * Partial scoring with multiple flags
 *
 * PARTS declares the parts of the challenge. Each part is worth challenge score × ratio,
 * and the ratios must add up to 1. judge returns the id of the matched part, or false.
 * Submitting the same part again earns nothing; a team solves the challenge once it has
 * every part.
 *
 * DECAY, how the dynamic score decays:
 *   "whole"  by the number of teams that completed every part; each part follows the
 *            challenge score by its ratio
 *   "part"   each part decays by its own number of solving teams
 * BLOOD, how first/second/third blood is awarded (enable blood reward in the game challenge settings):
 *   "whole"  to the first teams to complete every part, based on the full challenge score
 *   "part"   separately for every part, based on that part's score
 */
const PARTS = [
    { id: "part1", name: "Part 1", ratio: 0.3 },
    { id: "part2", name: "Part 2", ratio: 0.3 },
    { id: "part3", name: "Part 3", ratio: 0.4 },
];
const DECAY = "whole";
const BLOOD = "whole";

// The flag of each part
var ANSWERS = {
    part1: "flag{part_one}",
    part2: "flag{part_two}",
    part3: "flag{part_three}",
};

function judge(ctx) {
    var flag = ctx.flag.trim();
    for (var id in ANSWERS) {
        if (ANSWERS[id] === flag) {
            return id;
        }
    }
    return false;
}
