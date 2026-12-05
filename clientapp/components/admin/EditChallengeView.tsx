import {
    Form,
    FormControl,
    FormDescription,
    FormField,
    FormItem,
    FormLabel,
    FormMessage,
} from "components/ui/form"

import { useFieldArray, useFormState, useWatch } from "react-hook-form";

import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from "components/ui/select"

import { Input } from "../ui/input";
import { z } from "zod"
import { useForm } from "react-hook-form"
import { zodResolver } from "@hookform/resolvers/zod"
import { Button } from "../ui/button";

import { Bitcoin, CircleArrowLeft, Cloud, FileCode, Github, PlusCircle, Save, ScanBarcode, ShieldCheck, Trash2, Upload } from "lucide-react"

import { JudgeScriptEditor, useScriptFlagConfig } from 'components/admin/judge/JudgeScriptEditor';

import { Binary, Bot, Bug, FileSearch, GlobeLock, HardDrive, MessageSquareLock, Radar, Smartphone, SquareCode } from "lucide-react"
import { MacScrollbar } from "mac-scrollbar";
import { AdminChallengeConfig } from "utils/A1API";
import { api } from "utils/ApiHelper";
import { envToString, stringToEnv } from "utils/containerEnv";
import { toast } from 'react-toastify/unstyled';
import { useNavigate } from "react-router";
import { useRef, useState } from "react";
import { UploadFileDialog } from "components/dialogs/UploadFileDialog";
import { Switch } from "components/ui/switch";
import { LeetSwitchField } from "components/admin/LeetSwitchField";
import { useTheme } from "next-themes";
import LazyThemedEditor from "components/modules/LazyThemedEditor";
import { PoolFlagSection, refinePoolForm, useFlagTypeSwitch, usePoolAwareChallengeUpdate } from "components/admin/AttachmentPoolEditor";
import { DisabledHint } from 'components/admin/DisabledHint';
import { generateSlug, SLUG_MAX_LENGTH, SLUG_PATTERN } from "utils/slug";
import { useTranslation, Trans } from "react-i18next";

interface ContainerFormProps {
    control: any;
    index: number;
    removeContainer: (index: number) => void;
}

interface AttachmentFormProps {
    control: any;
    index: number;
    form: any;
    removeAttachment: (index: number) => void;
    onFormSubmit: () => Promise<void>;
}

