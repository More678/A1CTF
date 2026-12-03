package models

import (
	"database/sql/driver"
	"errors"

	"github.com/bytedance/sonic"
)

const TableNameTeamFlags = "team_flags"

// Team mapped from table <team_flags>
type TeamFlag struct {
	FlagID      int64     `gorm:"primaryKey;column:flag_id;autoIncrement" json:"flag_id"`
	FlagContent string    `gorm:"column:flag_content;type:text;not null" json:"flag_content"`
	TeamID      int64     `gorm:"column:team_id;not null" json:"team_id"`
	Team        Team      `gorm:"foreignKey:TeamID;references:team_id" json:"-"`
	GameID      int64     `gorm:"column:game_id;not null" json:"game_id"`
	Game        Game      `gorm:"foreignKey:GameID;references:game_id" json:"-"`
	ChallengeID int64     `gorm:"column:challenge_id;not null" json:"challenge_id"`
	Challenge   Challenge `gorm:"foreignKey:ChallengeID;references:challenge_id" json:"-"`
	// PartFlags 分段得分题目各分段的动态 flag（分段 id -> flag）
	PartFlags PartFlags `gorm:"column:part_flags;type:jsonb" json:"part_flags,omitempty"`
}

// TableName Team's table name
func (*TeamFlag) TableName() string {
	return TableNameTeamFlags
}

// PartFlags 分段 id -> 该段的动态 flag
type PartFlags map[string]string

func (e PartFlags) Value() (driver.Value, error) {
	if e == nil {
		return nil, nil
	}
	return sonic.Marshal(e)
}

func (e *PartFlags) Scan(value interface{}) error {
	if value == nil {
		*e = nil
		return nil
	}
	var b []byte
	switch v := value.(type) {
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return errors.New("type assertion to []byte failed")
	}
	return sonic.Unmarshal(b, e)
}
