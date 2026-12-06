package controllers

import (
	"net/http"
	"strconv"
	"strings"

	"a1ctf/src/db/models"
	"a1ctf/src/utils/general"
	i18ntool "a1ctf/src/utils/i18n_tool"
	judgescript "a1ctf/src/utils/judge_script"
	judgescriptstore "a1ctf/src/utils/judge_script_store"
	"a1ctf/src/utils/zaphelper"
	"a1ctf/src/webmodels"

	"github.com/gin-gonic/gin"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"go.uber.org/zap"
)

// scriptFlagTypes 脚本 FLAG_TYPE 常量取值到题目 Flag 类型的映射
var scriptFlagTypes = map[string]models.FlagType{
	judgescript.FlagTypeDynamic:        models.FlagTypeDynamic,
	judgescript.FlagTypeStatic:         models.FlagTypeStatic,
	judgescript.FlagTypeAttachmentPool: models.FlagTypeAttachmentPool,
}

// applyScriptFlagType 脚本匹配的题目在脚本里声明了 FLAG_TYPE 时，用它覆盖题目的 Flag 类型。
// 需要在其他依赖 Flag 类型的校验之前调用；脚本本身的错误留给 validateJudgeScript 报告。
func applyScriptFlagType(challenge *models.Challenge) {
	cfg := challenge.JudgeConfig
	if cfg == nil || cfg.JudgeType != models.JudgeTypeScript || cfg.JudgeScript == nil {
		return
	}
	meta, err := judgescript.Inspect(*cfg.JudgeScript)
	if err != nil {
		return
	}
	if flagType, ok := scriptFlagTypes[meta.FlagType]; ok {
		challenge.FlagType = flagType
	}
}

// validateJudgeScript 校验评测模式和评测脚本，并把脚本中声明的分段配置写入 cfg。
// flagType 为题目的 Flag 类型，分段动态 flag 只支持动态 Flag 题目。
// 失败时返回错误信息（已翻译），成功返回空字符串。
func validateJudgeScript(c *gin.Context, cfg *models.JudgeConfig, flagType models.FlagType) string {
	if cfg == nil {
		return ""
	}

	// 分段配置只来自脚本常量，先清空前端传来的值
	cfg.Parts = nil
	cfg.DecayMode = ""
	cfg.BloodMode = ""

	switch cfg.JudgeType {
	case models.JudgeTypeDynamic:
	case models.JudgeTypeScript:
		if cfg.JudgeScript == nil || strings.TrimSpace(*cfg.JudgeScript) == "" {
			return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "JudgeScriptRequired"})
		}
		meta, err := judgescript.Inspect(*cfg.JudgeScript)
		if err != nil {
			return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidJudgeScript"}) + ": " + err.Error()
		}
		// 脚本声明的 Flag 类型必须和题目一致（题库题目保存时已经用 applyScriptFlagType 覆盖过）
		if scriptType, ok := scriptFlagTypes[meta.FlagType]; ok && scriptType != flagType {
			return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ScriptFlagTypeMismatch"})
		}
		// 脚本声明的 FLAG 就是 flag 模板
		if meta.Flag != "" {
			flag := meta.Flag
			cfg.FlagTemplate = &flag
		}
		if meta.HasPartFlags() && flagType != models.FlagTypeDynamic {
			return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "PartFlagRequiresDynamicFlag"})
		}
		if len(meta.Parts) > 0 {
			for _, part := range meta.Parts {
				cfg.Parts = append(cfg.Parts, models.JudgePart{ID: part.ID, Name: part.Name, Ratio: part.Ratio, Flag: part.Flag})
			}
			cfg.DecayMode = meta.DecayMode
			cfg.BloodMode = meta.BloodMode
		}
		// 脚本存成文件，数据库里只记文件 ID
		user := c.MustGet("user").(models.User)
		fileID, err := judgescriptstore.Save(user.UserID, *cfg.JudgeScript)
		if err != nil {
			zaphelper.Logger.Error("save judge script failed", zap.Error(err))
			return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToSaveFile"})
		}
		cfg.ScriptFileID = fileID
	default:
		return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidJudgeType"})
	}

	// Flag 模板：动态 Flag 要用它为每队生成 flag，静态 Flag 文字匹配要用它比对，都必须填写；
	// 附件池的 flag 来自附件池，静态 Flag 用脚本匹配时由脚本判定，可以不填
	needTemplate := flagType != models.FlagTypeAttachmentPool &&
		!(flagType == models.FlagTypeStatic && cfg.JudgeType == models.JudgeTypeScript)
	if needTemplate && (cfg.FlagTemplate == nil || len(*cfg.FlagTemplate) < 4) {
		// 脚本匹配时表单不显示 Flag 输入框，flag 模板要在脚本里用 FLAG 常量声明
		if cfg.JudgeType == models.JudgeTypeScript {
			return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ScriptFlagRequired"})
		}
		return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidFlagTemplate"})
	}
	return validateFlagVariables(c, cfg, flagType)
}

