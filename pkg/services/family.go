package services

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

var errFamilyDenied = errs.NewNormalError(errs.NormalSubcategoryUser, 36, http.StatusForbidden, "family access denied")

type FamilySession struct {
	ctx  core.Context
	db   datastore.Database
	sess datastore.DatabaseSession
	uid  int64
	me   models.FamilyMember
}

// WithFamily checks current membership and performs the action in the same transaction.
// Family and personal data share the same transactional database, with distinct key types.
func WithFamily[T any](c core.Context, uid int64, req T, action func(*FamilySession, T) (any, error)) (any, error) {
	if uid <= 0 {
		return nil, errFamilyDenied
	}
	var result any
	db := datastore.Container.UserDataStore.Choose(0)
	err := db.DoTransaction(c, func(sess datastore.DatabaseSession) error {
		f := &FamilySession{ctx: c, db: db, sess: sess, uid: uid}
		// Lock the administrator before the first consistent read on MariaDB.
		// Concurrent confirmations then see the committed accounts of the first request.
		opening, _ := any(req).(OpeningRequest)
		_, rename := any(req).(models.FamilyRealNameRequest)
		_, adding := any(req).(models.FamilyMemberRequest)
		_, shortcut := any(req).(shortcutLock)
		if opening.Confirm != "" || rename || adding || shortcut {
			if session, ok := sess.(*datastore.XOrmSession); ok && session.Engine().DriverName() == "mysql" {
				session.ForUpdate()
			}
		}
		found, err := sess.Where("uid=?", uid).Get(&f.me)
		if err != nil {
			return err
		}
		_, tools := any(req).(models.FamilyToolsRequest)
		if found && (f.me.Disabled || (!tools && f.me.Scope != "all" && f.me.Scope != "own" && f.me.Scope != "selected")) {
			return errFamilyDenied
		}
		result, err = action(f, req)
		if err == nil {
			switch any(req).(type) {
			case models.FamilySplitRequest, models.FamilyImportRequest, models.FamilyScheduleRequest, models.FamilyEntryRequest, models.FamilyEditRequest, models.FamilyBulkEditRequest, models.FamilyBatchRequest, models.FamilyRemoveRequest, models.FamilySplitRefundRequest:
				err = f.checkCardSchedules()
			}
		}
		return err
	})
	return result, err
}

// FamilyLoginDisabled is separate from finance access. A member with no
// financial permission may still sign in to other household applications.
func FamilyLoginDisabled(c core.Context, uid int64) (bool, error) {
	return datastore.Container.UserDataStore.Query(c, 0).Where("uid=? AND disabled=?", uid, true).Exist(&models.FamilyMember{})
}

func idText(id int64) string { return strconv.FormatInt(id, 10) }

func (f *FamilySession) Create(req models.FamilyNameRequest) (any, error) {
	if f.me.MemberId != 0 {
		return nil, errFamilyDenied
	}
	// The founder's member key also reserves the book key. No user record has this UUID type.
	id := uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
	if id <= 0 {
		return nil, errs.ErrSystemIsBusy
	}
	_, err := f.sess.Insert(&models.FamilyMember{MemberId: id, FamilyId: id, Uid: &f.uid, Name: strings.TrimSpace(req.Name), Admin: true, Scope: "all"})
	if err == nil {
		f.me.FamilyId = id
		for _, preset := range []struct {
			kind models.TransactionDbType
			name string
		}{
			{models.TRANSACTION_DB_TYPE_INCOME, "工资收入"}, {models.TRANSACTION_DB_TYPE_INCOME, "存款利息"}, {models.TRANSACTION_DB_TYPE_INCOME, "其他收入"},
			{models.TRANSACTION_DB_TYPE_INCOME, "保险赔付"}, {models.TRANSACTION_DB_TYPE_INCOME, "退保收入"}, {models.TRANSACTION_DB_TYPE_INCOME, "保险返还"},
			{models.TRANSACTION_DB_TYPE_EXPENSE, "日常"}, {models.TRANSACTION_DB_TYPE_EXPENSE, "书费"},
			{models.TRANSACTION_DB_TYPE_EXPENSE, "餐饮"}, {models.TRANSACTION_DB_TYPE_EXPENSE, "交通"}, {models.TRANSACTION_DB_TYPE_EXPENSE, "学习"},
			{models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "家庭转账"}, {models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "账户互转"},
		} {
			if _, err = f.category(preset.kind, preset.name); err != nil {
				return nil, err
			}
		}
	}
	return idText(id), err
}

