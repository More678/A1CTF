package controllers

import (
	"net/http"
	"strings"

	"a1ctf/src/db/models"
	i18ntool "a1ctf/src/utils/i18n_tool"
	judgescript "a1ctf/src/utils/judge_script"
	"a1ctf/src/webmodels"

	"github.com/gin-gonic/gin"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// validateJudgeScript 校验评测模式和评测脚本，并把脚本中声明的分段配置写入 cfg。
// 失败时返回错误信息（已翻译），成功返回空字符串。
func validateJudgeScript(c *gin.Context, cfg *models.JudgeConfig) string {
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
		if len(meta.Parts) > 0 {
			for _, part := range meta.Parts {
				cfg.Parts = append(cfg.Parts, models.JudgePart{ID: part.ID, Name: part.Name, Ratio: part.Ratio})
			}
			cfg.DecayMode = meta.DecayMode
			cfg.BloodMode = meta.BloodMode
		}
	default:
		return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidJudgeType"})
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
	}, judgescript.DefaultTimeout)

	data := webmodels.AdminTestJudgeScriptResult{
		Correct:    result.Correct,
		Part:       result.Part,
		Logs:       result.Logs,
		DurationMs: float64(result.Duration.Microseconds()) / 1000,
		Parts:      result.Meta.Parts,
		DecayMode:  result.Meta.DecayMode,
		BloodMode:  result.Meta.BloodMode,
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
