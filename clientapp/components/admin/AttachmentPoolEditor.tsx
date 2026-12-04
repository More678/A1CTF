import { useRef, useState } from "react";
import { useFieldArray, useWatch } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "react-toastify/unstyled";
import { Download, FileArchive, Files, ListChecks, ListX, PlusCircle, RefreshCcw, Trash2 } from "lucide-react";

import { Button } from "components/ui/button";
import { FormControl, FormField, FormItem, FormLabel, FormMessage } from "components/ui/form";
import { Input } from "components/ui/input";
import { Badge } from "components/ui/badge";
import { Checkbox } from "components/ui/checkbox";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "components/ui/dialog";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "components/ui/table";
import { ConfirmDialog, DialogOption } from "components/dialogs/ConfirmDialog";
import * as z from "zod";
import { AdminChallengeConfig, Attachment as AttachmentConfig, AttachmentPoolAssignment } from "utils/A1API";
import { api, createSkipGlobalErrorConfig } from "utils/ApiHelper";

type PoolEntry = { file_id: string; flag: string; file_name?: string };

/** 把下载到的 Blob 按指定文件名保存 */
function saveBlob(blob: Blob, filename: string) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
}

interface AttachmentPoolEditorProps {
    control: any;
    form: any;
    index: number;
    /** 已保存的题目才有，用于重新分配和查看分配 */
    challengeId?: number;
}

/**
 * 动态Flag（附件池）的条目编辑器：导入 zip / 多个文件、编辑每个条目的 flag、重新分配、查看各队伍的分配。
 */
