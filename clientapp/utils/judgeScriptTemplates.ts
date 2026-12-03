// 评测脚本内置模板。模板原文放在 judgeScriptTemplates/ 目录下（中英文各一份），
// 后端单元测试 src/utils/judge_script/judge_script_test.go 会逐个运行这些文件。
import staticZh from './judgeScriptTemplates/static.zh.js?raw'
import staticEn from './judgeScriptTemplates/static.en.js?raw'
import attachmentPoolZh from './judgeScriptTemplates/attachment_pool.zh.js?raw'
import attachmentPoolEn from './judgeScriptTemplates/attachment_pool.en.js?raw'
import hmacTeamZh from './judgeScriptTemplates/hmac_team.zh.js?raw'
import hmacTeamEn from './judgeScriptTemplates/hmac_team.en.js?raw'
import numericToleranceZh from './judgeScriptTemplates/numeric_tolerance.zh.js?raw'
import numericToleranceEn from './judgeScriptTemplates/numeric_tolerance.en.js?raw'
import hashZh from './judgeScriptTemplates/hash.zh.js?raw'
import hashEn from './judgeScriptTemplates/hash.en.js?raw'
import regexZh from './judgeScriptTemplates/regex.zh.js?raw'
import regexEn from './judgeScriptTemplates/regex.en.js?raw'
import multiFlagZh from './judgeScriptTemplates/multi_flag.zh.js?raw'
import multiFlagEn from './judgeScriptTemplates/multi_flag.en.js?raw'
import multiPartZh from './judgeScriptTemplates/multi_part.zh.js?raw'
import multiPartEn from './judgeScriptTemplates/multi_part.en.js?raw'
import multiPartDynamicZh from './judgeScriptTemplates/multi_part_dynamic.zh.js?raw'
import multiPartDynamicEn from './judgeScriptTemplates/multi_part_dynamic.en.js?raw'

export type JudgeScriptTemplateId =
    | 'static'
    | 'attachment_pool'
    | 'hmac_team'
    | 'numeric_tolerance'
    | 'hash'
    | 'regex'
    | 'multi_flag'
    | 'multi_part'
    | 'multi_part_dynamic'

const templates: Record<JudgeScriptTemplateId, { zh: string, en: string }> = {
    static: { zh: staticZh, en: staticEn },
    attachment_pool: { zh: attachmentPoolZh, en: attachmentPoolEn },
    hmac_team: { zh: hmacTeamZh, en: hmacTeamEn },
    numeric_tolerance: { zh: numericToleranceZh, en: numericToleranceEn },
    hash: { zh: hashZh, en: hashEn },
    regex: { zh: regexZh, en: regexEn },
    multi_flag: { zh: multiFlagZh, en: multiFlagEn },
    multi_part: { zh: multiPartZh, en: multiPartEn },
    multi_part_dynamic: { zh: multiPartDynamicZh, en: multiPartDynamicEn },
}

export const JUDGE_SCRIPT_TEMPLATE_IDS = Object.keys(templates) as JudgeScriptTemplateId[]

export const DEFAULT_JUDGE_SCRIPT_TEMPLATE: JudgeScriptTemplateId = 'static'

/** 按界面语言取模板内容，非中文界面一律使用英文模板 */
export function getJudgeScriptTemplate(id: JudgeScriptTemplateId, language: string | undefined): string {
    const template = templates[id]
    return language?.startsWith('zh') ? template.zh : template.en
}

export type ScriptFlagType = 'FlagTypeDynamic' | 'FlagTypeStatic' | 'FlagTypeAttachmentPool'

const SCRIPT_FLAG_TYPES: Record<string, ScriptFlagType> = {
    dynamic: 'FlagTypeDynamic',
    static: 'FlagTypeStatic',
    attachment_pool: 'FlagTypeAttachmentPool',
}

/** 评测脚本里 FLAG_TYPE / FLAG 常量声明的 Flag 类型和 flag 模板，没有声明的字段为 undefined */
export interface ScriptFlagConfig {
    flagType?: ScriptFlagType
    flag?: string
}

/**
 * 从评测脚本中读出 FLAG_TYPE / FLAG 常量（只识别行首的字符串字面量声明），用于在表单里锁定对应字段。
 * 以后端解析结果为准，这里只是界面提示。
 */
export function parseScriptFlagConfig(script: string | null | undefined): ScriptFlagConfig {
    if (!script) return {}
    const code = script.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '')
    const read = (name: string) => {
        const m = code.match(new RegExp('^\\s*(?:const|let|var)\\s+' + name + '\\s*=\\s*(["\'`])((?:\\\\.|(?!\\1)[^\\\\])*)\\1', 'm'))
        return m ? m[2].replace(/\\(.)/g, '$1') : undefined
    }
    const config: ScriptFlagConfig = {}
    const flagType = read('FLAG_TYPE')
    if (flagType && SCRIPT_FLAG_TYPES[flagType]) config.flagType = SCRIPT_FLAG_TYPES[flagType]
    const flag = read('FLAG')
    if (flag !== undefined) config.flag = flag
    return config
}
