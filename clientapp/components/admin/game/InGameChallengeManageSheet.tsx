import { Button } from "components/ui/button"
import {
    Sheet,
    SheetContent,
    SheetDescription,
    SheetHeader,
    SheetTitle,
    SheetTrigger,
} from "components/ui/sheet"
import { MacScrollbar } from "mac-scrollbar"
import { ReactNode, useEffect, useMemo, useState } from "react"
import { JudgeConfigForm } from "./JudgeConfigForm"
import { useTheme } from "next-themes"
import { useForm } from "react-hook-form"
import { Form } from 'components/ui/form';
import { GameChallengeSchema } from "./EditGameSchema"

import { zodResolver } from '@hookform/resolvers/zod';
import * as z from 'zod';
import { AdminChallengeConfig, AdminDetailGameChallenge } from "utils/A1API"
import { api } from "utils/ApiHelper"
import { Save } from "lucide-react"
import { toast } from 'react-toastify/unstyled';
import LoadingModule from "components/modules/LoadingModule"
import ChallengeSettingsSidebar from "./ChallengeSettingsSidebar"
import { ContainerManageView } from "./ContainerManageView"
import { GameEventModule } from "./GameEventModule"
import ChallengeTools from "./ChallengeTools"
import { InlineChallengeEditFormWrapper } from "./InlineChallengeEditForm"
import { useTranslation } from "react-i18next"
import { mutate as mutateSWR } from "swr"
import {
    libraryFlagFormSchema,
    mergeLibraryFlagConfig,
    refinePoolForm,
    toAttachmentFormValues,
    usePoolAwareChallengeUpdate,
} from "components/admin/AttachmentPoolEditor"

