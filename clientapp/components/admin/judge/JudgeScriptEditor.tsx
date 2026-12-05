import { useEffect, useMemo, useState } from 'react';
import { useWatch } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import {
    ChevronDown,
    Flag,
    FlaskConical,
    Hash,
    KeyRound,
    ListChecks,
    Container,
    RefreshCw,
    Paperclip,
    Play,
    Regex,
    ScanBarcode,
    Sigma,
} from 'lucide-react';

import { Button } from 'components/ui/button';
import { Input } from 'components/ui/input';
import { FormDescription, FormLabel, FormMessage } from 'components/ui/form';
import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from 'components/ui/alert-dialog';
import LazyThemedEditor from 'components/modules/LazyThemedEditor';
import { api } from 'utils/ApiHelper';
import { AdminTestJudgeScriptResult, JudgeScriptTestContext } from 'utils/A1API';
import {
    DEFAULT_JUDGE_SCRIPT_TEMPLATE,
    getJudgeScriptTemplate,
    JUDGE_SCRIPT_TEMPLATE_IDS,
    JudgeScriptTemplateId,
    parseScriptFlagConfig,
    ScriptFlagConfig,
} from 'utils/judgeScriptTemplates';
import { onFlagTypeChange } from 'components/admin/AttachmentPoolEditor';
import { cn } from 'lib/utils';

interface JudgeScriptEditorProps {
    value: string | undefined | null;
    onChange: (value: string) => void;
    /** 测试运行时预填的 flag 模板 */
    flagTemplate?: string;
    /** 动态Flag的leet开关，测试时生成示例分段flag用 */
    leet?: boolean;
    gameId?: number;
    challengeId?: number;
}

type TestField = 'flag' | 'team_flag' | 'flag_template' | 'pool_flag' | 'team_hash' | 'team_name';

const TEST_FIELDS: TestField[] = ['flag', 'team_flag', 'flag_template', 'pool_flag', 'team_hash', 'team_name'];

const EXAMPLE_FLAG_DECL = 'const FLAG = "flag{example}";';

const TEMPLATE_ICONS: Record<JudgeScriptTemplateId, React.ReactNode> = {
    static: <ScanBarcode size={18} />,
    attachment_pool: <Paperclip size={18} />,
    hmac_team: <KeyRound size={18} />,
    numeric_tolerance: <Sigma size={18} />,
    hash: <Hash size={18} />,
    regex: <Regex size={18} />,
    multi_flag: <Flag size={18} />,
    multi_part: <ListChecks size={18} />,
    multi_part_dynamic: <Container size={18} />,
};

/**
 * 脚本匹配模式下，评测脚本里声明了 FLAG_TYPE / FLAG 时同步到表单的 flag_type / judge_config.flag_template，
 * 返回脚本声明的值，表单据此锁定对应字段。
 * syncFlagType 为 false 时（比赛内题目设置，Flag 类型不在表单里）只同步 flag 模板。
 */
