/**
 * Hash comparison
 *
 * The script stores only the hash of the answer, never the plaintext,
 * so leaking the script does not leak the answer.
 * ALGO can be "md5", "sha1" or "sha256".
 * ANSWER_HASH below is the sha256 of "flag{example}"; replace it with your own answer hash.
 */
var ALGO = "sha256";
var ANSWER_HASH = "959d80aeaf4b94c7432f70978f0e4dc6cc66523ed3d9ae189fbfb2069871864b";

function judge(ctx) {
    return utils[ALGO](ctx.flag.trim()) === ANSWER_HASH.toLowerCase();
}
