package controllers

import (
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"a1ctf/src/db/models"
	"a1ctf/src/utils/slug"
)

var (
	errSlugInvalid = errors.New("ChallengeSlugInvalid")
	errSlugExists  = errors.New("ChallengeSlugExists")
)

// slugTaken 标识是否已被其他题目占用，excludeID 为正在修改的题目
func slugTaken(tx *gorm.DB, s string, excludeID *int64) (bool, error) {
	q := tx.Model(&models.Challenge{}).Where("slug = ?", s)
	if excludeID != nil {
		q = q.Where("challenge_id <> ?", *excludeID)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// prepareChallengeSlug 新建或保存题目前处理标识：手动填写的校验格式和唯一性；
// 没有填写时按名称生成并自动加序号后缀。返回 needFallback 表示名称生成不出标识，
// 需要在拿到题目 id 后调用 applyFallbackSlug。
func prepareChallengeSlug(tx *gorm.DB, ch *models.Challenge) (needFallback bool, err error) {
	if ch.Slug != "" {
		if !slug.Valid(ch.Slug) {
			return false, errSlugInvalid
		}
		taken, err := slugTaken(tx, ch.Slug, ch.ChallengeID)
		if err != nil {
			return false, err
		}
		if taken {
			return false, errSlugExists
		}
		return false, nil
	}
	base := slug.Generate(ch.Name)
	if base == "" {
		// 先占一个临时标识，插入后改为“分类-id”
		ch.Slug = "tmp-" + uuid.NewString()
		return true, nil
	}
	ch.Slug, err = slug.Unique(base, func(s string) (bool, error) { return slugTaken(tx, s, ch.ChallengeID) })
	return false, err
}

// applyFallbackSlug 把临时标识改为“分类-id”
func applyFallbackSlug(tx *gorm.DB, ch *models.Challenge) error {
	s, err := slug.Unique(slug.Fallback(string(ch.Category), *ch.ChallengeID), func(s string) (bool, error) { return slugTaken(tx, s, ch.ChallengeID) })
	if err != nil {
		return err
	}
	ch.Slug = s
	return tx.Model(&models.Challenge{}).Where("challenge_id = ?", *ch.ChallengeID).Update("slug", s).Error
}

// createChallengeWithSlug 在事务中新建题目并处理标识
func createChallengeWithSlug(tx *gorm.DB, ch *models.Challenge) error {
	needFallback, err := prepareChallengeSlug(tx, ch)
	if err != nil {
		return err
	}
	if err := tx.Create(ch).Error; err != nil {
		return err
	}
	if needFallback {
		return applyFallbackSlug(tx, ch)
	}
	return nil
}
