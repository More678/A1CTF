import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import CodeEditor from '@uiw/react-textarea-code-editor';
import { FlaskConical, Play } from 'lucide-react';

import { Button } from 'components/ui/button';
import { Input } from 'components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from 'components/ui/select';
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
import { api } from 'utils/ApiHelper';
import { AdminTestJudgeScriptResult, JudgeScriptTestContext } from 'utils/A1API';
import {
    DEFAULT_JUDGE_SCRIPT_TEMPLATE,
    getJudgeScriptTemplate,
    JUDGE_SCRIPT_TEMPLATE_IDS,
    JudgeScriptTemplateId,
} from 'utils/judgeScriptTemplates';
import { cn } from 'lib/utils';

interface JudgeScriptEditorProps {
    value: string | undefined | null;
    onChange: (value: string) => void;
    /** 测试运行时预填的 flag 模板 */
    flagTemplate?: string;
    gameId?: number;
    challengeId?: number;
}

type TestField = 'flag' | 'team_flag' | 'flag_template' | 'pool_flag' | 'team_hash' | 'team_name';

const TEST_FIELDS: TestField[] = ['flag', 'team_flag', 'flag_template', 'pool_flag', 'team_hash', 'team_name'];

/**
 * 评测脚本编辑器：模板插入、代码编辑和测试运行
 */
export function JudgeScriptEditor({ value, onChange, flagTemplate, gameId, challengeId }: JudgeScriptEditorProps) {
    const { t, i18n } = useTranslation('judge_script');

    const [pendingTemplate, setPendingTemplate] = useState<JudgeScriptTemplateId | null>(null);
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

    // 第一次切换到脚本模式且编辑器为空时，自动填入默认模板
    useEffect(() => {
        if (!value || value.trim() === '') {
            onChange(getJudgeScriptTemplate(DEFAULT_JUDGE_SCRIPT_TEMPLATE, i18n.language));
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const insertTemplate = (id: JudgeScriptTemplateId) => {
        onChange(getJudgeScriptTemplate(id, i18n.language));
        setTestResult(null);
    };

    const handleTemplateSelect = (id: string) => {
        const templateId = id as JudgeScriptTemplateId;
        if (!value || value.trim() === '') {
            insertTemplate(templateId);
        } else {
            setPendingTemplate(templateId);
        }
    };

    const runTest = () => {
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
        };

        setTesting(true);
        api.admin.testJudgeScript({ script: value, ctx })
            .then((res) => setTestResult(res.data.data))
            .finally(() => setTesting(false));
    };

    const resultStatus = testResult ? (testResult.error ? 'error' : testResult.correct ? 'ac' : 'wa') : null;

    return (
        <div className="flex flex-col gap-3">
            <div className="flex items-center gap-2">
                <span className="text-sm font-medium">{t('editor.label')}</span>
                <div className="flex-1" />
                <Select value="" onValueChange={handleTemplateSelect}>
                    <SelectTrigger className="w-[260px]">
                        <SelectValue placeholder={t('editor.insert_template')} />
                    </SelectTrigger>
                    <SelectContent>
                        {JUDGE_SCRIPT_TEMPLATE_IDS.map((id) => (
                            <SelectItem key={id} value={id}>
                                {t(`templates.${id}`)}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
            </div>

            <CodeEditor
                value={value ?? ''}
                language="js"
                placeholder={t('editor.placeholder')}
                onChange={(evn) => onChange(evn.target.value)}
                padding={15}
                style={{
                    minHeight: 260,
                    borderRadius: 5,
                    fontFamily: 'ui-monospace,SFMono-Regular,SF Mono,Consolas,Liberation Mono,Menlo,monospace',
                }}
            />
            <span className="text-[12px] text-foreground/60">{t('editor.description')}</span>

            {/* 测试运行 */}
            <div className="flex flex-col gap-3 rounded-xl border border-border/50 p-4">
                <div className="flex items-center gap-2">
                    <FlaskConical size={18} />
                    <span className="font-semibold">{t('test.title')}</span>
                    <div className="flex-1" />
                    <Button type="button" variant="outline" size="sm" disabled={testing} onClick={runTest}>
                        <Play />
                        {testing ? t('test.running') : t('test.run')}
                    </Button>
                </div>
                <span className="text-[12px] text-foreground/60">{t('test.description')}</span>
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
                    <div className="flex flex-col gap-2" data-testid="judge-script-test-result">
                        <div className="flex items-center gap-3">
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
                                    {t('test.result.part', { part: testResult.part })}
                                </span>
                            )}
                            <span className="text-[12px] text-foreground/60">
                                {t('test.result.duration', { ms: testResult.duration_ms.toFixed(2) })}
                            </span>
                        </div>
                        {testResult.error && (
                            <pre className="whitespace-pre-wrap break-all rounded-md bg-yellow-500/10 p-2 text-[12px]">{testResult.error}</pre>
                        )}
                        <span className="text-[12px] text-foreground/70">{t('test.result.logs')}</span>
                        <pre className="max-h-[200px] overflow-auto whitespace-pre-wrap break-all rounded-md bg-foreground/5 p-2 text-[12px]">
                            {testResult.logs.length ? testResult.logs.join('\n') : t('test.result.no_logs')}
                        </pre>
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
