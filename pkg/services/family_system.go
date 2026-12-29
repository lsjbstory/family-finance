package services

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
	"golang.org/x/crypto/bcrypt"
)

// The maintenance identity never receives a normal user token or a book membership.
type SystemRequest struct {
	Action   string `json:"action" binding:"required,oneof=login rotate issue"`
	Password string `json:"password" binding:"required,max=128"`
	New      string `json:"new" binding:"max=128"`
	Username string `json:"username" binding:"max=32"`
	Name     string `json:"name" binding:"max=32"`
}

var systemLock sync.Mutex
var blockedUntil time.Time
var failed int

func adminAuth(path, initial string, r SystemRequest) (bool, error) {
	b, e := os.ReadFile(path)
	fresh := os.IsNotExist(e)
	if fresh {
		if len(initial) < 16 || subtle.ConstantTimeCompare([]byte(initial), []byte(r.Password)) != 1 {
			return false, errFamilyDenied
		}
	} else if e != nil || bcrypt.CompareHashAndPassword(b, []byte(r.Password)) != nil {
		return false, errFamilyDenied
	}
	if r.Action != "rotate" {
		return fresh, nil
	}
	if r.New == r.Password || r.New == initial || utf8.RuneCountInString(r.New) < 12 || len(r.New) > 72 {
		return false, errFamilyDenied
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(r.New), 12)
	if e != nil {
		return false, e
	}
	tmp, e := os.CreateTemp(filepath.Dir(path), ".admin-*")
	if e != nil {
		return false, e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(hash)
	if e == nil {
		e = tmp.Sync()
	}
	ce := tmp.Close()
	if e != nil {
		return false, e
	}
	if ce != nil {
		return false, ce
	}
	return false, os.Rename(tmp.Name(), path)
}

func System(c core.Context, r SystemRequest) (any, error) {
	if !systemLock.TryLock() {
		return nil, errFamilyDenied
	}
	defer systemLock.Unlock()
	if time.Now().Before(blockedUntil) {
		return nil, errFamilyDenied
	}
	change, e := adminAuth("data/system-admin", os.Getenv("FF_ADMIN_INITIAL"), r)
	if e != nil {
		failed++
		if failed >= 5 {
			blockedUntil = time.Now().Add(time.Minute)
			failed = 0
		}
		return nil, e
	}
	failed = 0
	if change || r.Action != "issue" {
		return core.O{"change": change}, nil
	}
	if !utils.IsValidUsername(r.Username) || r.Username == "" || strings.TrimSpace(r.Name) != r.Name || !validMemberName(r.Name) {
		return nil, errFamilyDenied
	}
	temp := "T." + strconv.FormatInt(time.Now().Add(24*time.Hour).Unix(), 10) + "." + rand.Text()
	var first bool
	e = datastore.Container.UserDataStore.DoTransaction(0, c, func(s datastore.DatabaseSession) error {
		var err error
		first, err = issueLogin(s, r.Username, r.Name, temp)
		return err
	})
	if e != nil {
		return nil, e
	}
	return core.O{"temporary": temp, "first": first}, nil
}

// A temporary password is bound to a login name and only accepts activation,
// never normal sign-in. The account is created with its final password atomically.
func activationHash(login, code string) string {
	return "!" + inviteHash("activate\x00" + login + "\x00" + code)[:63]
}
func issueLogin(s datastore.DatabaseSession, login, name, temp string) (bool, error) {
	exists, e := s.Where("username=? OR email=?", login, login+"@family.invalid").Exist(&models.User{})
	if e != nil || exists {
		return false, errFamilyDenied
	}
	var owner models.FamilyMember
	found, e := s.Where("admin=?", true).Get(&owner)
	if e != nil {
		return false, e
	}
	digest := activationHash(login, temp)
	if !found {
		// Bind the first nickname too. A previously issued password is invalidated.
		res, e := s.Exec("UPDATE finance_install SET setup_hash=? WHERE id=1 AND founder=0", activationHash(login, temp+"\x00"+name))
		if e != nil {
			return false, e
		}
		n, e := res.RowsAffected()
		if e != nil || n != 1 {
			return false, errFamilyDenied
		}
		return true, nil
	}
	var member models.FamilyMember
	found, e = s.Where("family_id=? AND name=?", owner.FamilyId, name).Get(&member)
	if e != nil {
		return false, e
	}
	if found && (member.Uid != nil || member.Disabled || member.Admin) {
		return false, errFamilyDenied
	}
	member.InviteHash = digest
	member.InviteUntil = time.Now().Add(24 * time.Hour).Unix()
	if !found {
		member.FamilyId = owner.FamilyId
		member.Name = name
		member.Scope = "own"
		member.MemberId = uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
		if member.MemberId <= 0 {
			return false, errors.New("member id unavailable")
		}
		_, e = s.Insert(&member)
	} else {
		var n int64
		n, e = s.ID(member.MemberId).Where("uid IS NULL AND disabled=?", false).Cols("invite_hash", "invite_until").Update(&member)
		if e == nil && n != 1 {
			return false, errFamilyDenied
		}
	}
	return false, e
}