function ContainerForm({ control, index, removeContainer }: ContainerFormProps) {
    const {
        fields: portFields,
        append: appendPort,
        remove: removePort,
    } = useFieldArray({
        control,
        name: `container_config.${index}.expose_ports`,
    });

    const {
        fields: commands,
        append: appendCommand,
        remove: removeCommand,
    } = useFieldArray({
        control,
        name: `container_config.${index}.command`,
    });

    const { t } = useTranslation("challenge_edit")

    return (
        <div className="border p-6 mb-4 rounded-lg hover:shadow-lg transition-shadow duration-300 gap-4 flex flex-col">
            <div className="flex justify-between items-center mb-2">
                <span className="font-md font-semibold">{t("container.label")} [{index + 1}]</span>
                <Button variant="destructive" type="button" onClick={() => removeContainer(index)}>
                    {t("container.delete")}
                </Button>
            </div>
            <div className="grid grid-cols-2 gap-4">
                <FormField
                    control={control}
                    name={`container_config.${index}.name`}
                    render={({ field }) => (
                        <FormItem>
                            <div className="flex items-center h-[20px]">
                                <FormLabel>{t("container.name")}</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <FormControl>
                                <Input {...field} value={field.value ?? ""} />
                            </FormControl>
                        </FormItem>
                    )}
                />
                <FormField
                    control={control}
                    name={`container_config.${index}.image`}
                    render={({ field }) => (
                        <FormItem>
                            <div className="flex items-center h-[20px]">
                                <FormLabel>{t("container.image")}</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <FormControl>
                                <Input {...field} value={field.value ?? ""} />
                            </FormControl>
                        </FormItem>
                    )}
                />
            </div>
            <FormField
                control={control}
                name={`container_config.${index}.privileged`}
                render={({ field }) => (
                    <FormItem className="flex flex-row items-center space-y-0 justify-between rounded-xl border border-border/50 p-4 shadow-sm bg-background/30 text-red-400">
                        <div className="space-y-0.5">
                            <FormLabel>{t("container.privileged.label")}</FormLabel>
                            <FormDescription className="text-red-400">
                                {t("container.privileged.description")}
                            </FormDescription>
                        </div>
                        <FormControl>
                            <Switch
                                checked={field.value}
                                onCheckedChange={field.onChange}
                            />
                        </FormControl>
                    </FormItem>
                )}
            />
            <FormField
                control={control}
                name={`container_config.${index}.env`}
                render={({ field }) => (
                    <FormItem>
                        <div className="flex items-center h-[20px]">
                            <FormLabel>{t("container.env.label")}</FormLabel>
                            <div className="flex-1" />
                            <FormMessage className="text-[14px]" />
                        </div>
                        <FormControl>
                            <Input {...field} value={field.value ?? ""} />
                        </FormControl>
                        <FormDescription>
                            <Trans
                                ns='challenge_edit'
                                i18nKey="container.env.description"
                                components={{ a: <a className="hover:underline hover:cursor-pointer underline-offset-2 text-red-400" /> }}
                            />
                        </FormDescription>
                    </FormItem>
                )}
            />
            <div className="flex flex-col gap-2">
                <div className="flex items-center h-[20px] mb-4">
                    <FormLabel>{t("container.cmd.label")}</FormLabel>
                    <div className="flex-1" />
                    <Button
                        variant="outline"
                        onClick={() => appendCommand("")}
                    ><PlusCircle />{t("container.cmd.add")}</Button>
                </div>
                {commands.length ? (
                    commands.map((_, commandIndex) => (
                        <FormField
                            key={commandIndex}
                            control={control}
                            name={`container_config.${index}.command.${commandIndex}`}
                            render={({ field }) => (
                                <FormItem>
                                    <FormControl>
                                        <div className="flex w-full gap-1 items-center">
                                            <Input {...field} value={field.value ?? ""} />
                                            <div className="flex-1" />
                                            <Button
                                                variant="outline" className="text-red-400"
                                                size="icon"
                                                onClick={() => {
                                                    removeCommand(commandIndex)
                                                }}
                                            ><Trash2 /></Button>
                                        </div>
                                    </FormControl>
                                    <FormMessage className="text-[14px]" />
                                </FormItem>
                            )}
                        />
                    ))
                ) : (
                    <></>
                )}
                <FormDescription>
                    {t("container.cmd.description")}
                </FormDescription>
            </div>
            {/* <span className="text-md font-semibold mt-4">资源限制</span> */}
            <div className="grid grid-cols-3 gap-4 mt-4">
                <FormField
                    control={control}
                    name={`container_config.${index}.cpu_limit`}
                    render={({ field }) => (
                        <FormItem>
                            <div className="flex items-center h-[20px]">
                                <FormLabel>{t("container.limit.cpu.label")}</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <FormControl>
                                <Input {...field} value={field.value ?? ""} />
                            </FormControl>
                            <FormDescription>
                                {t("container.limit.cpu.description")}
                            </FormDescription>
                        </FormItem>
                    )}
                />
                <FormField
                    control={control}
                    name={`container_config.${index}.memory_limit`}
                    render={({ field }) => (
                        <FormItem>
                            <div className="flex items-center h-[20px]">
                                <FormLabel>{t("container.limit.mem.label")}</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <FormControl>
                                <Input {...field} value={field.value ?? ""} />
                            </FormControl>
                            <FormDescription>
                                {t("container.limit.mem.description")}
                            </FormDescription>
                        </FormItem>
                    )}
                />
                <FormField
                    control={control}
                    name={`container_config.${index}.storage_limit`}
                    render={({ field }) => (
                        <FormItem>
                            <div className="flex items-center h-[20px]">
                                <FormLabel>{t("container.limit.store.label")}</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <FormControl>
                                <Input {...field} value={field.value ?? ""} />
                            </FormControl>
                            <FormDescription>
                                {t("container.limit.store.description")}
                            </FormDescription>
                        </FormItem>
                    )}
                />
            </div>
            <div className="mt-4">
                <div className="flex items-center mb-3">
                    <span className="text-md font-semibold">{t("container.port.label")}</span>
                    <div className="flex-1" />
                    <Button
                        type="button"
                        variant={"outline"}
                        className="[&_svg]:size-5"
                        onClick={() => appendPort({ name: "", port: 0 })}
                    >
                        <PlusCircle />
                        {t("container.port.add")}
                    </Button>
                </div>
                <span className="text-sm text-foreground/50">{t("container.port.description")}</span>
                <div className="h-4" />
                {portFields.map((port, portIndex) => (
                    <div key={port.id} className="flex gap-2 items-end mb-2">
                        <FormField
                            control={control}
                            name={`container_config.${index}.expose_ports.${portIndex}.name`}
                            render={({ field }) => (
                                <FormItem className="flex-1">
                                    <div className="flex items-center w- h-[20px]">
                                        <FormLabel>{t("container.port.name")}</FormLabel>
                                        <div className="flex-1" />
                                        <FormMessage className="text-[14px]" />
                                    </div>
                                    <FormControl>
                                        <Input {...field} value={field.value ?? ""} />
                                    </FormControl>
                                </FormItem>
                            )}
                        />
                        <FormField
                            control={control}
                            name={`container_config.${index}.expose_ports.${portIndex}.port`}
                            render={({ field }) => (
                                <FormItem className="flex-1">
                                    <div className="flex items-center w- h-[20px]">
                                        <FormLabel>{t("container.port.num")}</FormLabel>
                                        <div className="flex-1" />
                                        <FormMessage className="text-[14px]" />
                                    </div>
                                    <FormControl>
                                        <Input type="number" {...field} value={field.value ?? 0} />
                                    </FormControl>
                                </FormItem>
                            )}
                        />
                        <Button variant="destructive" type="button" onClick={() => removePort(portIndex)}>
                            {t("container.port.delete")}
                        </Button>
                    </div>
                ))}
            </div>
        </div>
    );
}

