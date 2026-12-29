package services

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

// Share only a small PNG snapshot, never the administrator's private icon URL or token.
func setFamilyIcon(badge *models.FamilyIcon, icon *int64, color, custom *string) error {
	if badge == nil {
		return nil
	}
	if badge.Custom != "" {
		data, err := base64.StdEncoding.DecodeString(badge.Custom)
		if err != nil || badge.Icon != 0 {
			return errs.ErrParameterInvalid
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width > 96 || cfg.Height > 96 {
			return errs.ErrParameterInvalid
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return errs.ErrParameterInvalid
		}
		var buf bytes.Buffer
		if err = png.Encode(&buf, img); err != nil {
			return errs.ErrParameterInvalid
		}
		badge.Custom = base64.StdEncoding.EncodeToString(buf.Bytes())
	}
	*icon, *color, *custom = badge.Icon, badge.Color, badge.Custom
	return nil
}

func accountType(a models.Account) string {
	if a.FamilyType == "" {
		return "cash"
	}
	return a.FamilyType
}

func (f *FamilySession) account(id int64) (*models.Account, error) {
	var a models.Account
	ok, err := f.sess.ID(id).Where("uid=? AND deleted=?", f.me.FamilyId, false).Get(&a)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errFamilyDenied
	}
	return &a, nil
}

func (f *FamilySession) UpdateAccount(req models.FamilyAccountUpdate) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	a, err := f.account(req.Id)
	if err != nil {
		return nil, err
	}
	if (req.Available && a.FamilyType != "fund") || (req.Limit != nil && (a.FamilyType != "fund" || req.Available || *req.Limit > a.Balance)) {
		return nil, errs.ErrParameterInvalid
	}
	if a.FamilyType == "fund" {
		if a.Extend == nil {
			a.Extend = &models.AccountExtend{}
		}
		a.Extend.FamilyLimit = req.Limit
	}
	if req.OwnerId != nil {
		if *req.OwnerId != 0 {
			if _, err := f.member(*req.OwnerId); err != nil {
				return nil, err
			}
		}
		a.OwnerMemberId = *req.OwnerId
	}
	if a.Extend == nil {
		a.Extend = &models.AccountExtend{}
	}
	a.Extend.FamilyGroup = strings.TrimSpace(req.Group)
	if a.FamilyType == "credit" {
		a.Extend.CreditCardLimit = req.CreditLimit
		a.Extend.FamilyDueDay = req.DueDay
	}
	a.Name, a.Hidden, a.FamilyAvailable, a.UpdatedUnixTime = strings.TrimSpace(req.Name), req.Hidden, req.Available, time.Now().Unix()
	if err := setFamilyIcon(req.Appearance, &a.Icon, &a.Color, &a.FamilyCustomIcon); err != nil {
		return nil, err
	}
	_, err = f.sess.ID(req.Id).Cols("owner_member_id", "name", "hidden", "icon", "color", "family_custom_icon", "family_available", "extend", "updated_unix_time").Update(a)
	return true, err
}

func (f *FamilySession) class(id int64, typ models.TransactionCategoryType) (*models.TransactionCategory, error) {
	var c models.TransactionCategory
	found, err := f.sess.ID(id).Where("uid=? AND deleted=? AND type=?", f.me.FamilyId, false, typ).Get(&c)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errFamilyDenied
	}
	return &c, nil
}

func (f *FamilySession) SaveClass(req models.FamilyClassRequest) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	now := time.Now().Unix()
	c := &models.TransactionCategory{Uid: f.me.FamilyId, Type: req.Type, CreatedUnixTime: now}
	if req.Id != 0 {
		old, err := f.class(req.Id, req.Type)
		if err != nil {
			return nil, err
		}
		c = old
		if (c.ParentCategoryId == 0) != (req.ParentId == 0) {
			return nil, errs.ErrParameterInvalid
		}
	}
	if req.Remove {
		if req.Id == 0 {
			return nil, errs.ErrParameterInvalid
		}
		inUse, err := f.sess.Where("uid=? AND deleted=? AND parent_category_id=?", f.me.FamilyId, false, req.Id).Exist(&models.TransactionCategory{})
		if err != nil {
			return nil, err
		}
		if !inUse {
			inUse, err = f.sess.Where("uid=? AND deleted=? AND category_id=?", f.me.FamilyId, false, req.Id).Exist(&models.Transaction{})
			if err != nil {
				return nil, err
			}
		}
		if !inUse {
			inUse, err = f.sess.Where("uid=? AND deleted=? AND category_id=? AND (template_type=? OR (template_type=? AND scheduled_frequency_type<>? AND (scheduled_end_time IS NULL OR scheduled_end_time>=?)))", f.me.FamilyId, false, req.Id, models.TRANSACTION_TEMPLATE_TYPE_NORMAL, models.TRANSACTION_TEMPLATE_TYPE_SCHEDULE, models.TRANSACTION_SCHEDULE_FREQUENCY_TYPE_DISABLED, now).Exist(&models.TransactionTemplate{})
			if err != nil {
				return nil, err
			}
		}
		if inUse {
			return nil, errs.ErrTransactionCategoryInUseCannotBeDeleted
		}
		c.Deleted, c.DeletedUnixTime = true, now
		_, err = f.sess.ID(req.Id).Cols("deleted", "deleted_unix_time").Update(c)
		return true, err
	}
	if req.ParentId != 0 {
		p, err := f.class(req.ParentId, req.Type)
		if err != nil {
			return nil, err
		}
		if p.ParentCategoryId != 0 {
			return nil, errs.ErrParameterInvalid
		}
	} else if req.Group != "" || req.Flow != "" {
		return nil, errs.ErrParameterInvalid
	}
	if req.Group != "" && (req.Type == models.CATEGORY_TYPE_TRANSFER || strings.HasSuffix(req.Group, "收入") != (req.Type == models.CATEGORY_TYPE_INCOME)) {
		return nil, errs.ErrParameterInvalid
	}
	c.Name = strings.TrimSpace(req.Name)
	if err := setFamilyIcon(req.Appearance, &c.Icon, &c.Color, &c.FamilyCustomIcon); err != nil {
		return nil, err
	}
	duplicate, err := f.sess.Where("uid=? AND deleted=? AND type=? AND name=? AND parent_category_id=? AND category_id<>?", f.me.FamilyId, false, req.Type, c.Name, req.ParentId, req.Id).Exist(&models.TransactionCategory{})
	if err != nil {
		return nil, err
	}
	if duplicate {
		return nil, errs.ErrParameterInvalid
	}
	c.ParentCategoryId, c.Hidden, c.DisplayOrder, c.FamilyGroup, c.FamilyFlow, c.UpdatedUnixTime = req.ParentId, req.Hidden, req.Order, req.Group, req.Flow, now
	if req.Id == 0 {
		c.CategoryId = uuid.Container.GenerateUuid(uuid.UUID_TYPE_CATEGORY)
		if c.CategoryId <= 0 {
			return nil, errs.ErrSystemIsBusy
		}
		_, err = f.sess.Insert(c)
	} else {
		_, err = f.sess.ID(req.Id).Cols("name", "hidden", "icon", "color", "family_custom_icon", "parent_category_id", "display_order", "family_group", "family_flow", "updated_unix_time").Update(c)
	}
	return idText(c.CategoryId), err
}
