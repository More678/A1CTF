package controllers

import (
	"a1ctf/src/db/models"
	dbtool "a1ctf/src/utils/db_tool"
	"a1ctf/src/utils/general"
	i18ntool "a1ctf/src/utils/i18n_tool"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CopiedGamePrefix 复制或导入的比赛名称前缀
const CopiedGamePrefix = "[copy]"

// newAdminTeam 每个比赛都有的管理员队伍（与 AdminCreateGame 一致）
func newAdminTeam(gameID int64) models.Team {
	return models.Team{
		TeamID:      0,
		GameID:      gameID,
		TeamName:    "A1CTF-Admins",
		TeamMembers: []string{},
		TeamHash:    general.RandomHash(16),
		TeamStatus:  models.ParticipateApproved,
		TeamType:    models.TeamTypeAdmin,
	}
}

// createCopiedGame 在事务中创建比赛、管理员队伍、分组和比赛题目。
// game 的 GameID 会被重置；groups / challenges 只使用其中的配置字段，运行时数据（分数、解题数）会被重置。
func createCopiedGame(tx *gorm.DB, game models.Game, groups []models.GameGroup, challenges []models.GameChallenge) (models.Game, error) {
	game.GameID = 0
	// 比赛邀请码重新生成，避免旧码直接加入新比赛
	if game.InviteCode != nil && *game.InviteCode != "" {
		code := general.RandomHash(12)
		game.InviteCode = &code
	}
	if game.TeamPolicy == "" {
		game.TeamPolicy = models.TeamPolicyAuto
	}
	if err := tx.Omit(clause.Associations).Create(&game).Error; err != nil {
		return game, err
	}

	adminTeam := newAdminTeam(game.GameID)
	if err := tx.Create(&adminTeam).Error; err != nil {
		return game, err
	}

	for _, g := range groups {
		// 分组邀请码留空，由数据库重新生成
		group := models.GameGroup{
			GameID:       game.GameID,
			GroupName:    g.GroupName,
			Description:  g.Description,
			DisplayOrder: g.DisplayOrder,
		}
		if err := tx.Omit(clause.Associations).Create(&group).Error; err != nil {
			return game, err
		}
	}

	for _, gc := range challenges {
		newGC := models.GameChallenge{
			GameID:             game.GameID,
			ChallengeID:        gc.ChallengeID,
			TotalScore:         gc.TotalScore,
			CurScore:           gc.TotalScore,
			SolveCount:         0,
			MinimalScore:       gc.MinimalScore,
			Difficulty:         gc.Difficulty,
			Hints:              gc.Hints,
			JudgeConfig:        gc.JudgeConfig,
			BelongStage:        gc.BelongStage,
			Visible:            gc.Visible,
			BloodRewardEnabled: gc.BloodRewardEnabled,
		}
		if newGC.Hints == nil {
			newGC.Hints = &models.Hints{}
		}
		if err := tx.Omit(clause.Associations).Create(&newGC).Error; err != nil {
			return game, err
		}
	}
	return game, nil
}

// AdminCopyGame 复制比赛：复制比赛设置、阶段、分组和题目列表（含本场的评测配置、分数、提示、可见性），
// 不复制队伍、提交、解题记录、队伍 flag、容器和公告。题库题目两场比赛共用。新比赛默认隐藏。
func AdminCopyGame(c *gin.Context) {
	src := c.MustGet("game").(models.Game)

	var groups []models.GameGroup
	var challenges []models.GameChallenge
	if err := dbtool.DB().Where("game_id = ?", src.GameID).Order("display_order, group_id").Find(&groups).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToCopyGame"}),
		})
		return
	}
	if err := dbtool.DB().Where("game_id = ?", src.GameID).Order("ingame_id").Find(&challenges).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToCopyGame"}),
		})
		return
	}

	game := src
	game.Name = CopiedGamePrefix + src.Name
	game.Visible = false

	var created models.Game
	err := dbtool.DB().Transaction(func(tx *gorm.DB) error {
		var err error
		created, err = createCopiedGame(tx, game, groups, challenges)
		return err
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToCopyGame"}),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"game_id": created.GameID,
			"name":    created.Name,
		},
	})
}