function AttachmentForm({ control, index, form, removeAttachment, onFormSubmit }: AttachmentFormProps) {

    const attachType = useWatch({
        control,
        name: `attachments.${index}.attach_type`, // Watch the specific field
    });

    const { t } = useTranslation("challenge_edit")

    return (
        <div className="border p-6 mb-4 rounded-lg hover:shadow-lg transition-shadow duration-300">
            <div className="flex justify-between items-center mb-2">
                <span className="font-md font-semibold">{t("attachment.label")} [{index + 1}]</span>
                <Button variant="destructive" type="button" onClick={() => removeAttachment(index)}>
                    {t("attachment.delete")}
                </Button>
            </div>
            <div className="grid grid-cols-2 gap-4">
                <FormField
                    control={control}
                    name={`attachments.${index}.attach_name`}
                    render={({ field }) => (
                        <FormItem>
                            <div className="flex items-center h-[20px]">
                                <FormLabel>{t("attachment.name")}</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <FormControl>
                                <Input {...field} value={field.value ?? ""} />
                            </FormControl>
                        </FormItem>
                    )}
                />
                <FormField
                    control={control}
                    name={`attachments.${index}.attach_type`}
                    render={({ field }) => (
                        <FormItem>
                            <div className="flex items-center h-[20px]">
                                <FormLabel>{t("attachment.type.label")}</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <Select onValueChange={(e) => {
                                field.onChange(e)
                            }} value={field.value}>
                                <FormControl>
                                    <SelectTrigger>
                                        <SelectValue placeholder={t("attachment.type.select")} />
                                    </SelectTrigger>
                                </FormControl>
                                <SelectContent className="w-full flex">
                                    <SelectItem value="STATICFILE">
                                        <div className="w-full flex gap-2 items-center h-[30px]">
                                            <ScanBarcode size={21} />
                                            <span className="text-[14px] font-bold">{t("attachment.type.static")}</span>
                                        </div>
                                    </SelectItem>
                                    <SelectItem value="DYNAMICFILE" disabled>
                                        <div className="w-full flex gap-2 items-center h-[30px]">
                                            <FileCode size={21} />
                                            <span className="text-[14px] font-bold">{t("attachment.type.dynamic")}</span>
                                        </div>
                                    </SelectItem>
                                    <SelectItem value="REMOTEFILE">
                                        <div className="w-full flex gap-2 items-center h-[30px]">
                                            <Cloud size={21} />
                                            <span className="text-[14px] font-bold">{t("attachment.type.remote")}</span>
                                        </div>
                                    </SelectItem>
                                </SelectContent>
                            </Select>
                            <FormDescription>
                                {t("attachment.type.select")}
                            </FormDescription>
                        </FormItem>
                    )}
                />
            </div>
            {attachType == "REMOTEFILE" && (
                <FormField
                    control={control}
                    name={`attachments.${index}.attach_url`}
                    render={({ field }) => (
                        <FormItem>
                            <div className="flex items-center h-[20px]">
                                <FormLabel>{t("attachment.url")}</FormLabel>
                                <div className="flex-1" />
                                <FormMessage className="text-[14px]" />
                            </div>
                            <FormControl>
                                <Input {...field} value={field.value ?? ""} />
                            </FormControl>
                        </FormItem>
                    )}
                />
            )}

            {attachType == "STATICFILE" && (
                <div className="grid grid-cols-8 gap-4 items-end">
                    <div className="col-span-7">
                        <FormField
                            control={control}
                            name={`attachments.${index}.attach_hash`}
                            render={({ field }) => (
                                <FormItem>
                                    <div className="flex items-center h-[20px]">
                                        <FormLabel>{t("attachment.id")}</FormLabel>
                                        <div className="flex-1" />
                                        <FormMessage className="text-[14px]" />
                                    </div>
                                    <FormControl>
                                        <Input {...field} value={field.value ?? ""} placeholder={t("attachment.placeholder")} />
                                    </FormControl>
                                </FormItem>
                            )}
                        />
                    </div>
                    <UploadFileDialog
                        maxSize={500} // 设置最大文件大小为500MB
                        onUploadSuccess={async (fileId, fileName) => {
                            // 上传成功后自动填充文件ID和文件名
                            form.setValue(`attachments.${index}.attach_hash`, fileId);
                            form.setValue(`attachments.${index}.attach_name`, fileName);
                            toast.success(t("attachment.upload.success", { name: fileName }));

                            // 自动保存表单
                            try {
                                await onFormSubmit();
                                // toast.success("题目信息已自动保存");
                            } catch (error) {
                                toast.error(t("attachment.upload.failed"));
                                const _ = error;
                            }
                        }}
                    >
                        <Button type="button" className="[&_svg]:size-4">
                            <Upload />
                            {t("attachment.upload.label")}
                        </Button>
                    </UploadFileDialog>
                </div>
            )}
        </div>
    );
}

const SECTION_ID = {
    basic: "challenge-section-basic",
    judge: "challenge-section-judge",
    container: "challenge-section-container",
    attachment: "challenge-section-attachment",
} as const;

type SectionKey = keyof typeof SECTION_ID;