// validateFlagVariables 检查 flag 模板里的模板变量：
// 静态 Flag 按原文比对，模板变量不会被替换，不能使用；
// 动态 Flag 关闭 leet 时，模板里必须有区分队伍的变量，否则各队 flag 相同，无法生成
func validateFlagVariables(c *gin.Context, cfg *models.JudgeConfig, flagType models.FlagType) string {
	switch {
	case flagType == models.FlagTypeStatic && cfg.JudgeType == models.JudgeTypeDynamic:
		if cfg.FlagTemplate != nil && general.HasTemplateVariable(*cfg.FlagTemplate) {
			return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "StaticFlagHasVariable"})
		}
	case flagType == models.FlagTypeDynamic && !cfg.LeetEnabled():
		templates := []string{}
		if cfg.FlagTemplate != nil {
			templates = append(templates, *cfg.FlagTemplate)
		}
		for _, t := range cfg.PartFlagTemplates() {
			templates = append(templates, t)
		}
		for _, t := range templates {
			if !general.HasTeamVariable(t) {
				return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "NoLeetNeedsTeamVariable"})
			}
		}
	}
	return ""
}

// AdminTestJudgeScript 用模拟输入运行评测脚本，不写入任何评测记录
func AdminTestJudgeScript(c *gin.Context) {
	var payload webmodels.AdminTestJudgeScriptPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidRequestPayload"}),
		})
		return
	}

	// 脚本声明了分段 flag 模板时，为没有填写的分段生成示例 flag（与比赛中生成方式一致）
	partFlags := make(map[string]string)
	for id, flag := range payload.Context.PartFlags {
		partFlags[id] = flag
	}
	if meta, err := judgescript.Inspect(payload.Script); err == nil {
		for _, part := range meta.Parts {
			if part.Flag == "" || partFlags[part.ID] != "" {
				continue
			}
			partFlags[part.ID] = general.ProcessFlag(part.Flag, map[string]string{
				"team_id":      strconv.FormatInt(payload.Context.TeamID, 10),
				"game_id":      strconv.FormatInt(payload.Context.GameID, 10),
				"challenge_id": strconv.FormatInt(payload.Context.ChallengeID, 10),
				"team_hash":    payload.Context.TeamHash,
				"team_name":    payload.Context.TeamName,
			}, payload.Leet == nil || *payload.Leet)
		}
	}

	result, err := judgescript.Run(payload.Script, judgescript.Context{
		Flag:         payload.Context.Flag,
		TeamFlag:     payload.Context.TeamFlag,
		FlagTemplate: payload.Context.FlagTemplate,
		PoolFlag:     payload.Context.PoolFlag,
		TeamID:       payload.Context.TeamID,
		TeamName:     payload.Context.TeamName,
		TeamHash:     payload.Context.TeamHash,
		GameID:       payload.Context.GameID,
		ChallengeID:  payload.Context.ChallengeID,
		SubmitterID:  payload.Context.SubmitterID,
		PartFlags:    partFlags,
	}, judgescript.DefaultTimeout)

	data := webmodels.AdminTestJudgeScriptResult{
		Correct:    result.Correct,
		Part:       result.Part,
		Logs:       result.Logs,
		DurationMs: float64(result.Duration.Microseconds()) / 1000,
		Parts:      result.Meta.Parts,
		DecayMode:  result.Meta.DecayMode,
		BloodMode:  result.Meta.BloodMode,
		PartFlags:  partFlags,
	}
	if data.Logs == nil {
		data.Logs = make([]string, 0)
	}
	if err != nil {
		data.Correct = false
		data.Error = err.Error()
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": data,
	})
}