export function AttachmentPoolEditor({ control, form, index, challengeId }: AttachmentPoolEditorProps) {
    const { t } = useTranslation("challenge_edit");
    const name = `attachments.${index}.pool`;

    const { fields, append, remove } = useFieldArray({ control, name });
    const watched: PoolEntry[] = useWatch({ control, name }) ?? [];
    // 刚追加的条目在 useWatch 里可能还没更新，fields 在追加时就带着完整值（含原文件名），两者合并，以 useWatch 的编辑结果为准
    const entries: PoolEntry[] = fields.map((f, i) => ({ ...(f as unknown as PoolEntry), ...watched[i] }));

    // 勾选的条目（按 useFieldArray 的 field.id 记录，删除后下标变化也不会错）
    const [selected, setSelected] = useState<Set<string>>(new Set());
    const selectedCount = fields.filter((f) => selected.has(f.id)).length;
    const allSelected = fields.length > 0 && selectedCount === fields.length;
    const [importing, setImporting] = useState(false);
    const [downloading, setDownloading] = useState(false);
    const archiveInput = useRef<HTMLInputElement>(null);
    const filesInput = useRef<HTMLInputElement>(null);

    const [assignments, setAssignments] = useState<AttachmentPoolAssignment[] | null>(null);
    const [dialogOption, setDialogOption] = useState<DialogOption>({ isOpen: false, message: "" });

    const doImport = (field: "archive" | "files", fileList: FileList | null) => {
        if (!fileList || fileList.length === 0) return;
        const data = new FormData();
        Array.from(fileList).forEach((f) => data.append(field, f));

        setImporting(true);
        api.admin.importAttachmentPool(data).then((res) => {
            const imported = res.data.data;
            // 原始文件名随条目一起保存，保存后仍可看到
            imported.forEach((e) => append({ file_id: e.file_id, flag: e.flag, file_name: e.file_name }));
            form.trigger(name);
            toast.success(t("attachment.pool.import_success", { count: imported.length }));
            const skipped = res.data.skipped ?? [];
            if (skipped.length > 0) {
                toast.warning(t("attachment.pool.import_skipped", { count: skipped.length }), { autoClose: 15000 });
            }
        }).finally(() => {
            setImporting(false);
            if (archiveInput.current) archiveInput.current.value = "";
            if (filesInput.current) filesInput.current.value = "";
        });
    };

    const toggle = (id: string, checked: boolean) => {
        setSelected((prev) => {
            const next = new Set(prev);
            if (checked) next.add(id); else next.delete(id);
            return next;
        });
    };

    const removeEntries = (indexes: number[], message: string) => {
        if (indexes.length === 0) return;
        setDialogOption({
            isOpen: true,
            title: t("attachment.pool.remove_title"),
            message,
            onConfirm: () => {
                remove(indexes);
                setSelected(new Set());
                form.trigger(name);
            },
        });
    };

    const removeSelected = () => removeEntries(
        selectedIndexes(),
        t("attachment.pool.remove_selected_confirm", { count: selectedCount }),
    );

    const removeAll = () => removeEntries(
        fields.map((_, i) => i),
        t("attachment.pool.remove_all_confirm", { count: fields.length }),
    );

    // 单个下载：取原文件内容，按导入时的原始文件名保存（下载接口响应头里是统一的中性文件名）
    const downloadOne = (i: number) => {
        const entry = entries[i];
        if (!entry?.file_id) return;
        api.instance.get(`/api/file/download/${entry.file_id}`, createSkipGlobalErrorConfig({ responseType: "blob" }))
            .then((res) => saveBlob(res.data, entry.file_name || `${i + 1}_${entry.file_id}`))
            .catch(() => toast.error(t("attachment.pool.download_failed")));
    };

    // 批量下载：打包成带 manifest.json 的 zip，格式和导入一致，可以直接再导入
    const downloadEntries = (indexes: number[]) => {
        const list = indexes.map((i) => entries[i]).filter((e) => e?.file_id);
        if (list.length === 0) return;
        setDownloading(true);
        api.admin.exportAttachmentPool(
            { entries: list.map((e) => ({ file_id: e.file_id, flag: e.flag, file_name: e.file_name })) },
            createSkipGlobalErrorConfig(),
        )
            .then((res) => saveBlob(res.data, "attachment_pool.zip"))
            .catch(() => toast.error(t("attachment.pool.download_failed")))
            .finally(() => setDownloading(false));
    };
    const selectedIndexes = () => fields.flatMap((f, i) => (selected.has(f.id) ? [i] : []));

    const reassign = () => {
        if (!challengeId) return;
        setDialogOption({
            isOpen: true,
            title: t("attachment.pool.reassign"),
            message: t("attachment.pool.reassign_confirm"),
            onConfirm: () => {
                api.admin.reassignAttachmentPool(challengeId).then((res) => {
                    toast.success(t("attachment.pool.reassign_success", { count: res.data.data.changed_teams }));
                });
            },
        });
    };

    const showAssignments = () => {
        if (!challengeId) return;
        api.admin.getAttachmentPoolAssignments(challengeId).then((res) => {
            setAssignments(res.data.data);
        });
    };

    return (
        <div className="mt-4 flex flex-col gap-3">
            <ConfirmDialog settings={dialogOption} setSettings={setDialogOption} />

            <div className="text-sm text-muted-foreground whitespace-pre-line">{t("attachment.pool.description")}</div>

            <div className="flex flex-wrap gap-2">
                <input ref={archiveInput} type="file" accept=".zip" className="hidden"
                    onChange={(e) => doImport("archive", e.target.files)} />
                <input ref={filesInput} type="file" multiple className="hidden"
                    onChange={(e) => doImport("files", e.target.files)} />
                <Button type="button" variant="outline" disabled={importing} onClick={() => archiveInput.current?.click()}>
                    <FileArchive />
                    {t("attachment.pool.import_archive")}
                </Button>
                <Button type="button" variant="outline" disabled={importing} onClick={() => filesInput.current?.click()}>
                    <Files />
                    {t("attachment.pool.import_files")}
                </Button>
                <Button type="button" variant="outline" onClick={() => append({ file_id: "", flag: "" })}>
                    <PlusCircle />
                    {t("attachment.pool.add_entry")}
                </Button>
                <div className="flex-1" />
                {challengeId ? (
                    <>
                        <Button type="button" variant="outline" onClick={showAssignments}>
                            <ListChecks />
                            {t("attachment.pool.assignments")}
                        </Button>
                        <Button type="button" variant="outline" onClick={reassign}>
                            <RefreshCcw />
                            {t("attachment.pool.reassign")}
                        </Button>
                    </>
                ) : null}
            </div>

            <div className="flex flex-wrap items-center gap-2">
                <span className="text-sm">{t("attachment.pool.count", { count: fields.length })}</span>
                <div className="flex-1" />
                <Button type="button" variant="outline" size="sm" disabled={selectedCount === 0 || downloading}
                    onClick={() => downloadEntries(selectedIndexes())}>
                    <Download />
                    {t("attachment.pool.download_selected", { count: selectedCount })}
                </Button>
                <Button type="button" variant="outline" size="sm" disabled={fields.length === 0 || downloading}
                    onClick={() => downloadEntries(fields.map((_, i) => i))}>
                    <Download />
                    {t("attachment.pool.download_all")}
                </Button>
                <Button type="button" variant="outline" size="sm" disabled={selectedCount === 0} onClick={removeSelected}>
                    <ListX />
                    {t("attachment.pool.remove_selected", { count: selectedCount })}
                </Button>
                <Button type="button" variant="outline" size="sm" disabled={fields.length === 0} onClick={removeAll}
                    className="text-destructive hover:text-destructive">
                    <Trash2 />
                    {t("attachment.pool.remove_all")}
                </Button>
            </div>
            {form.formState.errors?.attachments?.[index]?.pool?.message && (
                <span className="text-sm text-destructive">{form.formState.errors.attachments[index].pool.message}</span>
            )}

            {fields.length > 0 && (
                <div className="rounded-lg border max-h-[420px] overflow-auto">
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead className="w-8 pr-0">
                                    <Checkbox checked={allSelected ? true : selectedCount > 0 ? "indeterminate" : false}
                                        onCheckedChange={(v) => setSelected(v === true ? new Set(fields.map((f) => f.id)) : new Set())} />
                                </TableHead>
                                <TableHead className="w-8 px-1 text-center">#</TableHead>
                                <TableHead className="w-[45%]">{t("attachment.pool.file")}</TableHead>
                                <TableHead>Flag</TableHead>
                                <TableHead className="w-[84px]" />
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {fields.map((field, i) => (
                                <TableRow key={field.id} data-state={selected.has(field.id) ? "selected" : undefined}>
                                    <TableCell className="pr-0">
                                        <Checkbox checked={selected.has(field.id)} onCheckedChange={(v) => toggle(field.id, v === true)} />
                                    </TableCell>
                                    <TableCell className="px-1 text-center text-xs text-muted-foreground">{i + 1}</TableCell>
                                    <TableCell className="max-w-0">
                                        {entries[i]?.file_name ? (
                                            // 导入的条目：显示原始文件名，文件ID放在下面
                                            <div className="flex flex-col min-w-0">
                                                <span className="truncate text-sm font-medium" title={entries[i].file_name}>{entries[i].file_name}</span>
                                                <span className="truncate font-mono text-[11px] text-muted-foreground" title={entries[i].file_id}>{entries[i].file_id}</span>
                                            </div>
                                        ) : (
                                            // 手动添加或记录原文件名之前导入的条目：可编辑文件ID
                                            <div className="flex flex-col gap-1 min-w-0">
                                                <Input {...form.register(`${name}.${i}.file_id`)} className="font-mono text-xs"
                                                    placeholder={t("attachment.pool.file_id")} />
                                                {entries[i]?.file_id && (
                                                    <span className="truncate text-[11px] text-muted-foreground">{t("attachment.pool.no_file_name")}</span>
                                                )}
                                            </div>
                                        )}
                                    </TableCell>
                                    <TableCell>
                                        <Input {...form.register(`${name}.${i}.flag`)} className="font-mono text-xs" />
                                    </TableCell>
                                    <TableCell className="whitespace-nowrap">
                                        <Button type="button" size="icon" variant="ghost" disabled={!entries[i]?.file_id}
                                            title={t("attachment.pool.download")} onClick={() => downloadOne(i)}>
                                            <Download />
                                        </Button>
                                        <Button type="button" size="icon" variant="ghost" onClick={() => {
                                            remove(i);
                                            toggle(field.id, false);
                                        }}>
                                            <Trash2 />
                                        </Button>
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </div>
            )}

            <Dialog open={assignments !== null} onOpenChange={(open) => { if (!open) setAssignments(null); }}>
                <DialogContent className="sm:max-w-[900px] select-none">
                    <DialogHeader>
                        <DialogTitle>{t("attachment.pool.assignments")}</DialogTitle>
                    </DialogHeader>
                    {assignments && assignments.length > 0 ? (
                        <div className="max-h-[60vh] overflow-auto">
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>{t("attachment.pool.game")}</TableHead>
                                        <TableHead>{t("attachment.pool.team")}</TableHead>
                                        <TableHead>#</TableHead>
                                        <TableHead>Flag</TableHead>
                                        <TableHead>{t("attachment.pool.status")}</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {assignments.map((a) => (
                                        <TableRow key={`${a.game_id}-${a.team_id}`}>
                                            <TableCell>{a.game_name}</TableCell>
                                            <TableCell>{a.team_name}</TableCell>
                                            <TableCell>
                                                {a.entry_index >= 0
                                                    ? a.entry_index + 1
                                                    : <Badge variant="destructive">{t("attachment.pool.entry_removed")}</Badge>}
                                            </TableCell>
                                            <TableCell className="font-mono text-xs">{a.flag}</TableCell>
                                            <TableCell>
                                                {a.solved ? <Badge>{t("attachment.pool.solved")}</Badge> : <Badge variant="secondary">{t("attachment.pool.unsolved")}</Badge>}
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </div>
                    ) : (
                        <span className="text-sm text-muted-foreground">{t("attachment.pool.no_assignments")}</span>
                    )}
                </DialogContent>
            </Dialog>
        </div>
    );
}

/**
 * 保存题目。如果后端因「已分配的附件池条目被删除或修改」返回 409，弹窗确认后带 confirm_reassign=true 重试。
 */
export function usePoolAwareChallengeUpdate() {
    const { t } = useTranslation("challenge_edit");
    const [dialogOption, setDialogOption] = useState<DialogOption>({ isOpen: false, message: "" });

    const update = (challengeId: number, data: AdminChallengeConfig, onSuccess: () => void) => {
        api.admin.updateChallenge(challengeId, data, undefined, createSkipGlobalErrorConfig()).then(onSuccess).catch((error: any) => {
            const response = error?.response;
            const message = response?.data?.message ?? t("attachment.pool.save_failed");
            if (response?.status === 409 && response?.data?.affected_teams !== undefined) {
                setDialogOption({
                    isOpen: true,
                    title: t("attachment.pool.reassign"),
                    message,
                    onConfirm: () => {
                        api.admin.updateChallenge(challengeId, data, { confirm_reassign: true }).then(onSuccess);
                    },
                });
                return;
            }
            toast.error(message);
        });
    };

    const dialog = <ConfirmDialog settings={dialogOption} setSettings={setDialogOption} />;

    return { update, dialog };
}

export const POOL_DEFAULT_ATTACHMENT = {
    attach_hash: null,
    attach_name: "attachment.zip",
    attach_type: "ATTACHMENTPOOR" as const,
    attach_url: "",
    download_hash: "",
    generate_script: "",
    pool: [] as { file_id: string; flag: string; file_name?: string }[],
};

const POOL_FLAG_TYPE = "FlagTypeAttachmentPool";
const POOL_ATTACH_TYPE = "ATTACHMENTPOOR";

type PoolFormAttachment = { attach_type: string; pool?: { file_id: string; flag: string }[] };

/** 附件池附件在附件列表里的位置，没有返回 -1 */
export function poolAttachmentIndex(attachments: PoolFormAttachment[] | undefined): number {
    return (attachments ?? []).findIndex((a) => a.attach_type === POOL_ATTACH_TYPE);
}

/**
 * flag 类型切换时联动附件池：选中动态Flag（附件池）=> 没有附件池时添加一个（保留普通附件）；离开 => 移除附件池。
 * 附件池的 flag 来自附件池，文字匹配和脚本匹配（ctx.pool_flag）都可以用，不改评测方式。
 */
export function onFlagTypeChange(form: any, value: string) {
    const attachments: PoolFormAttachment[] = form.getValues("attachments") ?? [];
    const pools = attachments.filter((a) => a.attach_type === POOL_ATTACH_TYPE);
    if (value === POOL_FLAG_TYPE) {
        if (pools.length === 0) {
            form.setValue("attachments", [...attachments, { ...POOL_DEFAULT_ATTACHMENT, pool: [] }]);
        }
    } else if (pools.length > 0) {
        form.setValue("attachments", attachments.filter((a) => a.attach_type !== POOL_ATTACH_TYPE));
    }
}

/**
 * Flag 类型下拉的切换逻辑：从附件池切走且附件池里已有条目时先弹窗确认，避免误点丢掉已上传的文件。
 */
export function useFlagTypeSwitch(form: any) {
    const { t } = useTranslation("challenge_edit");
    const [dialogOption, setDialogOption] = useState<DialogOption>({ isOpen: false, message: "" });

    const change = (value: string, onChange: (value: string) => void) => {
        const apply = () => {
            onChange(value);
            onFlagTypeChange(form, value);
        };
        const attachments: PoolFormAttachment[] = form.getValues("attachments") ?? [];
        const pool = attachments[poolAttachmentIndex(attachments)];
        if (form.getValues("flag_type") === POOL_FLAG_TYPE && value !== POOL_FLAG_TYPE && (pool?.pool?.length ?? 0) > 0) {
            setDialogOption({
                isOpen: true,
                title: t("attachment.pool.leave_title"),
                message: t("attachment.pool.leave_confirm", { count: pool!.pool!.length }),
                onConfirm: apply,
            });
            return;
        }
        apply();
    };

    const dialog = <ConfirmDialog settings={dialogOption} setSettings={setDialogOption} />;
    return { change, dialog };
}

/**
 * Flag 类型为动态Flag（附件池）时显示在判题区的附件池配置：选手看到的附件名和附件池条目。
 * 数据仍保存在 attachments 里的附件池附件中。
 */
export function PoolFlagSection({ control, form, challengeId }: { control: any; form: any; challengeId?: number }) {
    const { t } = useTranslation("challenge_edit");
    const attachments: PoolFormAttachment[] = useWatch({ control, name: "attachments" }) ?? [];
    const index = poolAttachmentIndex(attachments);
    if (index < 0) return null;

    return (
        <div className="flex flex-col gap-4 rounded-xl border border-border/50 p-4">
            <div className="flex flex-col gap-1">
                <span className="font-semibold">{t("attachment.pool.section_title")}</span>
                <span className="text-[13px] text-muted-foreground">{t("attachment.pool.section_description")}</span>
            </div>
            <FormField
                control={control}
                name={`attachments.${index}.attach_name`}
                render={({ field }) => (
                    <FormItem>
                        <div className="flex items-center h-[20px]">
                            <FormLabel>{t("attachment.pool.attach_name")}</FormLabel>
                            <div className="flex-1" />
                            <FormMessage className="text-[14px]" />
                        </div>
                        <FormControl>
                            <Input {...field} value={field.value ?? ""} />
                        </FormControl>
                    </FormItem>
                )}
            />
            <AttachmentPoolEditor control={control} form={form} index={index} challengeId={challengeId} />
        </div>
    );
}

/** zod superRefine：与后端 attachmentpool.Validate 保持一致 */
export function refinePoolForm(
    values: { flag_type: string; attachments: PoolFormAttachment[] },
    ctx: { addIssue: (issue: any) => void },
    t: (key: string) => string,
) {
    const isPoolFlag = values.flag_type === POOL_FLAG_TYPE;
    const poolIndexes = values.attachments
        .map((a, i) => (a.attach_type === POOL_ATTACH_TYPE ? i : -1))
        .filter((i) => i >= 0);

    if (isPoolFlag && poolIndexes.length === 0) {
        ctx.addIssue({ code: "custom", path: ["flag_type"], message: t("attachment.pool.error.need_pool") });
    }
    poolIndexes.forEach((i) => {
        if (!isPoolFlag) {
            ctx.addIssue({ code: "custom", path: ["flag_type"], message: t("attachment.pool.error.need_flag_type") });
        }
        if (poolIndexes.length !== 1) {
            ctx.addIssue({ code: "custom", path: ["flag_type"], message: t("attachment.pool.error.only_one") });
        }
        if (!values.attachments[i].pool || values.attachments[i].pool!.length === 0) {
            ctx.addIssue({ code: "custom", path: ["attachments", i, "pool"], message: t("attachment.pool.error.empty") });
        }
    });
}

/** 比赛「基本设置」页：Flag 类型和附件池属于题库题目，表单里也按题库题目的格式保存附件列表 */
export function libraryFlagFormSchema(t: (key: string) => string) {
    return {
        flag_type: z.enum(["FlagTypeDynamic", "FlagTypeStatic", "FlagTypeAttachmentPool"]),
        attachments: z.array(
            z.object({
                attach_hash: z.string().nullable(),
                attach_name: z.string().min(2, { message: t("attachment.error.name") }),
                attach_type: z.enum(["STATICFILE", "DYNAMICFILE", "REMOTEFILE", "ATTACHMENTPOOR"]),
                attach_url: z.string().nullable(),
                download_hash: z.string().nullable(),
                generate_script: z.string().nullable(),
                pool: z.array(z.object({
                    file_id: z.string().min(1, { message: t("attachment.pool.error.file_id") }),
                    flag: z.string().trim().min(1, { message: t("attachment.pool.error.flag") }),
                    file_name: z.string().optional(),
                })).optional(),
            })
        ),
    };
}

/** 题库题目的附件转换成表单值（和题目编辑页一致） */
export function toAttachmentFormValues(attachments: AttachmentConfig[] | undefined) {
    return (attachments ?? []).map((e) => ({
        attach_hash: e.attach_hash || "",
        attach_name: e.attach_name || "",
        attach_type: e.attach_type || "",
        download_hash: "",
        attach_url: e.attach_url || "",
        generate_script: e.generate_script || "",
        pool: e.pool ?? [],
    }));
}

/**
 * 把表单里的 Flag 类型和附件池写回题库题目：以最新的题库数据为准，只替换 Flag 类型和附件池附件，
 * 普通附件保留题库里的（可能刚在「题目设置」页改过）。
 * 原来是附件池题目、题库的 flag 模板为空时，用比赛里填的 flag 模板，避免切回动态/静态 Flag 时校验不通过。
 */
export function mergeLibraryFlagConfig(
    latest: AdminChallengeConfig,
    values: { flag_type: string; attachments: PoolFormAttachment[]; judge_config?: { flag_template?: string } },
): AdminChallengeConfig {
    const others = (latest.attachments ?? []).filter((a) => a.attach_type !== POOL_ATTACH_TYPE);
    const pool = values.flag_type === POOL_FLAG_TYPE ? values.attachments.filter((a) => a.attach_type === POOL_ATTACH_TYPE) : [];
    return {
        ...latest,
        flag_type: values.flag_type as AdminChallengeConfig["flag_type"],
        attachments: [...others, ...pool] as AttachmentConfig[],
        judge_config: {
            ...latest.judge_config,
            flag_template: latest.judge_config?.flag_template || values.judge_config?.flag_template || "",
        },
    };
}