export default function InGameChallengeManageSheet(
    {
        children,
        gameID,
        challengeID,
    }: {
        children: ReactNode,
        gameID: number,
        challengeID: number,
    }
) {

    // 初始化的时候加载 game_edit 的 i18n，防止切换到容器管理和事件管理的时候页面会有感刷新
    useTranslation("game_edit")

    const { t } = useTranslation("challenge_manage")
    const { t: tEdit } = useTranslation("challenge_edit")
    const { theme } = useTheme()
    const [isOpen, setIsOpen] = useState(false)
    const [isDataLoaded, setIsDataLoaded] = useState(false)
    const [curChoicedModule, setCurChoicedModule] = useState("challenge_settings")
    const [challengeDetail, setChallengeDetail] = useState<AdminDetailGameChallenge | undefined>(undefined)
    // 题库题目：Flag 类型和附件池属于题库题目，在「基本设置」页修改后写回题库
    const [libraryChallenge, setLibraryChallenge] = useState<AdminChallengeConfig | undefined>(undefined)
    const { update: updateLibraryChallenge, dialog: poolConfirmDialog } = usePoolAwareChallengeUpdate()

    const schema = useMemo(() => GameChallengeSchema
        .extend(libraryFlagFormSchema(tEdit))
        .superRefine((values, ctx) => refinePoolForm(values, ctx, tEdit)), [tEdit])
    type FormValues = z.infer<typeof schema>

    const form = useForm<FormValues>({
        resolver: zodResolver(schema),
        defaultValues: {}
    })

    useEffect(() => {
        if (challengeDetail && libraryChallenge) {
            form.reset({
                ...challengeDetail,
                flag_type: libraryChallenge.flag_type,
                attachments: toAttachmentFormValues(libraryChallenge.attachments),
            } as any)
            setIsDataLoaded(true)
        }
    }, [challengeDetail])

    // 每次打开都重新拉取，面板外的操作（上下线等）或其他管理员的修改不会被旧数据覆盖
    const loadChallengeDetail = () => Promise.all([
        api.admin.getGameChallenge(gameID, challengeID),
        api.admin.getChallengeInfo(challengeID),
    ]).then(([gameRes, libraryRes]) => {
        setLibraryChallenge(libraryRes.data.data)
        // 「题目设置」页用同一份缓存，写回题库后切过去能看到最新的 Flag 类型和附件池
        mutateSWR(`/api/admin/challenge/${challengeID}`, libraryRes.data.data, false)
        setChallengeDetail(gameRes.data.data)
    })

    useEffect(() => {
        if (isOpen) loadChallengeDetail()
    }, [isOpen])

    const handleSubmit = (values: FormValues) => {
        // 只提交改动过的字段，并带上读取时的 updated_at，后端据此拒绝覆盖别人的修改
        const dirty = form.formState.dirtyFields as Record<string, unknown>
        const libraryDirty = "flag_type" in dirty || "attachments" in dirty

        const saveGameChallenge = () => {
            const payload: Record<string, unknown> = { updated_at: challengeDetail?.updated_at }
            for (const key of Object.keys(dirty)) {
                if (key === "flag_type" || key === "attachments") continue
                payload[key] = (values as Record<string, unknown>)[key]
            }
            api.admin.updateGameChallenge(gameID, challengeID, payload as AdminDetailGameChallenge).then(() => {
                toast.success(t("update_success"))
                loadChallengeDetail()
            })
        }

        if (!libraryDirty) {
            saveGameChallenge()
            return
        }
        // 先写回题库（比赛内的评测配置按题库的 Flag 类型校验），以最新的题库数据为准合并
        api.admin.getChallengeInfo(challengeID).then((res) => {
            updateLibraryChallenge(challengeID, mergeLibraryFlagConfig(res.data.data, values), saveGameChallenge)
        })
    }

    return (
        <Sheet
            modal={false}
            open={isOpen}
            onOpenChange={setIsOpen}
        >
            {poolConfirmDialog}
            <SheetTrigger asChild>
                {children}
            </SheetTrigger>
            <SheetContent
                onInteractOutside={(e) => e.preventDefault()}
                className="backdrop-blur-md bg-background/40 !w-[70%] !max-w-none"
                hideClose
            >
                <div className="flex overflow-hidden h-full">
                    <ChallengeSettingsSidebar
                        curChoicedModule={curChoicedModule}
                        setCurChoicedModule={setCurChoicedModule}
                        setSheetOpen={setIsOpen}
                    />
                    <MacScrollbar className="flex-1 h-full overflow-y-auto"
                        skin={theme == "light" ? "light" : "dark"}
                    >
                        <div className="px-10 py-10">

                            {curChoicedModule == "challenge_settings" && challengeDetail?.challenge_id ? (
                                <div>
                                    <SheetHeader className="p-0 mb-5">
                                        <SheetTitle>
                                            <div className="flex w-full items-center h-[38px]">
                                                <span className="font-bold text-2xl">{t("setting")}</span>
                                            </div>
                                        </SheetTitle>
                                        <SheetDescription>
                                            {t("setting_description")}
                                        </SheetDescription>
                                    </SheetHeader>
                                    <InlineChallengeEditFormWrapper
                                        challenge_id={challengeDetail?.challenge_id}
                                    />
                                </div>
                            ) : <></>}

                            {curChoicedModule == "game_settings" ? (
                                <>
                                    <SheetHeader className="p-0 mb-5">
                                        <SheetTitle>
                                            <div className="flex w-full items-center  h-[38px]">
                                                <span className="font-bold text-2xl">{t("base")}</span>
                                            </div>
                                        </SheetTitle>
                                        <SheetDescription>
                                            {t("judge_and_hint_description")}
                                        </SheetDescription>
                                    </SheetHeader>
                                    {isDataLoaded ? (
                                        <Form {...form}>

                                            <div className="flex flex-col gap-4">
                                                <JudgeConfigForm
                                                    control={form.control}
                                                    form={form}
                                                    gameId={gameID}
                                                />
                                            </div>
                                        </Form>
                                    ) : (
                                        <div className="flex w-full h-[400px] items-center justify-center">
                                            <LoadingModule />
                                        </div>
                                    )}
                                    <div className="flex gap-4 items-center">
                                        <Button className="mt-5"
                                            variant="outline"
                                            onClick={form.handleSubmit(handleSubmit)}
                                        >
                                            <Save />
                                            {t("save")}
                                        </Button>
                                    </div>
                                </>
                            ) : <></>}

                            {curChoicedModule == "containers" ? (
                                <div>
                                    <div className="flex w-full items-center  h-[38px]">
                                        <span className="font-bold text-2xl">{t("container")}</span>
                                    </div>
                                    <ContainerManageView
                                        gameId={gameID}
                                        challengeID={challengeID}
                                    />
                                </div>
                            ) : <></>}

                            {curChoicedModule == "submissions" ? (
                                <GameEventModule
                                    GgameID={gameID}
                                    GchallengeID={challengeID}
                                />
                            ) : <></>}

                            {curChoicedModule == "tools" ? (
                                <div>
                                    <div className="flex w-full items-center  h-[38px]">
                                        <span className="font-bold text-2xl">{t("challenge_tool")}</span>
                                    </div>
                                    <ChallengeTools
                                        gameID={gameID}
                                        challengeID={challengeID}
                                    />
                                </div>
                            ) : <></>}
                        </div>
                    </MacScrollbar>
                </div>
            </SheetContent>
        </Sheet >
    )
}