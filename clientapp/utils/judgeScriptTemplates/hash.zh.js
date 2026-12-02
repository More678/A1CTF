/**
 * 哈希比较
 *
 * 脚本里只保存答案的哈希，不保存明文答案；即使脚本内容泄露，答案也不会暴露。
 * ALGO 可选 "md5"、"sha1"、"sha256"。
 * 下面的 ANSWER_HASH 是 "flag{example}" 的 sha256，请换成你自己的答案哈希。
 */
var ALGO = "sha256";
var ANSWER_HASH = "959d80aeaf4b94c7432f70978f0e4dc6cc66523ed3d9ae189fbfb2069871864b";

function judge(ctx) {
    return utils[ALGO](ctx.flag.trim()) === ANSWER_HASH.toLowerCase();
}
