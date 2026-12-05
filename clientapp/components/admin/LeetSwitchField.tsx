import { useWatch } from "react-hook-form";
import { useTranslation } from "react-i18next";

import { FormControl, FormDescription, FormField, FormItem, FormLabel } from "components/ui/form";
import { Switch } from "components/ui/switch";

/**
 * 动态Flag的leet开关（judge_config.leet，不填视为开启）。
 * 关闭后按模板原样生成每队的flag，模板里必须有[team_hash]、[team_name]、[uuid]或[random_string_N]，由后端校验。
 */
export function LeetSwitchField({ control }: { control: any }) {
    const { t } = useTranslation("challenge_edit");
    const flagType = useWatch({ control, name: "flag_type" });
    if (flagType !== "FlagTypeDynamic") return null;

    return (
        <FormField
            control={control}
            name="judge_config.leet"
            render={({ field }) => (
                <FormItem className="flex flex-row items-center space-y-0 justify-between gap-4 rounded-xl border border-border/50 p-4 shadow-sm bg-background/30">
                    <div className="space-y-0.5">
                        <FormLabel>{t("form.flag.leet.label")}</FormLabel>
                        <FormDescription>{t("form.flag.leet.description")}</FormDescription>
                    </div>
                    <FormControl>
                        <Switch checked={field.value !== false} onCheckedChange={field.onChange} />
                    </FormControl>
                </FormItem>
            )}
        />
    );
}
