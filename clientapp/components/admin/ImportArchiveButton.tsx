import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "react-toastify/unstyled";
import { FileUp } from "lucide-react";

import { Button } from "components/ui/button";
import { api } from "utils/ApiHelper";

/** 导出地址：后端直接返回 zip，用浏览器下载（登录态在 cookie 里） */
export const exportGameURL = (gameId: number) => `/api/admin/game/${gameId}/export`;
export const exportChallengesURL = (ids: number[]) => `/api/admin/challenge/export?ids=${ids.join(",")}`;

export function downloadExport(url: string) {
    window.open(url, "_blank");
}

/**
 * 导入按钮：上传导出的 zip，题目一律新建到题库，比赛新建并默认隐藏。
 */
export function ImportArchiveButton({ onImported }: { onImported?: () => void }) {
    const { t } = useTranslation("challenge_manage");
    const input = useRef<HTMLInputElement>(null);
    const [importing, setImporting] = useState(false);

    const doImport = (file: File | undefined) => {
        if (!file) return;
        const data = new FormData();
        data.append("file", file);
        setImporting(true);
        api.admin.importArchive(data).then((res) => {
            const result = res.data.data;
            toast.success(result.game_name
                ? t("import_export.import_game_success", { name: result.game_name, count: result.game_challenge_count ?? result.challenge_count, notices: result.notice_count ?? 0 })
                : t("import_export.import_challenges_success", { count: result.challenge_count }));
            onImported?.();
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
        </>
    );
}
