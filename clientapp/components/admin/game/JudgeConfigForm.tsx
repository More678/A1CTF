
import { Input } from 'components/ui/input';
import {
    FormField,
    FormItem,
    FormLabel,
    FormMessage,
    FormControl,
    FormDescription,
} from 'components/ui/form';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from 'components/ui/select';
import { Switch } from 'components/ui/switch';
import { useFieldArray, useWatch } from 'react-hook-form';
import { JudgeScriptEditor, useScriptFlagConfig } from 'components/admin/judge/JudgeScriptEditor';
import dayjs from 'dayjs';
import { ScanBarcode, FileCode, ClockArrowUp, PlusCircle, Trash2, AppWindowMac, PencilRulerIcon, X, CalendarClock } from 'lucide-react';
import { DateTimePicker24h } from 'components/ui/data-time-picker';
import { useTranslation } from 'react-i18next';
import { Button } from 'components/ui/button';
import EditorDialog from 'components/modules/EditorDialog';
import AlertConformer from 'components/modules/AlertConformer';
import ChallengeScoreGraph from 'components/modules/ChallengeScoreGraph';
import { LibrarySyncBar } from './LibrarySyncBar';
import { PoolFlagSection, useFlagTypeSwitch } from 'components/admin/AttachmentPoolEditor';
import { DisabledHint } from 'components/admin/DisabledHint';
import { LeetSwitchField } from 'components/admin/LeetSwitchField';

interface JudgeConfigFormProps {
    /** react-hook-form control 对象 */
    control: any;
    /** 传入整个 form 实例, 用于校验 */
    form: any;
    /** 当前比赛，附件池查看分配只看这场比赛 */
    gameId?: number;
}

/**
 * 比赛题目评测配置表单
 * 从 EditGameView.tsx 中抽离出的子模块, 使主文件更简洁
 */