/** 各分区包含的表单字段（顶层字段名），用于在目录上标出有校验错误的分区 */
const SECTION_FIELDS: Record<SectionKey, string[]> = {
    basic: ["name", "category", "description"],
    judge: ["flag_type", "judge_config"],
    container: ["container_config", "allow_wan", "allow_dns"],
    attachment: ["attachments"],
};

function sectionsWithErrors(errors: Record<string, unknown>): SectionKey[] {
    return (Object.keys(SECTION_FIELDS) as SectionKey[]).filter((key) =>
        SECTION_FIELDS[key].some((field) => errors[field] !== undefined)
    );
}

function SectionHeader({ id, title }: { id: string; title: string }) {
    return (
        <div id={id} className="scroll-mt-6 border-b border-border/50 pb-2">
            <span className="text-lg font-semibold">{title}</span>
        </div>
    );
}

/** 左侧跟随滚动的分区目录，有校验错误的分区标红点 */
function SectionNav({ form }: { form: any }) {
    const { t } = useTranslation("challenge_edit");
    const { errors } = useFormState({ control: form.control });
    const errorSections = sectionsWithErrors(errors as Record<string, unknown>);

    return (
        <aside className="hidden lg:block w-40 shrink-0">
            <nav className="sticky top-6 flex flex-col gap-1">
                <span className="px-3 pb-1 text-[12px] text-foreground/60">{t("section.nav")}</span>
                {(Object.keys(SECTION_ID) as SectionKey[]).map((key) => (
                    <button
                        key={key}
                        type="button"
                        className="flex items-center gap-2 rounded-md px-3 py-2 text-left text-[14px] hover:bg-foreground/5 cursor-pointer"
                        onClick={() => document.getElementById(SECTION_ID[key])?.scrollIntoView({ behavior: "smooth", block: "start" })}
                    >
                        <span className="flex-1">{t(`section.${key}`)}</span>
                        {errorSections.includes(key) && <span className="size-2 rounded-full bg-destructive" />}
                    </button>
                ))}
            </nav>
        </aside>
    );
}

/** 保存栏里提示哪些分区还有错误 */
function SaveBarErrors({ form }: { form: any }) {
    const { t } = useTranslation("challenge_edit");
    const { errors } = useFormState({ control: form.control });
    const errorSections = sectionsWithErrors(errors as Record<string, unknown>);
    if (errorSections.length === 0) return null;
    return (
        <span className="text-[13px] text-destructive">
            {t("section.has_errors", { sections: errorSections.map((key) => t(`section.${key}`)).join(t("section.separator")) })}
        </span>
    );
}

