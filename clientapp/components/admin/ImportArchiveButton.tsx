import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { FileUp } from "lucide-react";

import { Button } from "components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "components/ui/dialog";
import { api } from "utils/ApiHelper";

/** 导出地址：后端直接返回 zip，用浏览器下载（登录态在 cookie 里） */
export const exportGameURL = (gameId: number) => `/api/admin/game/${gameId}/export`;
export const exportChallengesURL = (ids: number[]) => `/api/admin/challenge/export?ids=${ids.join(",")}`;

export function downloadExport(url: string) {
    window.open(url, "_blank");
}

type ImportResult = Awaited<ReturnType<typeof api.admin.importArchive>>["data"]["data"];

type ImportOutcome = { ok: true; result: ImportResult } | { ok: false; message: string };

/**
 * 导入按钮：上传结构化的题目包或比赛包。题目按标识和题库比较，内容相同时复用，标识相同但内容不同时加后缀新建；
 * 比赛新建并默认隐藏。完成后弹窗显示新建、跳过、改名的数量，失败时显示出错的文件和字段。
 */
export function ImportArchiveButton({ onImported }: { onImported?: () => void }) {
    const { t } = useTranslation("challenge_manage");
    const input = useRef<HTMLInputElement>(null);
    const [importing, setImporting] = useState(false);
    const [outcome, setOutcome] = useState<ImportOutcome | null>(null);

    const doImport = (file: File | undefined) => {
        if (!file) return;
        const data = new FormData();
        data.append("file", file);
        setImporting(true);
        // 错误在弹窗里显示完整信息，不走全局的错误提示
        api.admin.importArchive(data, { _skipGlobalErrorHandler: true } as object).then((res) => {
            setOutcome({ ok: true, result: res.data.data });
            onImported?.();
        }).catch((error) => {
            setOutcome({ ok: false, message: error?.response?.data?.message || error?.message || t("import_export.failed") });
        }).finally(() => {
            setImporting(false);
            if (input.current) input.current.value = "";
        });
    };

    return (
        <>
            <input ref={input} type="file" accept=".zip" className="hidden" onChange={(e) => doImport(e.target.files?.[0])} />
            <Button variant="outline" disabled={importing} onClick={() => input.current?.click()}>
                <FileUp className="h-4 w-4" />
                {importing ? t("import_export.importing") : t("import_export.import")}
            </Button>
            <Dialog open={outcome !== null} onOpenChange={(open) => { if (!open) setOutcome(null); }}>
                <DialogContent className="sm:max-w-[560px]">
                    {outcome?.ok === true && <ImportSummary result={outcome.result} />}
                    {outcome?.ok === false && (
                        <DialogHeader>
                            <DialogTitle>{t("import_export.failed")}</DialogTitle>
                            <DialogDescription className="whitespace-pre-wrap break-all font-mono text-[13px] text-destructive">
                                {outcome.message}
                            </DialogDescription>
                        </DialogHeader>
                    )}
                    <DialogFooter>
                        <Button onClick={() => setOutcome(null)}>{t("import_export.close")}</Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </>
    );
}

function ImportSummary({ result }: { result: ImportResult }) {
    const { t } = useTranslation("challenge_manage");
    const renamed = result.renamed ?? [];
    return (
        <>
            <DialogHeader>
                <DialogTitle>{t("import_export.done")}</DialogTitle>
                <DialogDescription>
                    {result.game_name
                        ? t("import_export.game_summary", { name: result.game_name, count: result.game_challenge_count ?? 0, notices: result.notice_count ?? 0 })
                        : t("import_export.challenges_summary", { count: result.challenge_count })}
                </DialogDescription>
            </DialogHeader>
            <div className="grid grid-cols-3 gap-3 text-center">
                {([["created", result.created], ["skipped", result.skipped], ["renamed", renamed.length]] as const).map(([key, value]) => (
                    <div key={key} className="rounded-md border px-3 py-2">
                        <div className="text-2xl font-semibold">{value}</div>
                        <div className="text-[13px] text-foreground/60">{t(`import_export.${key}`)}</div>
                    </div>
                ))}
            </div>
            {renamed.length > 0 && (
                <div className="space-y-1">
                    <div className="text-[13px] text-foreground/60">{t("import_export.renamed_list")}</div>
                    <div className="max-h-48 overflow-y-auto rounded-md border px-3 py-2 font-mono text-[13px]">
                        {renamed.map((r) => (
                            <div key={r.to}>{r.from} → {r.to}</div>
                        ))}
                    </div>
                </div>
            )}
        </>
    );
}