export function JudgeConfigForm({ control, form, gameId }: JudgeConfigFormProps) {
    const { t } = useTranslation("challenge_manage")
    const { t: tScript } = useTranslation('judge_script');
    const { t: tEdit } = useTranslation('challenge_edit');

    // 根据评测类型动态渲染 flag / script 输入框；flag_type 和附件池属于题库题目，保存时写回题库
    const [judgeType, flagTemplate, challengeId, flagType, leet] = useWatch({
        control,
        name: [`judge_config.judge_type`, `judge_config.flag_template`, `challenge_id`, `flag_type`, `judge_config.leet`],
    });

    // 评测脚本声明了 FLAG_TYPE / FLAG 时，Flag 类型和 flag 模板由脚本决定
    const scriptFlag = useScriptFlagConfig(form);
    const { change: switchFlagType, dialog: flagTypeSwitchDialog } = useFlagTypeSwitch(form);

    // Hints 动态字段
    const {
        fields: hintFields,
        append: appendHint,
        remove: removeHint,
    } = useFieldArray({
        control,
        name: `hints`,
    });

    const [
        difficulty,
        total_score,
        minimal_score
    ] = useWatch({
        control,
        name: ['difficulty', 'total_score', 'minimal_score'],
    })

    return (
        <>
            {flagTypeSwitchDialog}
            {challengeId ? <LibrarySyncBar form={form} challengeId={challengeId} /> : null}

            <span className="text-lg font-bold">评测设置</span>

            {/* 评测模式和 Flag 类型始终并排显示，无法修改时禁用并给出提示 */}
            <div className="grid grid-cols-2 gap-4 items-start">
                <FormField
                    control={form.control}
                    name={`judge_config.judge_type`}
                    render={({ field }) => (
                        <FormItem className="select-none">
                            <div className="flex items-center h-[20px]">
                                <FormLabel>{tScript('mode.label')}</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <Select onValueChange={field.onChange} value={field.value}>
                                <FormControl>
                                    <SelectTrigger>
                                        <SelectValue placeholder={tScript('mode.placeholder')} />
                                    </SelectTrigger>
                                </FormControl>
                                <SelectContent className="w-full flex">
                                    <SelectItem value="DYNAMIC">
                                        <div className="w-full flex gap-2 items-center h-[30px]">
                                            <ScanBarcode size={21} />
                                            <span className="text-[14px] font-bold">{tScript('mode.text')}</span>
                                        </div>
                                    </SelectItem>
                                    <SelectItem value="SCRIPT">
                                        <div className="w-full flex gap-2 items-center h-[30px]">
                                            <FileCode size={21} />
                                            <span className="text-[14px] font-bold">{tScript('mode.script')}</span>
                                        </div>
                                    </SelectItem>
                                </SelectContent>
                            </Select>
                            <FormDescription>{tScript('mode.description')}</FormDescription>
                        </FormItem>
                    )}
                />

                <FormField
                    control={form.control}
                    name="flag_type"
                    render={({ field }) => (
                        <FormItem className="select-none">
                            <div className="flex items-center h-[20px]">
                                <FormLabel>{tEdit('form.flag.label')}</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <DisabledHint tone={scriptFlag.flagType ? 'warning' : undefined} hint={tScript('form_lock.flag_type')}>
                                <Select onValueChange={(e) => switchFlagType(e, field.onChange)} value={field.value} disabled={!!scriptFlag.flagType}>
                                    <FormControl>
                                        <SelectTrigger>
                                            <SelectValue placeholder={tEdit('form.flag.placeholder')} />
                                        </SelectTrigger>
                                    </FormControl>
                                    <SelectContent className="w-full flex">
                                        <SelectItem value="FlagTypeDynamic">
                                            <span className="text-[14px] font-bold">{tEdit('form.flag.dynamic')}</span>
                                        </SelectItem>
                                        <SelectItem value="FlagTypeStatic">
                                            <span className="text-[14px] font-bold">{tEdit('form.flag.static')}</span>
                                        </SelectItem>
                                        <SelectItem value="FlagTypeAttachmentPool">
                                            <span className="text-[14px] font-bold">{tEdit('form.flag.pool')}</span>
                                        </SelectItem>
                                    </SelectContent>
                                </Select>
                            </DisabledHint>
                            <FormDescription>{tEdit('form.flag.in_game_type_description')}</FormDescription>
                        </FormItem>
                    )}
                />
            </div>

            {flagType === 'FlagTypeAttachmentPool' && (
                <PoolFlagSection control={control} form={form} challengeId={challengeId} gameId={gameId} />
            )}
            {/* 文字匹配显示 Flag 输入框和模板变量说明，脚本匹配显示评测脚本（flag 模板由脚本里的 FLAG 声明） */}
            {flagType !== 'FlagTypeAttachmentPool' && judgeType !== 'SCRIPT' && (
                <FormField
                    control={form.control}
                    name={`judge_config.flag_template`}
                    render={({ field }) => (
                        <FormItem className="select-none">
                            <div className="flex items-center h-[20px]">
                                <FormLabel>Flag</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <FormControl>
                                <Input {...field} />
                            </FormControl>
                            <div className="flex flex-col text-[12px] text-foreground/60">
                                <span>Flag支持模板变量</span>
                                <span>[team_hash] 部分会被替换成队伍唯一标识符</span>
                                <span>[team_name] 部分会被替换成队伍名称</span>
                                <span>[game_id] 部分会被替换成比赛ID</span>
                                <span>[uuid] 部分会被替换成随机UUID</span>
                                <span>[random_string_??] 部分会被替换成随机字符串, 其中??表示字符串长度</span>
                                <span>动态Flag默认启用Leet进行反作弊，可以在下方关闭</span>
                                <span>模板变量部分不会被Leet替换</span>
                            </div>
                        </FormItem>
                    )}
                />
            )}
            <LeetSwitchField control={control} />

            {judgeType === 'SCRIPT' && (
                <FormField
                    control={form.control}
                    name={`judge_config.judge_script`}
                    render={({ field }) => (
                        <FormItem className="select-none">
                            <FormControl>
                                <JudgeScriptEditor
                                    value={field.value}
                                    onChange={field.onChange}
                                    flagTemplate={flagTemplate}
                                    leet={leet}
                                    challengeId={challengeId}
                                />
                            </FormControl>
                        </FormItem>
                    )}
                />
            )}

            <span className="text-lg font-bold">分数设置</span>
            <div className="flex gap-6">
                <div className="flex flex-col gap-8 w-[35%]">
                    {/* 题目总分 */}
                    <FormField
                        control={form.control}
                        name={`total_score`}
                        render={({ field }) => (
                            <FormItem className="select-none">
                                <div className="flex items-center h-[20px]">
                                    <FormLabel>题目总分</FormLabel>
                                    <div className="flex-1" />
                                    <FormMessage className="text-[14px]" />
                                </div>
                                <FormControl>
                                    <Input {...field} value={field.value ?? ''} />
                                </FormControl>
                                <div className="flex flex-col text-[12px] text-foreground/60">
                                    <span>这里是题目的最大分数</span>
                                    <span>在开启动态积分的情况下，积分会自动衰减</span>
                                </div>
                            </FormItem>
                        )}
                    />

                    {/* 题目最小分数 */}
                    <FormField
                        control={form.control}
                        name={`minimal_score`}
                        render={({ field }) => (
                            <FormItem className="select-none">
                                <div className="flex items-center h-[20px]">
                                    <FormLabel>题目最低分</FormLabel>
                                    <div className="flex-1" />
                                    <FormMessage className="text-[14px]" />
                                </div>
                                <FormControl>
                                    <Input {...field} value={field.value ?? ''} />
                                </FormControl>
                                <div className="flex flex-col text-[12px] text-foreground/60">
                                    <span>这里是题目的最小分数</span>
                                    <span>积分衰减不会小于这个分数</span>
                                </div>
                            </FormItem>
                        )}
                    />

                    {/* 题目难度系数 */}
                    <FormField
                        control={form.control}
                        name={`difficulty`}
                        render={({ field }) => (
                            <FormItem className="select-none">
                                <div className="flex items-center h-[20px]">
                                    <FormLabel>题目难度系数</FormLabel>
                                    <div className="flex-1" />
                                    <FormMessage className="text-[14px]" />
                                </div>
                                <FormControl>
                                    <Input {...field} value={field.value ?? ''} />
                                </FormControl>
                                <div className="flex flex-col text-[12px] text-foreground/60">
                                    <span>这里是题目的难度系数, 会影响分数曲线</span>
                                </div>
                            </FormItem>
                        )}
                    />
                </div>
                <div className="flex-1">
                    <ChallengeScoreGraph
                        S={total_score}
                        d={difficulty}
                        r={minimal_score / total_score}
                        onDChange={(v) => {
                            form.setValue(`difficulty`, v)
                        }}
                    />
                </div>
            </div>

            <FormField
                control={form.control}
                name={`enable_blood_reward`}
                render={({ field }) => (
                    <FormItem className="flex flex-row items-center space-y-0 justify-between rounded-xl border border-border/50 p-4">
                        <div className="space-y-0.5">
                            <FormLabel>三血加分</FormLabel>
                            <FormDescription>是否开启三血加分</FormDescription>
                        </div>
                        <FormControl>
                            <Switch checked={field.value} onCheckedChange={field.onChange} />
                        </FormControl>
                    </FormItem>
                )}
            />

            {/* Hints */}
            <div className="flex items-center w-full gap-2">
                <span className="text-lg font-bold">Hints: </span>
                <div className="flex-1" />
                <Button
                    type="button"
                    variant={"ghost"}
                    className="[&_svg]:size-5 bg-foreground/10 hover:hover:bg-foreground/15"
                    onClick={() => {
                        appendHint({
                            content: "",
                            create_time: new Date().toISOString(),
                            visible: false,
                            release_time: null
                        })

                    }}
                >
                    <PlusCircle />
                    添加Hint
                </Button>
            </div>

            {hintFields.length > 0 ? (
                <div className="flex flex-col gap-3">
                    {hintFields.map((e, hintIndex) => (
                        <div className="w-full flex flex-col" key={e.id}>
                            <div className="flex gap-2 items-center space-y-0 select-none bg-foreground/5 rounded-2xl px-5 py-2">
                                <div className='flex gap-4'>
                                    <AppWindowMac />
                                    <span>提示{hintIndex + 1}</span>
                                </div>
                                <div className="flex-1" />
                                <FormField
                                    control={control}
                                    name={`hints.${hintIndex}.visible`}
                                    render={({ field }) => (
                                        <FormItem className="flex">
                                            <FormControl>
                                                <Switch checked={field.value} onCheckedChange={(v) => {
                                                    field.onChange(v)
                                                    form.setValue(`hints.${hintIndex}.create_time`, new Date().toISOString())
                                                }} />
                                            </FormControl>
                                        </FormItem>
                                    )}
                                />
                                <FormField
                                    control={control}
                                    name={`hints.${hintIndex}.create_time`}
                                    render={({ field }) => (
                                        <FormItem className="flex">
                                            <FormControl>
                                                <div className="bg-foreground/10 flex gap-2 items-center px-[9px] py-[5px] rounded-full" title={t("hint_create_time_tip")}>
                                                    <ClockArrowUp size={20} />
                                                    <span className="text-sm whitespace-nowrap">
                                                        {t("hint_create_time")}: {field.value ? dayjs(field.value).format('YYYY-MM-DD HH:mm:ss') : ''}
                                                    </span>
                                                </div>
                                            </FormControl>
                                        </FormItem>
                                    )}
                                />
                                {/* 定时放出：设置后即使开关为可见，也要到该时间才对选手可见；清除则恢复原有行为 */}
                                <FormField
                                    control={control}
                                    name={`hints.${hintIndex}.release_time`}
                                    render={({ field }) => (
                                        // ml-4 与左侧发布时间拉开间隔；样式与发布时间标签一致，点击弹出时间选择
                                        <FormItem className="flex items-center gap-1 space-y-0 ml-4">
                                            <FormControl>
                                                <DateTimePicker24h
                                                    date={field.value ? dayjs(field.value).toDate() : undefined}
                                                    onDateSelect={(date) => field.onChange(date.toISOString())}
                                                    trigger={
                                                        <button type="button" title={t("hint_release_time_tip")}
                                                            className={`flex gap-2 items-center px-[9px] py-[5px] rounded-full cursor-pointer transition-colors ${field.value ? "bg-blue-500/20 hover:bg-blue-500/30" : "bg-foreground/10 hover:bg-foreground/15"}`}
                                                        >
                                                            <CalendarClock size={20} />
                                                            <span className="text-sm whitespace-nowrap">
                                                                {t("hint_release_time")}: {field.value ? dayjs(field.value).format('YYYY-MM-DD HH:mm:ss') : t("hint_release_time_unset")}
                                                            </span>
                                                        </button>
                                                    }
                                                />
                                            </FormControl>
                                            {field.value ? (
                                                <Button variant="ghost" size="icon" type="button"
                                                    className='rounded-full bg-foreground/10 hover:hover:bg-foreground/15 cursor-pointer'
                                                    title={t("hint_release_time_clear")}
                                                    onClick={() => field.onChange(null)}
                                                >
                                                    <X />
                                                </Button>
                                            ) : null}
                                        </FormItem>
                                    )}
                                />
                                <FormField
                                    control={control}
                                    name={`hints.${hintIndex}.content`}
                                    render={({ field }) => (
                                        <FormItem className="flex">
                                            <FormControl>
                                                <EditorDialog
                                                    value={field.value}
                                                    onChange={(value) => {
                                                        field.onChange(value)
                                                        form.setValue(`hints.${hintIndex}.create_time`, new Date().toISOString())
                                                    }}
                                                    language="markdown"
                                                    title={`编辑内容 - 提示${hintIndex + 1}`}
                                                >
                                                    <Button variant="ghost" size="icon" className='rounded-full bg-foreground/10 hover:hover:bg-foreground/15 cursor-pointer' type="button" onClick={() => { }}>
                                                        <PencilRulerIcon />
                                                    </Button>
                                                </EditorDialog>
                                            </FormControl>
                                        </FormItem>
                                    )}
                                />
                                <AlertConformer
                                    title='删除提示'
                                    description='你确定要删除这条 Hint 吗'
                                    type='danger'
                                    onConfirm={() => removeHint(hintIndex)}
                                >
                                    <Button variant="ghost" size="icon" className='rounded-full bg-foreground/10 hover:hover:bg-red-400/90 cursor-pointer' type="button">
                                        <Trash2 />
                                    </Button>
                                </AlertConformer>
                            </div>
                        </div>
                    ))}
                </div>
            ) : (
                <span className="text-sm mt-[-10px]">还没有提示哦</span>
            )}
        </>
    );
} 