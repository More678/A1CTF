import useSWR from "swr";
import { useState } from "react";
import { useWatch } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "react-toastify/unstyled";
import { CloudDownload, CloudUpload } from "lucide-react";

import { Button } from "components/ui/button";
import { ConfirmDialog, DialogOption } from "components/dialogs/ConfirmDialog";
import { AdminChallengeConfig } from "utils/A1API";
import { api } from "utils/ApiHelper";
import { cn } from "lib/utils";

const SYNC_FIELDS = ["judge_type", "judge_script", "flag_template", "leet"] as const;
type SyncField = typeof SYNC_FIELDS[number];

const normalize = (field: SyncField, value: unknown): string => {
    // leet 不填视为开启
    if (field === "leet") return value === false ? "off" : "on";
    const text = (value as string | null | undefined) ?? "";
    // 文字匹配时脚本内容不参与比较
    return field === "judge_script" ? text.trim() : text;
};

/**
 * 比赛设置页：对比本场比赛的评测配置和题库题目的评测配置，
 * 提供「从题库复制」（写入表单，保存后生效）和「覆盖题库配置」（把表单里的配置写回题库）。
 */
export function LibrarySyncBar({ form, challengeId }: { form: any; challengeId: number }) {
    const { t } = useTranslation("challenge_manage");
    // 与题库编辑页、比赛内题目设置页共用同一个缓存 key，任何一边保存后都会刷新
    const { data: library, mutate } = useSWR<AdminChallengeConfig>(
        `/api/admin/challenge/${challengeId}`,
        () => api.admin.getChallengeInfo(challengeId).then((res) => res.data.data),
    );
    const current = useWatch({ control: form.control, name: "judge_config" }) ?? {};
    const [dialogOption, setDialogOption] = useState<DialogOption>({ isOpen: false, message: "" });

    if (!library) return null;

    const libraryConfig = (library.judge_config ?? {}) as unknown as Record<string, unknown>;
    const isScript = current.judge_type === "SCRIPT" || libraryConfig.judge_type === "SCRIPT";
    const diffFields = SYNC_FIELDS.filter((field) => {
        if (field === "judge_script" && !isScript) return false;
        return normalize(field, current[field]) !== normalize(field, libraryConfig[field]);
    });

    const copyFromLibrary = () => {
        for (const field of SYNC_FIELDS) {
            const value = libraryConfig[field];
            const next = field === "leet" ? value !== false : field === "judge_type" ? value : (value ?? "");
            form.setValue(`judge_config.${field}`, next, { shouldDirty: true, shouldValidate: true });
        }
        toast.success(t("library_sync.copy_success"));
    };

    const pushToLibrary = () => {
        setDialogOption({
            isOpen: true,
            title: t("library_sync.push_title"),
            message: t("library_sync.push_confirm"),
            onConfirm: () => {
                // 重新读取题库题目，只替换评测配置，其他字段保持原样
                api.admin.getChallengeInfo(challengeId).then((res) => {
                    const fresh = res.data.data;
                    const judgeConfig = form.getValues("judge_config");
                    return api.admin.updateChallenge(challengeId, {
                        ...fresh,
                        judge_config: {
                            ...fresh.judge_config,
                            judge_type: judgeConfig.judge_type,
                            judge_script: judgeConfig.judge_script,
                            flag_template: judgeConfig.flag_template,
                            leet: judgeConfig.leet !== false,
                        },
                    });
                }).then(() => {
                    toast.success(t("library_sync.push_success"));
                    mutate();
                });
            },
        });
    };

    return (
        <div className="flex flex-col gap-2 rounded-xl border border-border/50 p-4 select-none">
            <div className="flex items-center gap-3 flex-wrap">
                <span className="font-semibold">{t("library_sync.title")}</span>
                <span
                    className={cn(
                        "rounded-full px-3 py-0.5 text-[12px] font-bold",
                        diffFields.length === 0 ? "bg-green-500/15 text-green-600" : "bg-yellow-500/15 text-yellow-600",
                    )}
                    data-testid="library-sync-status"
                >
                    {diffFields.length === 0
                        ? t("library_sync.same")
                        : t("library_sync.diff", {
                            fields: diffFields.map((field) => t(`library_sync.fields.${field}`)).join(t("library_sync.separator")),
                        })}
                </span>
                <div className="flex-1" />
                <Button type="button" variant="outline" size="sm" disabled={diffFields.length === 0} onClick={copyFromLibrary}>
                    <CloudDownload />
                    {t("library_sync.copy_from_library")}
                </Button>
                <Button type="button" variant="outline" size="sm" disabled={diffFields.length === 0} onClick={pushToLibrary}>
                    <CloudUpload />
                    {t("library_sync.push_to_library")}
                </Button>
            </div>
            <span className="text-[13px] text-muted-foreground">{t("library_sync.description")}</span>
            <ConfirmDialog settings={dialogOption} setSettings={setDialogOption} />
        </div>
    );
}
