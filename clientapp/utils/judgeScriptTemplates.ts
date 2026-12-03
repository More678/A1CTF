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