func validMemberName(n string) bool {
	return strings.TrimSpace(n) != "" && strings.TrimSpace(n) != "家庭共同" && len([]rune(n)) <= 32
}

// Admin writes and opening confirmations serialize on the same member row.
func (f *FamilySession) checkRealName(id int64, name string) error {
	if !validMemberName(name) || name == "家庭共用" || strings.ContainsAny(name, "\r\n\t") {
		return errs.ErrParameterInvalid
	}
	exists, err := f.sess.Where("family_id=? AND member_id<>? AND real_name=?", f.me.FamilyId, id, name).Exist(&models.FamilyMember{})
	if err != nil {
		return err
	}
	if exists {
		return errs.ErrParameterInvalid
	}
	return nil
}

// This operation can update the founder without granting a self-permission change.
func (f *FamilySession) SetRealName(req models.FamilyRealNameRequest) (any, error) {
	if !f.me.Admin || f.me.ReadOnly {
		return nil, errFamilyDenied
	}
	m, err := f.member(req.MemberId)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.RealName)
	if err = f.checkRealName(m.MemberId, name); err != nil {
		return nil, err
	}
	m.RealName = name
	_, err = f.sess.ID(m.MemberId).Where("family_id=?", f.me.FamilyId).Cols("real_name").Update(m)
	return true, err
}

func (f *FamilySession) AddMember(req models.FamilyMemberRequest) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	id := uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
	if id <= 0 {
		return nil, errs.ErrSystemIsBusy
	}
	if !validMemberName(req.Name) {
		return nil, errs.ErrParameterInvalid
	}
	m := models.FamilyMember{MemberId: id, FamilyId: f.me.FamilyId, Name: strings.TrimSpace(req.Name)}
	if req.RealName != "" {
		m.RealName = strings.TrimSpace(req.RealName)
		if err := f.checkRealName(id, m.RealName); err != nil {
			return nil, err
		}
	}
	if err := f.setAccess(&m, req.FamilyAccess); err != nil {
		return nil, err
	}
	_, err := f.sess.Insert(&m)
	return idText(id), err
}

func (f *FamilySession) member(id int64) (*models.FamilyMember, error) {
	var m models.FamilyMember
	ok, err := f.sess.Where("family_id=? AND member_id=?", f.me.FamilyId, id).Get(&m)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errFamilyDenied
	}
	return &m, nil
}

func (f *FamilySession) setAccess(m *models.FamilyMember, access models.FamilyAccess) error {
	m.AccountIds = nil
	if access.Scope == "selected" {
		if len(access.AccountIds) == 0 {
			return errs.ErrParameterInvalid
		}
		count, err := f.sess.Where("uid=? AND deleted=?", f.me.FamilyId, false).In("account_id", access.AccountIds).Count(&models.Account{})
		if err != nil {
			return err
		}
		if int(count) != len(access.AccountIds) {
			return errFamilyDenied
		}
		m.AccountIds = access.AccountIds
	}
	m.Inventory, m.Sharing = access.Inventory, access.Sharing
	m.Scope, m.ReadOnly, m.Disabled = access.Scope, access.ReadOnly, access.Disabled
	m.InviteHash, m.InviteUntil = "", 0
	return nil
}

func (f *FamilySession) SetPermission(req models.FamilyPermissionRequest) (any, error) {
	if !f.me.Admin || req.MemberId == f.me.MemberId {
		return nil, errFamilyDenied
	}
	m, err := f.member(req.MemberId)
	if err != nil {
		return nil, err
	}
	if req.Name != "" && req.Name != m.Name {
		if m.Uid != nil || !validMemberName(req.Name) {
			return nil, errFamilyDenied
		}
		m.Name = strings.TrimSpace(req.Name)
		if _, err = f.sess.ID(m.MemberId).Where("uid IS NULL").Cols("name").Update(m); err != nil {
			return nil, err
		}
	}
	if err = f.setAccess(m, req.FamilyAccess); err != nil {
		return nil, err
	}
	if m.Disabled || m.ReadOnly || m.Scope != "all" {
		if _, err = f.sess.ID(m.MemberId).Delete(&models.FamilyShortcutGrant{}); err != nil {
			return nil, err
		}
	}
	if m.Disabled && m.Uid != nil {
		// TokenStore and UserDataStore use the same database. Revoke sessions
		// atomically so lifting the suspension cannot restore old sessions.
		if _, err = f.sess.Where("uid=?", *m.Uid).Delete(&models.TokenRecord{}); err != nil {
			return nil, err
		}
	}
	_, err = f.sess.ID(m.MemberId).Cols("inventory", "sharing", "scope", "account_ids", "read_only", "disabled", "invite_hash", "invite_until").Update(m)
	return true, err
}

