/** 题目标识：小写字母、数字和连字符，不以连字符开头或结尾，最长64个字符，与后端 utils/slug 一致 */
export const SLUG_MAX_LENGTH = 64;
export const SLUG_PATTERN = /^[a-z0-9]+(-[a-z0-9]+)*$/;

/** 按名称生成标识，名称里没有字母和数字时返回空字符串（保存时后端使用“分类-id”） */
export function generateSlug(name: string): string {
    return name
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, "-")
        .replace(/^-+|-+$/g, "")
        .slice(0, SLUG_MAX_LENGTH)
        .replace(/-+$/, "");
}