export function useScriptFlagConfig(form: any, syncFlagType = true): ScriptFlagConfig {
    const [judgeType, script] = useWatch({
        control: form.control,
        name: ['judge_config.judge_type', 'judge_config.judge_script'],
    });
    const config = useMemo(
        () => (judgeType === 'SCRIPT' ? parseScriptFlagConfig(script) : {}),
        [judgeType, script],
    );

    useEffect(() => {
        if (!syncFlagType || !config.flagType) return;
        if (form.getValues('flag_type') !== config.flagType) {
            form.setValue('flag_type', config.flagType, { shouldValidate: true, shouldDirty: true });
            onFlagTypeChange(form, config.flagType);
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [config.flagType, syncFlagType]);

    useEffect(() => {
        if (config.flag === undefined) return;
        if (form.getValues('judge_config.flag_template') !== config.flag) {
            form.setValue('judge_config.flag_template', config.flag, { shouldValidate: true, shouldDirty: true });
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [config.flag]);

    return config;
}

/**
 * 评测脚本编辑器：预设模板、代码编辑和测试运行。
 * 需要放在 FormField / FormItem 内使用（内部用到了 FormLabel / FormMessage）。
 */
export function JudgeScriptEditor({ value, onChange, flagTemplate, leet, gameId, challengeId }: JudgeScriptEditorProps) {
    const { t, i18n } = useTranslation('judge_script');

    // Monaco 编辑器是非受控的，插入模板后通过换 key 重新挂载来刷新内容
    const [editorKey, setEditorKey] = useState(0);
    const [pendingTemplate, setPendingTemplate] = useState<JudgeScriptTemplateId | null>(null);
    const [testOpen, setTestOpen] = useState(false);
    const [testInput, setTestInput] = useState<Record<TestField, string>>({
        flag: '',
        team_flag: '',
        flag_template: flagTemplate ?? '',
        pool_flag: '',
        team_hash: 'example-team-hash',
        team_name: 'Example Team',
    });
    const [testing, setTesting] = useState(false);
    const [testResult, setTestResult] = useState<AdminTestJudgeScriptResult | null>(null);
    // 上次测试生成的分段 flag，后续测试沿用，方便把其中一个填入提交内容再测
    const [partFlags, setPartFlags] = useState<Record<string, string>>({});

    // 模板里的示例 FLAG 换成表单里已有的 flag，避免从文字匹配切到脚本匹配时把原来的 flag 覆盖掉
    const templateWithFlag = (id: JudgeScriptTemplateId) => {
        const script = getJudgeScriptTemplate(id, i18n.language);
        return flagTemplate ? script.replace(EXAMPLE_FLAG_DECL, `const FLAG = ${JSON.stringify(flagTemplate)};`) : script;
    };

    // 第一次切换到脚本模式且编辑器为空时，自动填入默认模板
    useEffect(() => {
        if (!value || value.trim() === '') {
            onChange(templateWithFlag(DEFAULT_JUDGE_SCRIPT_TEMPLATE));
            setEditorKey((k) => k + 1);
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const insertTemplate = (id: JudgeScriptTemplateId) => {
        onChange(templateWithFlag(id));
        setEditorKey((k) => k + 1);
        setTestResult(null);
        setPartFlags({});
    };

    const handleTemplateClick = (id: JudgeScriptTemplateId) => {
        if (!value || value.trim() === '' || isCurrentTemplate(id)) {
            insertTemplate(id);
        } else {
            setPendingTemplate(id);
        }
    };

    // 编辑器内容和某个模板（任一语言）完全一致时高亮该模板
    const isCurrentTemplate = (id: JudgeScriptTemplateId) =>
        !!value && (value === getJudgeScriptTemplate(id, 'zh') || value === getJudgeScriptTemplate(id, 'en') || value === templateWithFlag(id));

    const runTest = () => {
        setTestOpen(true);
        if (!value || value.trim() === '') {
            setTestResult({ correct: false, error: t('test.empty_script'), logs: [], duration_ms: 0 });
            return;
        }

        const ctx: JudgeScriptTestContext = {
            ...testInput,
            team_id: 0,
            game_id: gameId ?? 0,
            challenge_id: challengeId ?? 0,
            submitter_id: '00000000-0000-0000-0000-000000000000',
            part_flags: partFlags,
        };

        setTesting(true);
        api.admin.testJudgeScript({ script: value, ctx, leet: leet !== false })
            .then((res) => {
                setTestResult(res.data.data);
                setPartFlags(res.data.data.part_flags ?? {});
            })
            .finally(() => setTesting(false));
    };

    const resultStatus = testResult ? (testResult.error ? 'error' : testResult.correct ? 'ac' : 'wa') : null;
    const partName = (id?: string) => testResult?.parts?.find((p) => p.id === id)?.name ?? id;

    return (
        <div className="flex flex-col gap-3">
            <div className="flex items-center h-[20px]">
                <FormLabel>{t('editor.label')}</FormLabel>
                <div className="flex-1" />
                <FormMessage className="text-[14px]" />
            </div>

            {/* 预设模板 */}
            <div className="flex flex-col gap-2">
                <span className="text-[12px] text-foreground/60">{t('editor.insert_template')}</span>
                <div className="grid grid-cols-2 md:grid-cols-4 gap-2">
                    {JUDGE_SCRIPT_TEMPLATE_IDS.map((id) => (
                        <button
                            key={id}
                            type="button"
                            onClick={() => handleTemplateClick(id)}
                            className={cn(
                                // 固定高度：标题一行加描述两行，各模板卡片大小一致
                                'flex h-[72px] items-start gap-2 overflow-hidden rounded-lg border px-3 py-2 text-left transition-colors cursor-pointer',
                                isCurrentTemplate(id)
                                    ? 'border-primary bg-primary/10'
                                    : 'border-border/50 hover:bg-foreground/5',
                            )}
                        >
                            <span className="mt-[2px] shrink-0">{TEMPLATE_ICONS[id]}</span>
                            <span className="flex flex-col min-w-0">
                                <span className="text-[14px] leading-5 font-bold truncate">{t(`templates.${id}`)}</span>
                                <span className="text-[12px] leading-4 text-foreground/60 line-clamp-2" title={t(`template_desc.${id}`)}>{t(`template_desc.${id}`)}</span>
                            </span>
                        </button>
                    ))}
                </div>
            </div>

            <LazyThemedEditor
                key={editorKey}
                value={value ?? ''}
                onChange={(v) => onChange(v ?? '')}
                language="javascript"
                className="h-[420px]"
                options={{ minimap: { enabled: false }, tabSize: 4, scrollBeyondLastLine: false }}
            />
            <FormDescription>{t('editor.description')}</FormDescription>

            {/* Flag 模板变量：脚本模式下没有 Flag 输入框，说明放在脚本旁边 */}
            <div className="flex flex-col gap-[2px] rounded-xl border border-border/50 px-4 py-3 text-[12px] text-foreground/60">
                <span className="text-[13px] font-semibold text-foreground/80">{t('template_vars.title')}</span>
                {(t('template_vars.lines', { returnObjects: true }) as string[]).map((line, i) => (
                    <span key={i}>{line}</span>
                ))}
            </div>

            {/* 测试运行 */}
            <div className="flex flex-col rounded-xl border border-border/50">
                <div className="flex items-center gap-2 px-4 py-3">
                    <button
                        type="button"
                        className="flex items-center gap-2 flex-1 text-left cursor-pointer select-none"
                        onClick={() => setTestOpen((o) => !o)}
                    >
                        <FlaskConical size={18} />
                        <span className="font-semibold">{t('test.title')}</span>
                        <span className="text-[12px] text-foreground/60 hidden md:inline">{t('test.description')}</span>
                        <ChevronDown size={16} className={cn('ml-auto transition-transform', testOpen && 'rotate-180')} />
                    </button>
                    <Button type="button" variant="outline" size="sm" disabled={testing} onClick={runTest}>
                        <Play />
                        {testing ? t('test.running') : t('test.run')}
                    </Button>
                </div>

                {testOpen && (
                    <div className="flex flex-col gap-4 border-t border-border/50 p-4">
                        <div className="grid grid-cols-2 gap-3">
                            {TEST_FIELDS.map((field) => (
                                <label key={field} className="flex flex-col gap-1 text-[12px]">
                                    <span className="text-foreground/70">{t(`test.fields.${field}`)}</span>
                                    <Input
                                        value={testInput[field]}
                                        onChange={(e) => setTestInput((prev) => ({ ...prev, [field]: e.target.value }))}
                                    />
                                </label>
                            ))}
                        </div>

                        {testResult && resultStatus && (
                            <div className="flex flex-col gap-3" data-testid="judge-script-test-result">
                                <div className="flex items-center gap-3 flex-wrap">
                                    <span
                                        className={cn(
                                            'rounded-full px-3 py-1 text-sm font-bold',
                                            resultStatus === 'ac' && 'bg-green-500/20 text-green-600',
                                            resultStatus === 'wa' && 'bg-red-500/20 text-red-500',
                                            resultStatus === 'error' && 'bg-yellow-500/20 text-yellow-600',
                                        )}
                                    >
                                        {t(`test.result.${resultStatus}`)}
                                    </span>
                                    {testResult.part && (
                                        <span className="text-[12px] text-foreground/80" data-testid="judge-script-test-part">
                                            {t('test.result.part', { part: partName(testResult.part) })}
                                        </span>
                                    )}
                                    <span className="text-[12px] text-foreground/60">
                                        {t('test.result.duration', { ms: testResult.duration_ms.toFixed(2) })}
                                    </span>
                                </div>
                                {testResult.error && (
                                    <pre className="whitespace-pre-wrap break-all rounded-md bg-yellow-500/10 p-2 text-[12px]">{testResult.error}</pre>
                                )}

                                {/* 分段配置 */}
                                {!testResult.error && (
                                    testResult.parts && testResult.parts.length > 0 ? (
                                        <div className="flex flex-col gap-2 rounded-lg bg-foreground/5 p-3 text-[12px]">
                                            <span className="font-semibold text-[14px]">{t('parts.title', { count: testResult.parts.length })}</span>
                                            <div className="flex flex-col gap-1">
                                                {testResult.parts.map((p) => (
                                                    <div
                                                        key={p.id}
                                                        className={cn(
                                                            'flex items-center gap-2 rounded-md px-2 py-1',
                                                            p.id === testResult.part && 'bg-green-500/15',
                                                        )}
                                                    >
                                                        <span className="font-bold">{p.name}</span>
                                                        <span className="text-foreground/50 font-mono">{p.id}</span>
                                                        {p.flag && (
                                                            <span className="text-foreground/50 font-mono truncate" title={t('parts.flag_template')}>{p.flag}</span>
                                                        )}
                                                        <div className="flex-1" />
                                                        {testResult.part_flags?.[p.id] && (
                                                            <button
                                                                type="button"
                                                                title={t('parts.example_flag')}
                                                                className="font-mono rounded bg-foreground/10 px-2 hover:bg-foreground/20 cursor-pointer truncate max-w-[45%]"
                                                                onClick={() => setTestInput((prev) => ({ ...prev, flag: testResult.part_flags?.[p.id] ?? '' }))}
                                                            >
                                                                {testResult.part_flags[p.id]}
                                                            </button>
                                                        )}
                                                        <span className="font-mono">{Math.round(p.ratio * 1000) / 10}%</span>
                                                    </div>
                                                ))}
                                            </div>
                                            <div className="flex items-center gap-4 text-foreground/70">
                                                <span>{t('parts.decay')}: {t(`parts.decay_${testResult.decay_mode ?? 'whole'}`)}</span>
                                                <span>{t('parts.blood')}: {t(`parts.blood_${testResult.blood_mode ?? 'whole'}`)}</span>
                                                <div className="flex-1" />
                                                {Object.keys(partFlags).length > 0 && (
                                                    <button
                                                        type="button"
                                                        className="flex items-center gap-1 hover:text-foreground cursor-pointer"
                                                        onClick={() => setPartFlags({})}
                                                    >
                                                        <RefreshCw size={12} />
                                                        {t('parts.regenerate')}
                                                    </button>
                                                )}
                                            </div>
                                            {Object.keys(partFlags).length > 0 && (
                                                <span className="text-foreground/60">{t('parts.example_flag')}</span>
                                            )}
                                        </div>
                                    ) : (
                                        <span className="text-[12px] text-foreground/60">{t('parts.none')}</span>
                                    )
                                )}

                                <span className="text-[12px] text-foreground/70">{t('test.result.logs')}</span>
                                <pre className="max-h-[200px] overflow-auto whitespace-pre-wrap break-all rounded-md bg-foreground/5 p-2 text-[12px]">
                                    {testResult.logs.length ? testResult.logs.join('\n') : t('test.result.no_logs')}
                                </pre>
                            </div>
                        )}
                    </div>
                )}
            </div>

            <AlertDialog open={pendingTemplate !== null} onOpenChange={(open) => !open && setPendingTemplate(null)}>
                <AlertDialogContent>
                    <AlertDialogHeader>
                        <AlertDialogTitle>{t('editor.replace_title')}</AlertDialogTitle>
                        <AlertDialogDescription>{t('editor.replace_description')}</AlertDialogDescription>
                    </AlertDialogHeader>
                    <AlertDialogFooter>
                        <AlertDialogCancel>{t('editor.cancel')}</AlertDialogCancel>
                        <AlertDialogAction
                            onClick={() => {
                                if (pendingTemplate) insertTemplate(pendingTemplate);
                                setPendingTemplate(null);
                            }}
                        >
                            {t('editor.confirm')}
                        </AlertDialogAction>
                    </AlertDialogFooter>
                </AlertDialogContent>
            </AlertDialog>
        </div>
    );
}
