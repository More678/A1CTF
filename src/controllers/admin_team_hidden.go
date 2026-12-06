package controllers

import (
	"net/http"
	"slices"

	"a1ctf/src/db/models"
	"a1ctf/src/tasks"
	dbtool "a1ctf/src/utils/db_tool"
	i18ntool "a1ctf/src/utils/i18n_tool"
	"a1ctf/src/webmodels"

	"github.com/gin-gonic/gin"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"gorm.io/gorm"
)

// teamSolvedChallenges 队伍解出过（含只交了部分分段）的题目，隐藏/禁赛状态变化后需要重算这些题目的排名
func teamSolvedChallenges(teamID int64) ([]int64, error) {
	var ids []int64
	if err := dbtool.DB().Model(&models.Solve{}).Where("team_id = ?", teamID).Distinct().Pluck("challenge_id", &ids).Error; err != nil {
		return nil, err
	}
	var partIDs []int64
	if err := dbtool.DB().Model(&models.PartSolve{}).Where("team_id = ?", teamID).Distinct().Pluck("challenge_id", &partIDs).Error; err != nil {
		return nil, err
	}
	for _, id := range partIDs {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// AdminSetTeamHidden 隐藏或取消隐藏队伍。隐藏的队伍仍可正常做题，但不出现在排行榜上，
// 解题不计入解出人数、分值衰减和一二三血；切换后重算该队解出过的题目的排名
func AdminSetTeamHidden(c *gin.Context) {
	var payload webmodels.AdminSetTeamHiddenPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, webmodels.ErrorMessage{
			Code:    400,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidRequestPayload"}),
		})
		return
	}

	var team models.Team
	if err := dbtool.DB().Where("team_id = ?", payload.TeamID).First(&team).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, webmodels.ErrorMessage{
				Code:    404,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "TeamNotFound"}),
			})
		} else {
			c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
				Code:    500,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "DatabaseError"}),
			})
		}
		return
	}

	if team.TeamType == models.TeamTypeAdmin {
		c.JSON(http.StatusForbidden, webmodels.ErrorMessage{
			Code:    403,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "CannotHideAdminTeam"}),
		})
		return
	}

	action := models.ActionHide
	message := "TeamHidden"
	if !payload.Hidden {
		action = models.ActionUnhide
		message = "TeamUnhidden"
	}
	logData := map[string]interface{}{
		"team_id":   team.TeamID,
		"team_name": team.TeamName,
		"game_id":   team.GameID,
		"hidden":    payload.Hidden,
	}

	challengeIDs, err := teamSolvedChallenges(team.TeamID)
	if err == nil {
		err = dbtool.DB().Model(&team).Update("hidden", payload.Hidden).Error
	}
	if err != nil {
		tasks.LogAdminOperationWithError(c, action, models.ResourceTypeTeam, &team.TeamName, logData, err)
		c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
			Code:    500,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToSetTeamHidden"}),
		})
		return
	}

	if team.Hidden != payload.Hidden && len(challengeIDs) > 0 {
		tasks.NewRecalculateRankForAChallengeTask(team.GameID, challengeIDs)
	}
	tasks.LogAdminOperation(c, action, models.ResourceTypeTeam, &team.TeamName, logData)

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: message}),
	})
}