export function EditChallengeView({ challenge_info, isCreate = false, onSaved }: { challenge_info: AdminChallengeConfig, isCreate?: boolean, onSaved?: () => void }) {
    // 表单基于挂载时的数据，保存时带上那时的 updated_at；期间被别人修改过后端会拒绝覆盖
    const [baseUpdatedAt] = useState(challenge_info.updated_at);

    const { t } = useTranslation("challenge_edit")
    // 新建题目时标识跟随名称自动生成，手动改过后不再覆盖
    const slugTouched = useRef(false);

    const categories: { [key: string]: any } = {
        "MISC": <Radar size={21} />,
        "CRYPTO": <MessageSquareLock size={21} />,
        "PWN": <Bug size={21} />,
        "WEB": <GlobeLock size={21} />,
        "REVERSE": <Binary size={21} />,
        "FORENSICS": <FileSearch size={21} />,
        "BLOCKCHAIN": <Bitcoin size={21} />,
        "HARDWARE": <HardDrive size={21} />,
        "MOBILE": <Smartphone size={21} />,
        "PPC": <SquareCode size={21} />,
        "AI": <Bot size={21} />,
        "PENTEST": <ShieldCheck size={21} />,
        "OSINT": <Github size={21} />
    };

    const formSchema = z.object({
        name: z.string().min(2, { message: t("form.name.error") }),
        slug: z.string().max(SLUG_MAX_LENGTH, { message: t("form.slug.error") })
            .refine((v) => v === "" || SLUG_PATTERN.test(v), { message: t("form.slug.error") }),
        description: z.string(),
        create_time: z.date().optional(),
        challenge_id: z.number().optional(),
        category: z.enum(Object.keys(categories) as [string, ...string[]], {
            errorMap: () => ({ message: t("form.category.error") })
        }),
        judge_config: z.object({
            judge_type: z.enum(["DYNAMIC", "SCRIPT"], {
                errorMap: () => ({ message: t("form.judge.error") })
            }),
            judge_script: z.string().optional(),
            flag_template: z.string().optional(),
            leet: z.boolean().optional(),
        }),
        allow_wan: z.boolean(),
        allow_dns: z.boolean(),
        flag_type: z.enum(["FlagTypeDynamic", "FlagTypeStatic", "FlagTypeAttachmentPool"]),
        // 新增 container_config 部分
        container_config: z.array(
            z.object({
                name: z.string().min(1, { message: t("container.error.name") }),
                image: z.string().min(1, { message: t("container.error.image") }),
                command: z.array(z.string()).nullable(),
                env: z.string().nullable(),
                expose_ports: z.array(
                    z.object({
                        name: z.string().min(1, { message: t("container.error.port.name") }),
                        port: z.coerce.number({ invalid_type_error: t("container.error.port.num") })
                            .min(1, { message: t("container.error.port.min") })
                            .max(65535, { message: t("container.error.port.max") })
                    })
                ),
                cpu_limit: z.coerce.number({ invalid_type_error: t("container.error.cpu") }),
                memory_limit: z.coerce.number({ invalid_type_error: t("container.error.mem") }),
                storage_limit: z.coerce.number({ invalid_type_error: t("container.error.store") }),
                privileged: z.boolean().optional(),
            })
        ),
        attachments: z.array(
            z.object({
                attach_hash: z.string().nullable(),
                attach_name: z.string().min(2, { message: t("attachment.error.name") }),
                attach_type: z.enum(["STATICFILE", "DYNAMICFILE", "REMOTEFILE", "ATTACHMENTPOOR"], {
                    errorMap: () => ({ message: t("attachment.error.type") })
                }),
                attach_url: z.string().nullable(),
                download_hash: z.string().nullable(),
                generate_script: z.string().nullable(),
                pool: z.array(z.object({
                    file_id: z.string().min(1, { message: t("attachment.pool.error.file_id") }),
                    flag: z.string().trim().min(1, { message: t("attachment.pool.error.flag") }),
                    file_name: z.string().optional(),
                })).optional(),
            })
        )
    }).superRefine((values, ctx) => refinePoolForm(values, ctx, t));


    const form = useForm<z.infer<typeof formSchema>>({
        resolver: zodResolver(formSchema),
        defaultValues: {
            name: challenge_info.name,
            description: challenge_info.description,
            category: challenge_info.category,
            challenge_id: 0,
            allow_wan: challenge_info.allow_wan,
            allow_dns: challenge_info.allow_dns,
            judge_config: {
                judge_type: challenge_info.judge_config.judge_type,
                judge_script: challenge_info.judge_config.judge_script || "",
                flag_template: challenge_info.judge_config.flag_template,
                leet: challenge_info.judge_config.leet !== false,
            },
            flag_type: challenge_info.flag_type,
            slug: challenge_info.slug ?? "",
            container_config: challenge_info.container_config.map((e) => ({
                name: e.name,
                image: e.image,
                command: e.command ?? [],
                env: e.env ? envToString(e.env) : "",
                expose_ports: e.expose_ports.map((e2) => (
                    {
                        name: e2.name,
                        port: e2.port,
                    }
                )),
                cpu_limit: e.cpu_limit,
                memory_limit: e.memory_limit,
                storage_limit: e.storage_limit,
                privileged: e.privileged || false,
            })) || [],
            attachments: challenge_info.attachments?.map((e) => ({
                attach_hash: e.attach_hash || "",
                attach_name: e.attach_name || "",
                attach_type: e.attach_type || "",
                download_hash: "",
                attach_url: e.attach_url || "",
                generate_script: e.generate_script || "",
                pool: e.pool ?? []
            })) || []
        }
    })

    const {
        fields: containerFields,
        append: appendContainer,
        remove: removeContainer,
    } = useFieldArray({
        control: form.control,
        name: "container_config",
    });

    const {
        fields: attachmentsFields,
        append: appendAttachment,
        remove: removeAttachment,
    } = useFieldArray({
        control: form.control,
        name: "attachments",
    });

    const judgeType = useWatch({ control: form.control, name: "judge_config.judge_type" });
    const flagTemplate = useWatch({ control: form.control, name: "judge_config.flag_template" });
    const leet = useWatch({ control: form.control, name: "judge_config.leet" });

    const flagType = useWatch({ control: form.control, name: "flag_type" });
    // 评测脚本声明了 FLAG_TYPE / FLAG 时，Flag 类型和 Flag 由脚本决定
    const scriptFlag = useScriptFlagConfig(form);
    const { t: tScript } = useTranslation('judge_script');
    const { update: updateChallenge, dialog: poolConfirmDialog } = usePoolAwareChallengeUpdate();
    const { change: switchFlagType, dialog: flagTypeSwitchDialog } = useFlagTypeSwitch(form);

    async function onSubmit(values: z.infer<typeof formSchema>) {
        const finalData = {
            attachments: values.attachments,
            category: values.category.toUpperCase(),
            challenge_id: challenge_info.challenge_id,
            allow_wan: values.allow_wan,
            allow_dns: values.allow_dns,
            container_config: values.container_config.map((e) => ({
                name: e.name,
                image: e.image,
                command: e.command ? e.command : [],
                env: (e.env && e.env != "") ? stringToEnv(e.env || "") : [],
                expose_ports: e.expose_ports,
                cpu_limit: e.cpu_limit,
                memory_limit: e.memory_limit,
                storage_limit: e.storage_limit,
                privileged: e.privileged || false,
            })),
            create_time: challenge_info.create_time,
            description: values.description,
            judge_config: values.judge_config,
            name: values.name,
            slug: values.slug,
            flag_type: values.flag_type,
            updated_at: isCreate ? undefined : baseUpdatedAt,
        };

        if (isCreate) {
            api.admin.createChallenge(finalData as AdminChallengeConfig).then(() => {
                toast.success(t("success.create"))
            })
        } else {
            updateChallenge(challenge_info.challenge_id!, finalData as AdminChallengeConfig, () => {
                toast.success(t("success.update"));
                onSaved?.();
            })
        }
    }

    const router = useNavigate()
    const { theme } = useTheme()

    return (
        <div className="absolute w-screen h-screen bg-background items-center justify-center flex select-none overflow-x-hidden overflow-hidden">
            {poolConfirmDialog}
            {flagTypeSwitchDialog}
            <Form {...form}>
                <MacScrollbar className="h-full w-full flex flex-col items-center"
                    skin={theme == "light" ? "light" : "dark"}
                >
                    <div className="w-[90%] flex gap-10 pt-20">
                    {!isCreate && <SectionNav form={form} />}
                    <form onSubmit={form.handleSubmit(onSubmit)} className="flex-1 min-w-0 space-y-8 flex flex-col">
                        <div className="flex ml-auto">
                            <Button type="button" variant={"default"} onClick={() => {
                                router(`/admin/challenges`)
                            }}>
                                <CircleArrowLeft />
                                {t("back")}
                            </Button>
                        </div>
                        <span className="text-3xl font-bold">{isCreate ? t("title.create") : `${t("title.update")} - ${challenge_info.name}`}</span>
                        <SectionHeader id={SECTION_ID.basic} title={t("section.basic")} />
                        <div className="flex gap-10 items-center">
                            <div className="w-1/3">
                                <FormField
                                    control={form.control}
                                    name="name"
                                    render={({ field }) => (
                                        <FormItem>
                                            <div className="flex items-center h-[20px]">
                                                <FormLabel>{t("form.name.label")}</FormLabel>
                                                <div className="flex-1" />
                                                <FormMessage className="text-[14px]" />
                                            </div>
                                            <FormControl>
                                                <Input {...field} onChange={(e) => {
                                                    field.onChange(e);
                                                    if (isCreate && !slugTouched.current) {
                                                        form.setValue("slug", generateSlug(e.target.value), { shouldValidate: true });
                                                    }
                                                }} />
                                            </FormControl>
                                            <FormDescription>
                                                {t("form.name.description")}
                                            </FormDescription>
                                        </FormItem>
                                    )}
                                />
                            </div>
                            <div className="w-1/3">
                                <FormField
                                    control={form.control}
                                    name="category"
                                    render={({ field }) => (
                                        <FormItem>
                                            <div className="flex items-center h-[20px]">
                                                <FormLabel>{t("form.category.label")}</FormLabel>
                                                <div className="flex-1" />
                                                <FormMessage className="text-[14px]" />
                                            </div>
                                            <Select onValueChange={field.onChange} defaultValue={field.value}>
                                                <FormControl>
                                                    <SelectTrigger>
                                                        <SelectValue placeholder={t("form.category.description")} />
                                                    </SelectTrigger>
                                                </FormControl>
                                                <SelectContent className="w-full flex">
                                                    {Object.keys(categories).map((category) => (
                                                        <SelectItem key={category} value={category}>
                                                            <div className="w-full flex gap-2 items-center h-[30px]">
                                                                {categories[category]}
                                                                <span className="text-[14px] font-bold">{category.toUpperCase()}</span>
                                                            </div>
                                                        </SelectItem>
                                                    ))}
                                                </SelectContent>
                                            </Select>
                                            <FormDescription>
                                                {t("form.category.description")}
                                            </FormDescription>
                                        </FormItem>
                                    )}
                                />
                            </div>
                            <div className="w-1/3">
                                <FormField
                                    control={form.control}
                                    name="judge_config.judge_type"
                                    render={({ field }) => (
                                        <FormItem>
                                            <div className="flex items-center h-[20px]">
                                                <FormLabel>{t("form.judge.label")}</FormLabel>
                                                <div className="flex-1" />
                                                <FormMessage className="text-[14px]" />
                                            </div>
                                            <Select onValueChange={field.onChange} defaultValue={field.value}>
                                                <FormControl>
                                                    <SelectTrigger>
                                                        <SelectValue placeholder={t("form.judge.description")} />
                                                    </SelectTrigger>
                                                </FormControl>
                                                <SelectContent className="w-full flex">
                                                    <SelectItem value="DYNAMIC">
                                                        <div className="w-full flex gap-2 items-center h-[30px]">
                                                            <ScanBarcode size={21} />
                                                            <span className="text-[14px] font-bold">{t("form.judge.text")}</span>
                                                        </div>
                                                    </SelectItem>
                                                    <SelectItem value="SCRIPT">
                                                        <div className="w-full flex gap-2 items-center h-[30px]">
                                                            <FileCode size={21} />
                                                            <span className="text-[14px] font-bold">{t("form.judge.script.name")}</span>
                                                        </div>
                                                    </SelectItem>
                                                </SelectContent>
                                            </Select>
                                            <FormDescription>
                                                {t("form.judge.description")}
                                            </FormDescription>
                                        </FormItem>
                                    )}
                                />
                            </div>
                        </div>
                        <div className="flex gap-10 items-center">
                            <div className="w-1/3">
                                <FormField
                                    control={form.control}
                                    name="slug"
                                    render={({ field }) => (
                                        <FormItem>
                                            <div className="flex items-center h-[20px]">
                                                <FormLabel>{t("form.slug.label")}</FormLabel>
                                                <div className="flex-1" />
                                                <FormMessage className="text-[14px]" />
                                            </div>
                                            <FormControl>
                                                <Input {...field} placeholder={isCreate ? t("form.slug.placeholder") : undefined} onChange={(e) => {
                                                    slugTouched.current = true;
                                                    field.onChange(e);
                                                }} />
                                            </FormControl>
                                            <FormDescription>
                                                {t("form.slug.description")}
                                            </FormDescription>
                                        </FormItem>
                                    )}
                                />
                            </div>
                        </div>
                        <FormField
                            control={form.control}
                            name="description"
                            render={({ field }) => (
                                <FormItem>
                                    <div className="flex items-center h-[20px]">
                                        <FormLabel>{t("form.description.label")}</FormLabel>
                                        <div className="flex-1" />
                                        <FormMessage className="text-[14px]" />
                                    </div>
                                    <FormControl>
                                        <LazyThemedEditor
                                            value={field.value}
                                            onChange={field.onChange}
                                            language="markdown"
                                            className='h-[500px]'
                                        />
                                    </FormControl>
                                    <FormDescription>
                                        {t("form.description.description")}
                                    </FormDescription>
                                </FormItem>
                            )}
                        />
                        <SectionHeader id={SECTION_ID.judge} title={t("section.judge")} />
                        {(
                            <>
                                <FormField
                                    control={form.control}
                                    name="flag_type"
                                    render={({ field }) => (
                                        <FormItem>
                                            <div className="flex items-center h-[20px]">
                                                <FormLabel>{t("form.flag.label")}</FormLabel>
                                                <div className="flex-1" />
                                                <FormMessage className="text-[14px]" />
                                            </div>
                                            <DisabledHint tone={scriptFlag.flagType ? 'warning' : undefined} hint={tScript('form_lock.flag_type')}>
                                                <Select onValueChange={(e) => switchFlagType(e, field.onChange)} value={field.value} disabled={!!scriptFlag.flagType}>
                                                    <FormControl>
                                                        <SelectTrigger>
                                                            <SelectValue placeholder={t("form.flag.placeholder")} />
                                                        </SelectTrigger>
                                                    </FormControl>
                                                    <SelectContent className="w-full flex">
                                                        <SelectItem key="FlagTypeDynamic" value="FlagTypeDynamic">
                                                            <div className="w-full flex gap-2 items-center h-[30px]">
                                                                <span className="text-[14px] font-bold">{t("form.flag.dynamic")}</span>
                                                            </div>
                                                        </SelectItem>
                                                        <SelectItem key="FlagTypeStatic" value="FlagTypeStatic">
                                                            <div className="w-full flex gap-2 items-center h-[30px]">
                                                                <span className="text-[14px] font-bold">{t("form.flag.static")}</span>
                                                            </div>
                                                        </SelectItem>
                                                        <SelectItem key="FlagTypeAttachmentPool" value="FlagTypeAttachmentPool">
                                                            <div className="w-full flex gap-2 items-center h-[30px]">
                                                                <span className="text-[14px] font-bold">{t("form.flag.pool")}</span>
                                                            </div>
                                                        </SelectItem>
                                                    </SelectContent>
                                                </Select>
                                            </DisabledHint>
                                            <FormDescription>{t("form.flag.description")}</FormDescription>
                                        </FormItem>
                                    )}
                                />
                                {flagType == "FlagTypeAttachmentPool" && (
                                    <PoolFlagSection control={form.control} form={form} challengeId={isCreate ? undefined : challenge_info.challenge_id} />
                                )}
                                {/* 文字匹配显示 Flag 输入框和模板变量说明；脚本匹配时 flag 模板由脚本里的 FLAG 声明 */}
                                {flagType != "FlagTypeAttachmentPool" && judgeType !== "SCRIPT" && <FormField
                                    control={form.control}
                                    name="judge_config.flag_template"
                                    render={({ field }) => (
                                        <FormItem>
                                            <div className="flex items-center h-[20px]">
                                                <FormLabel>Flag</FormLabel>
                                                <div className="flex-1" />
                                                <FormMessage className="text-[14px]" />
                                            </div>
                                            <FormControl>
                                                <Input {...field} />
                                            </FormControl>
                                            <div className="flex flex-col text-[12px] text-foreground/60">
                                                <Trans
                                                    ns='challenge_edit'
                                                    i18nKey="form.flag.info"
                                                    components={{
                                                        span: <span />,
                                                        br: <br />
                                                    }}
                                                />
                                            </div>
                                        </FormItem>
                                    )}
                                />}
                                <LeetSwitchField control={form.control} />
                            </>
                        )}

                        {judgeType === "SCRIPT" && (
                            <FormField
                                control={form.control}
                                name="judge_config.judge_script"
                                render={({ field }) => (
                                    <FormItem>
                                        <FormControl>
                                            <JudgeScriptEditor
                                                value={field.value}
                                                onChange={field.onChange}
                                                flagTemplate={flagTemplate}
                                                leet={leet}
                                                challengeId={challenge_info?.challenge_id ?? undefined}
                                            />
                                        </FormControl>
                                    </FormItem>
                                )}
                            />
                        )}
                        {/* 动态容器列表 */}
                        <div className="mt-6 scroll-mt-6" id={SECTION_ID.container}>
                            <div className="flex items-center mb-4">
                                <span className="text-lg font-semibold">{t("container.list")}</span>
                                <div className="flex-1" />
                                <Button
                                    type="button"
                                    variant={"outline"}
                                    className="[&_svg]:size-5"
                                    onClick={() =>
                                        appendContainer({
                                            name: "",
                                            image: "",
                                            command: null,
                                            env: null,
                                            expose_ports: [],
                                            cpu_limit: 100,
                                            memory_limit: 64,
                                            storage_limit: 128
                                        })
                                    }
                                >
                                    <PlusCircle />
                                    {t("container.add")}
                                </Button>
                            </div>
                            {containerFields.length > 0 ? containerFields.map((container, index) => (
                                <ContainerForm
                                    key={container.id}
                                    control={form.control}
                                    index={index}
                                    removeContainer={removeContainer}
                                />
                            )) : (
                                <span className="text-sm text-foreground/70">{t("container.empty")}</span>
                            )}
                        </div>

                        {containerFields.length > 0 && <div className="grid grid-cols-3 gap-4 mt-4">
                            <FormField
                                control={form.control}
                                name="allow_wan"
                                render={({ field }) => (
                                    <FormItem className="flex flex-row items-center space-y-0 justify-between rounded-xl border border-border/50 p-4 shadow-sm bg-background/30">
                                        <div className="space-y-0.5">
                                            <FormLabel>{t("container.wan.label")}</FormLabel>
                                            <FormDescription>
                                                {t("container.wan.description")}
                                            </FormDescription>
                                        </div>
                                        <FormControl>
                                            <Switch
                                                checked={field.value}
                                                onCheckedChange={field.onChange}
                                            />
                                        </FormControl>
                                    </FormItem>
                                )}
                            />
                            <FormField
                                control={form.control}
                                name="allow_dns"
                                render={({ field }) => (
                                    <FormItem className="flex flex-row items-center space-y-0 justify-between rounded-xl border border-border/50 p-4 shadow-sm bg-background/30">
                                        <div className="space-y-0.5">
                                            <FormLabel>{t("container.dns.label")}</FormLabel>
                                            <FormDescription>
                                                {t("container.dns.description")}
                                            </FormDescription>
                                        </div>
                                        <FormControl>
                                            <Switch
                                                checked={field.value}
                                                onCheckedChange={field.onChange}
                                            />
                                        </FormControl>
                                    </FormItem>
                                )}
                            />
                        </div>}

                        <div className="mt-6 scroll-mt-6" id={SECTION_ID.attachment}>
                            <div className="flex items-center mb-4">
                                <span className="text-lg font-semibold">{t("attachment.list")}</span>
                                <div className="flex-1" />
                                <Button
                                    type="button"
                                    variant={"outline"}
                                    className="[&_svg]:size-5"
                                    onClick={() =>
                                        appendAttachment({
                                            attach_hash: null,
                                            attach_name: "",
                                            attach_type: "STATICFILE",
                                            attach_url: "",
                                            download_hash: "",
                                            generate_script: ""
                                        })
                                    }
                                >
                                    <PlusCircle />
                                    {t("attachment.add")}
                                </Button>
                            </div>
                            {attachmentsFields.some((a) => (a as { attach_type?: string }).attach_type !== "ATTACHMENTPOOR") ? attachmentsFields.map((attachment, index) => (attachment as { attach_type?: string }).attach_type === "ATTACHMENTPOOR" ? null : (
                                <AttachmentForm
                                    key={index}
                                    control={form.control}
                                    index={index}
                                    form={form}
                                    removeAttachment={removeAttachment}
                                    onFormSubmit={async () => {
                                        return new Promise<void>((resolve, reject) => {
                                            form.handleSubmit(
                                                async (values) => {
                                                    try {
                                                        await onSubmit(values);
                                                        resolve();
                                                    } catch (error) {
                                                        reject(error);
                                                    }
                                                },
                                                (errors) => {
                                                    reject(new Error('Form validation failed'));
                                                    const _ = errors
                                                }
                                            )();
                                        });
                                    }}
                                />
                            )) : (
                                <span className="text-sm text-foreground/70">{t("attachment.empty")}</span>
                            )}
                        </div>

                        <div className="sticky bottom-0 z-10 flex items-center gap-3 border-t border-border/50 bg-background/80 py-3 backdrop-blur">
                            <Button type="submit">
                                <Save />
                                {isCreate ? t("title.create") : t("title.update")}
                            </Button>
                            <SaveBarErrors form={form} />
                        </div>
                    </form>
                    </div>
                </MacScrollbar>
            </Form>
        </div>
    );
}