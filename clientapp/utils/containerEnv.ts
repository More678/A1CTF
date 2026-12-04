export type ContainerEnv = { name: string; value: string };

/** 环境变量列表转成表单中的 KEY=VALUE,KEY2=VALUE2 字符串 */
export function envToString(data: ContainerEnv[]): string {
    return data.map((item) => `${item.name}=${item.value}`).join(",");
}

/**
 * 解析表单中的 KEY=VALUE,KEY2=VALUE2 字符串。
 * 只按第一个等号分隔变量名和值，值中可以带等号（如 base64、URL 参数）；空项会被忽略。
 */
export function stringToEnv(data: string): ContainerEnv[] {
    const env: ContainerEnv[] = [];
    data.split(",").forEach((item) => {
        if (!item.trim()) return;
        const eq = item.indexOf("=");
        if (eq === -1) {
            env.push({ name: item.trim(), value: "" });
        } else {
            env.push({ name: item.slice(0, eq).trim(), value: item.slice(eq + 1) });
        }
    });
    return env;
}
