import type { ReactNode } from 'react';
import { cn } from 'lib/utils';
import { Tooltip, TooltipContent, TooltipTrigger } from 'components/ui/tooltip';

/**
 * 禁用表单项的底色，配合控件自身的禁用置灰使用
 * - muted   不加底色，保持控件禁用时的灰色：本页只读，需要到别的页面修改
 * - warning 淡黄：被其他配置锁定（如评测脚本声明了 FLAG_TYPE）
 */
export type DisabledTone = 'muted' | 'warning';

const TONE_CLASS: Record<DisabledTone, string> = {
    muted: '',
    warning: 'bg-amber-500/10 ring-1 ring-amber-500/30',
};

/**
 * 包住一个禁用的控件：tone 为空时原样渲染；否则按 tone 加底色（muted 不加），鼠标悬停显示无法修改的原因。
 * 禁用的按钮不触发鼠标事件，所以悬停提示挂在外层容器上。
 */
export function DisabledHint({ tone, hint, children, className }: { tone?: DisabledTone; hint?: ReactNode; children: ReactNode; className?: string }) {
    if (!tone) return <>{children}</>;
    return (
        <Tooltip>
            <TooltipTrigger asChild>
                <div className={cn('rounded-md cursor-not-allowed', TONE_CLASS[tone], className)}>{children}</div>
            </TooltipTrigger>
            {hint ? <TooltipContent>{hint}</TooltipContent> : null}
        </Tooltip>
    );
}