func inviteHash(code string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(code))) }

func (f *FamilySession) Invite(req models.FamilyMemberIdRequest) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	m, err := f.member(req.MemberId)
	if err != nil {
		return nil, err
	}
	if m.Uid != nil || m.Disabled {
		return nil, errFamilyDenied
	}
	code := rand.Text()
	m.InviteHash, m.InviteUntil = inviteHash(code), time.Now().Unix()+600
	_, err = f.sess.ID(m.MemberId).Cols("invite_hash", "invite_until").Update(m)
	return code, err
}

func (f *FamilySession) Join(req models.FamilyJoinRequest) (any, error) {
	if f.me.MemberId != 0 {
		return nil, errFamilyDenied
	}
	n, err := f.sess.Where("uid IS NULL AND disabled=? AND invite_hash=? AND invite_until>?", false, inviteHash(req.Code), time.Now().Unix()).
		Cols("uid", "invite_hash", "invite_until").Update(&models.FamilyMember{Uid: &f.uid})
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, errFamilyDenied
	}
	return true, nil
}

// FamilyResourceOwner authorizes shared tag and template requests. UI preferences,
// credentials, personal settings and tokens always retain their original owner.
func FamilyResourceOwner(c core.Context, uid int64, write bool) (int64, error) {
	result, err := WithFamily(c, uid, write, func(f *FamilySession, write bool) (any, error) {
		if f.me.FamilyId <= 0 || f.me.Scope != "all" || (write && f.me.ReadOnly) {
			return nil, errFamilyDenied
		}
		return f.me.FamilyId, nil
	})
	if err != nil {
		return 0, err
	}
	return result.(int64), nil
}

// RegisterFamilyUser creates credentials and consumes the invitation in one transaction.
func (s *UserService) RegisterFamilyUser(c core.Context, user *models.User, code string) error {
	if code == "" {
		return errFamilyDenied
	}
	return s.createUser(c, user, false, code)
}

func (f *FamilySession) enroll(name, code string) error {
	return f.enrollLogin(name, name, code)
}
func (f *FamilySession) enrollLogin(login, name, code string) error {
	if !validMemberName(name) {
		return errFamilyDenied
	}
	setup, invite := inviteHash(code), inviteHash(code)
	if strings.HasPrefix(code, "T.") {
		parts := strings.Split(code, ".")
		if len(parts) != 3 {
			return errFamilyDenied
		}
		expiry, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || expiry <= time.Now().Unix() {
			return errFamilyDenied
		}
		setup = activationHash(login, code+"\x00"+name)
		invite = activationHash(login, code)
	}
	result, err := f.sess.Exec("UPDATE finance_install SET founder=?, setup_hash='' WHERE id=1 AND founder=0 AND setup_hash=?", f.uid, setup)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		_, err = f.Create(models.FamilyNameRequest{Name: name})
	} else {
		var m models.FamilyMember
		found, e := f.sess.Where("uid IS NULL AND disabled=? AND invite_hash=? AND invite_until>?", false, invite, time.Now().Unix()).Get(&m)
		if e != nil || !found {
			return errFamilyDenied
		}
		n, e := f.sess.ID(m.MemberId).Where("uid IS NULL AND disabled=? AND invite_hash=? AND invite_until>?", false, invite, time.Now().Unix()).Cols("uid", "invite_hash", "invite_until").Update(&models.FamilyMember{Uid: &f.uid})
		if e != nil || n != 1 {
			return errFamilyDenied
		}
		_, err = f.sess.ID(f.uid).Cols("nickname").Update(&models.User{Nickname: m.Name})
	}
	return err
}
