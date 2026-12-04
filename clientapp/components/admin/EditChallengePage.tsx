import { EditChallengeView } from "./EditChallengeView";
import { AdminChallengeConfig } from "utils/A1API";
import { api } from "utils/ApiHelper";
import useSWR from "swr";
import { useState } from "react";

export function EditChallengePage({ challenge_id }: { challenge_id: number }) {
    const { data: challengeInfo = null, mutate } = useSWR<AdminChallengeConfig>(
        `/api/admin/challenge/${challenge_id}`,
        () => api.admin.getChallengeInfo(challenge_id).then((res) => res.data.data)
    )
    // 保存成功后刷新缓存并重新挂载表单，后续编辑基于最新数据
    const [formKey, setFormKey] = useState(0)

    return (
        <>
            {challengeInfo && (
                <EditChallengeView
                    key={formKey}
                    challenge_info={challengeInfo}
                    onSaved={() => mutate().then(() => setFormKey((k) => k + 1))}
                />
            )}
        </>
    );
}