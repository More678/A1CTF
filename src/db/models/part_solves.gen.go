package models

import (
	"time"

)

const TableNamePartSolve = "part_solves"

// PartSolve 分段得分题目中，某队伍解出某一个分段的记录。交全所有分段后另外写入一条 Solve。
type PartSolve struct {
	PartSolveID   string        `gorm:"column:part_solve_id;primaryKey" json:"part_solve_id"`
	JudgeID       string        `gorm:"column:judge_id;not null" json:"judge_id"`
	IngameID      int64         `gorm:"column:ingame_id;not null" json:"ingame_id"`
	GameChallenge GameChallenge `gorm:"foreignKey:IngameID;references:ingame_id" json:"-"`
	GameID        int64         `gorm:"column:game_id;not null" json:"game_id"`
	ChallengeID   int64         `gorm:"column:challenge_id;not null" json:"challenge_id"`
	TeamID        int64         `gorm:"column:team_id;not null" json:"team_id"`
	Team          Team          `gorm:"foreignKey:TeamID;references:team_id" json:"-"`
	PartID        string        `gorm:"column:part_id;not null" json:"part_id"`
	SolverID      string        `gorm:"column:solver_id;not null" json:"solver_id"`
	Solver        User          `gorm:"foreignKey:SolverID;references:user_id" json:"-"`
	SolveTime     time.Time     `gorm:"column:solve_time;not null" json:"solve_time"`
	Rank          int32         `gorm:"column:rank" json:"rank"`
}

func (*PartSolve) TableName() string {
	return TableNamePartSolve
}

// JudgePartResult 分段得分题目的评测结果，以 JSON 存在 judges.judge_result 中
type JudgePartResult struct {
	PartID   string `json:"part_id"`
	PartName string `json:"part_name"`
	// Duplicate 本队之前已经交过这一段，这次不得分
	Duplicate   bool `json:"duplicate"`
	SolvedParts int  `json:"solved_parts"`
	TotalParts  int  `json:"total_parts"`
}
