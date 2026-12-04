package tasks

import (
	"a1ctf/src/utils/general"
	k8stool "a1ctf/src/utils/k8s_tool"

	corev1 "k8s.io/api/core/v1"
)

// renderContainerEnv 替换容器自定义环境变量值中的模板变量（[team_hash]、[team_name]、[game_id]、[uuid]、[random_string_N]），
// 和 flag 模板使用同一套变量，但不做 Leet。返回新的容器列表，不修改传入的配置。
// [uuid]、[random_string_N] 每次启动容器都会重新生成。
func renderContainerEnv(containers k8stool.A1Containers, data map[string]string) k8stool.A1Containers {
	rendered := make(k8stool.A1Containers, len(containers))
	for i, c := range containers {
		rendered[i] = c
		if len(c.Env) == 0 {
			continue
		}
		env := make([]corev1.EnvVar, len(c.Env))
		for j, e := range c.Env {
			env[j] = e
			if e.ValueFrom == nil {
				env[j].Value = general.ReplaceTemplateFlag(e.Value, data)
			}
		}
		rendered[i].Env = env
	}
	return rendered
}
