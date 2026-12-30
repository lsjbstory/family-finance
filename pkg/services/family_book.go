package services

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

var familyZone = time.FixedZone("UTC+8", 8*60*60)

const familyMinute = "2006-01-02T15:04"

func familyTime(layout, value string) (time.Time, error) {
	t, err := time.ParseInLocation(layout, value, familyZone)
	if err != nil || t.Format(layout) != value || t.Unix() < 0 || t.After(time.Now()) {
		return time.Time{}, errs.ErrDateRangeInvalid
	}
	return t, nil
}

func (f *FamilySession) visibleAccounts() ([]models.Account, map[int64]int64, error) {
	query := f.sess.Where("uid=? AND deleted=?", f.me.FamilyId, false)
	switch f.me.Scope {
	case "all":
	case "own":
		query = query.And("owner_member_id=?", f.me.MemberId)
	case "selected":
		if len(f.me.AccountIds) == 0 {
			return nil, nil, errFamilyDenied
		}
		query = query.In("account_id", f.me.AccountIds)
	default:
		return nil, nil, errFamilyDenied
	}
	var accounts []models.Account
	if err := query.OrderBy("display_order, account_id").Find(&accounts); err != nil || len(accounts) == 0 {
		return accounts, nil, err
	}
	// Older zero-balance accounts had no opening row. Use their creation time.
	starts := make(map[int64]int64, len(accounts))
	ids := make([]int64, 0, len(accounts))
	for _, a := range accounts {
		starts[a.AccountId] = a.CreatedUnixTime
		ids = append(ids, a.AccountId)
	}
	var openings []models.Transaction
	err := f.sess.Cols("account_id", "transaction_time").Where("uid=? AND deleted=? AND type=?", f.me.FamilyId, false, models.TRANSACTION_DB_TYPE_MODIFY_BALANCE).In("account_id", ids).Find(&openings)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range openings {
		starts[t.AccountId] = utils.GetUnixTimeFromTransactionTime(t.TransactionTime)
	}
	return accounts, starts, nil
}

func (f *FamilySession) canWrite(accountId, toId, when int64) error {
	if f.me.ReadOnly || f.me.MemberId == 0 {
		return errFamilyDenied
	}
	_, starts, err := f.visibleAccounts()
	if err != nil {
		return err
	}
	start, source := starts[accountId]
	otherStart, destination := starts[toId]
	if !source || (toId != 0 && !destination) {
		return errFamilyDenied
	}
	if when < start || when < otherStart {
		return errs.ErrCannotAddTransactionBeforeBalanceModificationTransaction
	}
	return nil
}

func (f *FamilySession) SetDefaultAccount(req models.FamilyPreferenceRequest) (any, error) {
	if f.me.MemberId == 0 {
		return nil, errFamilyDenied
	}
	if req.AccountId != 0 {
		accounts, _, err := f.visibleAccounts()
		if err != nil {
			return nil, err
		}
		allowed := false
		for _, a := range accounts {
			if a.AccountId == req.AccountId && !a.Hidden && a.FamilyType != "property" {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, errFamilyDenied
		}
	}
	f.me.DefaultAccountId = req.AccountId
	_, err := f.sess.ID(f.me.MemberId).Cols("default_account_id").Update(&f.me)
	return true, err
}

func (f *FamilySession) Book(req models.FamilyBookRequest) (any, error) {
	if f.me.MemberId == 0 {
		return core.O{"joined": false}, nil
	}
	var members []models.FamilyMember
	if err := f.sess.Where("family_id=?", f.me.FamilyId).OrderBy("member_id").Find(&members); err != nil {
		return nil, err
	}
	accounts, starts, err := f.visibleAccounts()
	if err != nil {
		return nil, err
	}
	var month time.Time
	if req.Month != "" {
		month, err = familyTime("2006-01", req.Month)
		if err != nil {
			return nil, err
		}
	}
	ids := make([]int64, 0, len(accounts))
	balances := make([]core.O, 0, len(accounts))
	var total, income, expense, preferred int64
	for _, a := range accounts {
		var ok bool
		if total, ok = utils.AddInt64(total, a.Balance); !ok {
			return nil, errs.ErrNumericOverflow
		}
		ids = append(ids, a.AccountId)
		if a.AccountId == f.me.DefaultAccountId && !a.Hidden {
			preferred = a.AccountId
		}
		balances = append(balances, core.O{"id": idText(a.AccountId), "name": a.Name, "ownerId": idText(a.OwnerMemberId), "balance": a.Balance, "start": starts[a.AccountId],
			"appearance": models.FamilyIcon{Icon: a.Icon, Color: a.Color, Custom: a.FamilyCustomIcon},
			"type":       accountType(a), "hidden": a.Hidden, "billDay": a.FamilyBillDay, "cost": a.FamilyCost, "available": a.FamilyAvailable})
		if a.Extend != nil {
			item := balances[len(balances)-1]
			item["lastReconciledTime"], item["creditLimit"], item["dueDay"], item["group"] = a.Extend.LastReconciledTime, a.Extend.CreditCardLimit, a.Extend.FamilyDueDay, a.Extend.FamilyGroup
			if a.FamilyType == "securities" {
				item["trades"], item["tradeVersion"] = a.Extend.FamilyTrades, a.Extend.FamilyTradeVersion
			}
			item["plans"] = a.Extend.FamilyPlans
			item["limit"], item["plan"] = a.Extend.FamilyLimit, a.Extend.FamilyPlan
			item["schedules"], item["scheduleVersion"] = a.Extend.FamilySchedules, a.Extend.FamilyScheduleVersion
			if asset := a.Extend.FamilyAsset; asset != nil {
				item["sold"] = asset.Sold
				if f.me.Scope == "all" {
					item["asset"] = asset
				}
			}
		}
	}
	var rows []models.Transaction
	if len(ids) > 0 {
		query := f.sess.Where("uid=? AND deleted=? AND type<>?", f.me.FamilyId, false, models.TRANSACTION_DB_TYPE_MODIFY_BALANCE).In("account_id", ids)
		if !month.IsZero() {
			query = query.And("transaction_time>=? AND transaction_time<?", month.UnixMilli(), month.AddDate(0, 1, 0).UnixMilli())
		}
		err = query.OrderBy("transaction_time desc").Find(&rows)
		if err != nil {
			return nil, err
		}
	}
	var pictures []models.TransactionPictureInfo
	pictureMap := map[int64][]core.O{}
	if f.me.Scope == "all" {
		if err = f.sess.Where("uid=? AND deleted=? AND transaction_id>0", f.me.FamilyId, false).Find(&pictures); err != nil {
			return nil, err
		}
		for _, pic := range pictures {
			pictureMap[pic.TransactionId] = append(pictureMap[pic.TransactionId], core.O{"pictureId": idText(pic.PictureId), "extension": pic.PictureExtension})
		}
	}
	var links []models.TransactionTagIndex
	if f.me.Scope == "all" {
		if err = f.sess.Where("uid=? AND deleted=?", f.me.FamilyId, false).Find(&links); err != nil {
			return nil, err
		}
	}
	tags := map[int64][]string{}
	for _, link := range links {
		tags[link.TransactionId] = append(tags[link.TransactionId], idText(link.TagId))
	}
	var categories []models.TransactionCategory
	if err = f.sess.Where("uid=? AND deleted=?", f.me.FamilyId, false).OrderBy("display_order, category_id").Find(&categories); err != nil {
		return nil, err
	}
	names := make(map[int64]models.TransactionCategory)
	classes := make([]core.O, 0)
	for _, category := range categories {
		names[category.CategoryId] = category
		if f.me.Scope == "all" {
			classes = append(classes, core.O{"id": idText(category.CategoryId), "parentId": idText(category.ParentCategoryId), "name": category.Name,
				"appearance": models.FamilyIcon{Icon: category.Icon, Color: category.Color, Custom: category.FamilyCustomIcon},
				"type":       category.Type, "hidden": category.Hidden, "order": category.DisplayOrder, "group": category.FamilyGroup, "flow": category.FamilyFlow})
		}
	}
	icons := make(map[string]models.FamilyIcon)
	entries := make([]core.O, 0)
	for _, t := range rows {
		item := core.O{"time": utils.GetUnixTimeFromTransactionTime(t.TransactionTime), "accountId": idText(t.AccountId), "amount": t.Amount}
		switch t.Type {
		case models.TRANSACTION_DB_TYPE_TRANSFER_IN, models.TRANSACTION_DB_TYPE_TRANSFER_OUT:
			// A one-sided transfer exposes only the visible leg. Don't add any metadata.
			if _, visible := starts[t.RelatedAccountId]; !visible {
				item["kind"] = "out"
				if t.Type == models.TRANSACTION_DB_TYPE_TRANSFER_IN {
					item["kind"] = "in"
				}
				entries = append(entries, item)
				continue
			}
			if t.Type == models.TRANSACTION_DB_TYPE_TRANSFER_IN {
				continue
			}
			item["kind"], item["toId"] = "transfer", idText(t.RelatedAccountId)
		case models.TRANSACTION_DB_TYPE_INCOME:
			if t.FamilyDetails == nil || t.FamilyDetails.Effect == "" {
				var ok bool
				if income, ok = utils.AddInt64(income, t.Amount); !ok {
					return nil, errs.ErrNumericOverflow
				}
			}
			item["kind"] = "income"
		case models.TRANSACTION_DB_TYPE_EXPENSE:
			var ok bool
			if expense, ok = utils.AddInt64(expense, t.Amount); !ok {
				return nil, errs.ErrNumericOverflow
			}
			item["kind"], item["beneficiaryId"] = "expense", idText(t.BeneficiaryId)
		default:
			return nil, errs.ErrTransactionTypeInvalid
		}
		if t.FamilyRefundOf != 0 {
			var original models.Transaction
			ok, err := f.sess.ID(t.FamilyRefundOf).Where("uid=? AND deleted=?", f.me.FamilyId, false).Get(&original)
			if err != nil {
				return nil, err
			}
			if _, visible := starts[original.AccountId]; !ok || !visible {
				delete(item, "beneficiaryId")
				item["category"] = "退款"
				entries = append(entries, item)
				continue
			}
			item["refundOf"] = idText(t.FamilyRefundOf)
			t.CategoryId = original.CategoryId
		}
		if t.FamilyBatch != 0 {
			if f.me.Scope != "all" {
				delete(item, "beneficiaryId")
				item["category"] = "组合业务"
				if t.FamilyDetails != nil && t.FamilyDetails.Operation == "broker" {
					item["category"] = "投资核对"
					item["details"] = core.O{"effect": "profit", "verified": t.FamilyDetails.Verified}
				}
				entries = append(entries, item)
				continue
			}
			item["batch"] = idText(t.FamilyBatch)
		}
		if t.FamilyDetails != nil {
			if _, visible := starts[t.FamilyDetails.AssetId]; !visible {
				t.FamilyDetails.AssetId = 0
			}
			item["details"] = t.FamilyDetails
		}
		c := names[t.CategoryId]
		if f.me.Scope != "all" && (c.Icon != 0 || c.Color != "" || c.FamilyCustomIcon != "") {
			icons[idText(c.CategoryId)] = models.FamilyIcon{Icon: c.Icon, Color: c.Color, Custom: c.FamilyCustomIcon}
		}
		item["categoryId"], item["group"], item["flow"], item["parent"] = idText(t.CategoryId), c.FamilyGroup, c.FamilyFlow, names[c.ParentCategoryId].Name
		if pics := pictureMap[t.TransactionId]; len(pics) > 0 {
			item["pictures"] = pics
		}
		if t.GeoLatitude != 0 || t.GeoLongitude != 0 {
			item["geoLocation"] = core.O{"latitude": t.GeoLatitude, "longitude": t.GeoLongitude}
		}
		if t.HideAmount {
			item["hideAmount"] = true
		}
		if len(tags[t.TransactionId]) > 0 {
			item["tagIds"] = tags[t.TransactionId]
		}
		item["revision"] = t.FamilyRevision
		item["id"], item["comment"], item["category"] = idText(t.TransactionId), t.Comment, c.Name
		item["createdBy"], item["updatedBy"] = idText(t.CreatedByMemberId), idText(t.UpdatedByMemberId)
		entries = append(entries, item)
	}
	records := []models.FamilyRecord{}
	if f.me.Scope == "all" {
		if err = f.sess.Where("family_id=?", f.me.FamilyId).OrderBy("id desc").Find(&records); err != nil {
			return nil, err
		}
	}
	settlements := []models.FamilySplitBook{}
	if f.me.Scope == "all" && (f.me.Sharing || f.me.Admin) {
		if err = f.sess.Where("family_id=?", f.me.FamilyId).Find(&settlements); err != nil {
			return nil, err
		}
	}
	// Limited access only reveals real names on already-visible financial rows.
	visibleNames := map[string]bool{idText(f.me.MemberId): true}
	for _, a := range balances {
		if id, ok := a["ownerId"].(string); ok {
			visibleNames[id] = true
		}
	}
	for _, entry := range entries {
		if id, ok := entry["beneficiaryId"].(string); ok {
			visibleNames[id] = true
		}
	}
	people := make([]core.O, 0, len(members))
	for _, m := range members {
		person := core.O{"id": idText(m.MemberId), "name": m.Name}
		if f.me.Scope == "all" || visibleNames[idText(m.MemberId)] {
			person["realName"] = m.RealName
		}
		if f.me.Admin {
			person["access"] = core.O{"sharing": m.Sharing, "inventory": m.Inventory, "linked": m.Uid != nil, "scope": m.Scope, "readOnly": m.ReadOnly, "disabled": m.Disabled, "accountIds": m.AccountIds}
		}
		people = append(people, person)
	}
	return core.O{"settlements": settlements, "records": records, "joined": true, "me": idText(f.me.MemberId), "admin": f.me.Admin, "scope": f.me.Scope, "readOnly": f.me.ReadOnly,
		"categoryIcons": icons, "defaultAccountId": idText(preferred), "members": people, "accounts": balances, "balance": total, "income": income, "expense": expense, "entries": entries, "classes": classes}, nil
}

func (f *FamilySession) AddAccount(req models.FamilyAccountRequest) (any, error) {
	return f.addAccount(req, "", 0)
}

func (f *FamilySession) addAccount(req models.FamilyAccountRequest, code string, order int32) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	if req.OwnerId != 0 {
		if _, err := f.member(req.OwnerId); err != nil {
			return nil, err
		}
	}
	now := time.Now().In(familyZone)
	if req.OpeningDate == "" {
		req.OpeningDate = now.Format(time.DateOnly)
	}
	start, err := familyTime(time.DateOnly, req.OpeningDate)
	if err != nil {
		return nil, err
	}
	a := models.Account{Uid: f.me.FamilyId, AccountId: uuid.Container.GenerateUuid(uuid.UUID_TYPE_ACCOUNT), OwnerMemberId: req.OwnerId,
		Category: models.ACCOUNT_CATEGORY_CASH, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: strings.TrimSpace(req.Name), Currency: "CNY", CreatedUnixTime: now.Unix(), UpdatedUnixTime: now.Unix()}
	if (req.AccountType == "credit") != (req.BillDay > 0) || (req.Cost > 0 && req.AccountType != "property") || (req.Available && req.AccountType != "fund") {
		return nil, errs.ErrParameterInvalid
	}
	a.FamilyType, a.FamilyBillDay, a.FamilyCost, a.FamilyAvailable = req.AccountType, req.BillDay, req.Cost, req.Available
	if err := setFamilyIcon(req.Appearance, &a.Icon, &a.Color, &a.FamilyCustomIcon); err != nil {
		return nil, err
	}
	if req.Limit != nil && (req.AccountType != "fund" || req.Available || *req.Limit > req.Opening) {
		return nil, errs.ErrParameterInvalid
	}
	allPlans := req.Plans
	if req.Plan != nil {
		allPlans = append(allPlans, *req.Plan)
	}
	unplanned := req.Opening
	for _, p := range allPlans {
		unplanned -= p.Principal
		if _, err := time.Parse("2006-01", p.Bill); err != nil || p.Bill < req.OpeningDate[:7] || req.AccountType != "credit" || unplanned < 0 || p.Principal < int64(p.Periods) {
			return nil, errs.ErrParameterInvalid
		}
	}
	if req.AccountType != "credit" && (req.CreditLimit != nil || req.DueDay > 0) {
		return nil, errs.ErrParameterInvalid
	}
	a.DisplayOrder = order
	if code != "" || len(allPlans) > 0 || req.Limit != nil || req.Group != "" || req.CreditLimit != nil || req.DueDay > 0 {
		a.Extend = &models.AccountExtend{FamilyOpeningCode: code, FamilyLimit: req.Limit, FamilyPlan: req.Plan, FamilyPlans: req.Plans,
			FamilyGroup: strings.TrimSpace(req.Group), CreditCardLimit: req.CreditLimit, FamilyDueDay: req.DueDay}
	}
	switch req.AccountType {
	case "credit":
		a.Category = models.ACCOUNT_CATEGORY_CREDIT_CARD
	case "loan", "margin", "payable":
		a.Category = models.ACCOUNT_CATEGORY_DEBT
	case "fund", "securities":
		a.Category = models.ACCOUNT_CATEGORY_INVESTMENT
	case "fixed":
		a.Category = models.ACCOUNT_CATEGORY_CERTIFICATE_OF_DEPOSIT
	case "bank":
		a.Category = models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT
	case "wallet":
		a.Category = models.ACCOUNT_CATEGORY_VIRTUAL
	case "receivable":
		a.Category = models.ACCOUNT_CATEGORY_RECEIVABLES
	}
	if a.Category.IsLiability() {
		req.Opening = -req.Opening
	}
	if a.AccountId <= 0 {
		return nil, errs.ErrSystemIsBusy
	}
	if _, err := f.sess.Insert(&a); err != nil {
		return nil, err
	}
	opening := models.Transaction{Type: models.TRANSACTION_DB_TYPE_MODIFY_BALANCE, AccountId: a.AccountId, Amount: req.Opening}
	if err := f.post(&opening, start.Unix()); err != nil {
		return nil, err
	}
	return idText(a.AccountId), nil
}

// Reuse the original ledger's category checks, paired transfers and balance updates
// inside the same transaction as the permission check.
func (f *FamilySession) post(t *models.Transaction, unixTime int64) error {
	if err := Transactions.isAccountIdValid(t); err != nil {
		return err
	}
	t.Uid = f.me.FamilyId
	t.CreatedByMemberId, t.UpdatedByMemberId = f.me.MemberId, f.me.MemberId
	t.CreatedUnixTime = time.Now().Unix()
	t.UpdatedUnixTime = t.CreatedUnixTime
	t.TransactionTime, t.TimezoneUtcOffset = utils.GetMinTransactionTimeFromUnixTime(unixTime), 480
	// Reserve the next millisecond before validating against an opening
	// balance posted in this same second. A transfer occupies two slots.
	var last models.Transaction
	found, err := f.sess.Where("uid=? AND transaction_time BETWEEN ? AND ?", t.Uid, t.TransactionTime, utils.GetMaxTransactionTimeFromUnixTime(unixTime)).
		OrderBy("transaction_time desc").Limit(1).Get(&last)
	if err != nil {
		return err
	}
	if found {
		t.TransactionTime = last.TransactionTime + 1
		if utils.GetUnixTimeFromTransactionTime(t.TransactionTime) != unixTime {
			return errs.ErrTooMuchTransactionInOneSecond
		}
	}
	t.TransactionId = uuid.Container.GenerateUuid(uuid.UUID_TYPE_TRANSACTION)
	if t.Type == models.TRANSACTION_DB_TYPE_TRANSFER_OUT {
		t.RelatedId = uuid.Container.GenerateUuid(uuid.UUID_TYPE_TRANSACTION)
		if t.RelatedId <= 0 {
			return errs.ErrSystemIsBusy
		}
	}
	if t.TransactionId <= 0 {
		return errs.ErrSystemIsBusy
	}
	return Transactions.doCreateTransaction(f.ctx, f.db, f.sess, t, nil, nil, nil, nil)
}

func (f *FamilySession) category(kind models.TransactionDbType, name string) (int64, error) {
	typ, parent := models.CATEGORY_TYPE_EXPENSE, "支出"
	if kind == models.TRANSACTION_DB_TYPE_INCOME {
		typ, parent = models.CATEGORY_TYPE_INCOME, "收入"
	} else if kind == models.TRANSACTION_DB_TYPE_TRANSFER_OUT {
		typ, parent = models.CATEGORY_TYPE_TRANSFER, "转账"
	}
	var parentId int64
	for _, label := range []string{parent, strings.TrimSpace(name)} {
		var category models.TransactionCategory
		found, err := f.sess.Where("uid=? AND type=? AND parent_category_id=? AND name=? AND deleted=?", f.me.FamilyId, typ, parentId, label, false).Get(&category)
		if err != nil {
			return 0, err
		}
		// Only the founder (also during initial seeding) can add a category by name.
		if f.me.MemberId != 0 && !f.me.Admin && (!found || category.Hidden) {
			return 0, errFamilyDenied
		}
		if !found {
			now := time.Now().Unix()
			category = models.TransactionCategory{Uid: f.me.FamilyId, CategoryId: uuid.Container.GenerateUuid(uuid.UUID_TYPE_CATEGORY), Type: typ,
				ParentCategoryId: parentId, Name: label, CreatedUnixTime: now, UpdatedUnixTime: now}
			if category.CategoryId <= 0 {
				return 0, errs.ErrSystemIsBusy
			}
			if _, err = f.sess.Insert(&category); err != nil {
				return 0, err
			}
		}
		parentId = category.CategoryId
	}
	return parentId, nil
}

func (f *FamilySession) fillEntry(t *models.Transaction, req models.FamilyEntryRequest) error {
	// Only move an existing entry if the displayed minute actually changed.
	// Otherwise keep its second and its ordering within that second intact.
	now := time.Now().In(familyZone)
	if t.TransactionId == 0 {
		t.TransactionTime = utils.GetMinTransactionTimeFromUnixTime(now.Unix())
	}
	original := time.UnixMilli(t.TransactionTime).In(familyZone)
	if req.OccurredAt != "" && req.OccurredAt != original.Format(familyMinute) {
		at, err := familyTime(familyMinute, req.OccurredAt)
		if err != nil {
			return err
		}
		t.TransactionTime = at.UnixMilli()
	}
	if err := f.canWrite(req.AccountId, req.ToId, utils.GetUnixTimeFromTransactionTime(t.TransactionTime)); err != nil {
		return err
	}
	if err := f.checkAssetEntry(t, req); err != nil {
		return err
	}
	if req.AccountId == req.ToId || (req.Kind == "transfer") != (req.ToId != 0) || (req.Kind != "expense" && req.BeneficiaryId != 0) {
		return errs.ErrParameterInvalid
	}
	if req.BeneficiaryId > 0 {
		if _, err := f.member(req.BeneficiaryId); err != nil {
			return err
		}
	}
	var kind models.TransactionDbType
	switch req.Kind {
	case "income":
		kind = models.TRANSACTION_DB_TYPE_INCOME
	case "expense":
		kind = models.TRANSACTION_DB_TYPE_EXPENSE
	case "transfer":
		kind = models.TRANSACTION_DB_TYPE_TRANSFER_OUT
	default:
		return errs.ErrParameterInvalid
	}
	if t.TransactionId != 0 && t.Type != kind {
		return errs.ErrTransactionTypeInvalid
	}
	t.Type, t.AccountId, t.Amount = kind, req.AccountId, req.Amount
	if req.Location != nil {
		if req.Location.Latitude < -90 || req.Location.Latitude > 90 || req.Location.Longitude < -180 || req.Location.Longitude > 180 {
			return errs.ErrParameterInvalid
		}
		t.GeoLongitude, t.GeoLatitude = req.Location.Longitude, req.Location.Latitude
	}
	t.HideAmount = req.HideAmount
	t.Comment, t.BeneficiaryId = req.Comment, req.BeneficiaryId
	if kind == models.TRANSACTION_DB_TYPE_TRANSFER_OUT {
		t.RelatedAccountId, t.RelatedAccountAmount = req.ToId, req.Amount
	}
	return f.applyDetails(t, req)
}

func (f *FamilySession) AddEntry(req models.FamilyEntryRequest) (any, error) {
	var t models.Transaction
	if err := f.fillEntry(&t, req); err != nil {
		return nil, err
	}
	if err := f.post(&t, utils.GetUnixTimeFromTransactionTime(t.TransactionTime)); err != nil {
		return nil, err
	}
	if err := f.replacePictures(&t, req.PictureIds); err != nil {
		return nil, err
	}
	if err := f.replaceTags(&t, req.TagIds); err != nil {
		return nil, err
	}
	return idText(t.TransactionId), nil
}

func (f *FamilySession) editableEntry(id int64) (*models.Transaction, error) {
	var t models.Transaction
	found, err := f.sess.Where("uid=? AND transaction_id=? AND deleted=?", f.me.FamilyId, id, false).Get(&t)
	if err != nil {
		return nil, err
	}
	if !found || (t.FamilyDetails != nil && t.FamilyDetails.Operation != "") || (t.Type != models.TRANSACTION_DB_TYPE_INCOME && t.Type != models.TRANSACTION_DB_TYPE_EXPENSE && t.Type != models.TRANSACTION_DB_TYPE_TRANSFER_OUT) {
		return nil, errFamilyDenied
	}
	if err = f.canWrite(t.AccountId, t.RelatedAccountId, utils.GetUnixTimeFromTransactionTime(t.TransactionTime)); err != nil {
		return nil, err
	}
	if t.FamilyDetails != nil && t.FamilyDetails.Effect == "value" {
		a, err := f.account(t.AccountId)
		if err != nil {
			return nil, err
		}
		if a.Extend != nil && a.Extend.FamilyAsset != nil && a.Extend.FamilyAsset.Sold != "" {
			return nil, errFamilyAsset
		}
	}
	return &t, nil
}

// A stale or invalid row rolls back the whole selection in WithFamily.
func (f *FamilySession) BulkEdit(req models.FamilyBulkEditRequest) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	for _, row := range req.Entries {
		if _, err := f.EditEntry(row); err != nil {
			return nil, err
		}
	}
	return true, nil
}

func (f *FamilySession) EditEntry(req models.FamilyEditRequest) (any, error) {
	t, err := f.editableEntry(req.Id)
	if err != nil {
		return nil, err
	}
	if *req.Revision != t.FamilyRevision {
		return nil, errFamilyConflict
	}
	if t.FamilyBatch != 0 || (t.FamilyDetails != nil && t.FamilyDetails.FeeFor != "" && (req.AccountId != t.AccountId || t.FamilyDetails.FeeFor != req.FeeFor)) {
		return nil, errFamilyDenied
	}
	if err = f.fillEntry(t, req.FamilyEntryRequest); err != nil {
		return nil, err
	}
	if err = f.replacePictures(t, req.PictureIds); err != nil {
		return nil, err
	}
	if err = f.replaceTags(t, req.TagIds); err != nil {
		return nil, err
	}
	return f.updateEntry(t)
}

func (f *FamilySession) ChangeCategory(req models.FamilyCategoryRequest) (any, error) {
	t, err := f.editableEntry(req.Id)
	if err != nil {
		return nil, err
	}
	if t.FamilyBatch != 0 || t.FamilyRefundOf != 0 {
		return nil, errFamilyDenied
	}
	if err = f.checkRefunds(t, false); err != nil {
		return nil, err
	}
	t.CategoryId, err = f.category(t.Type, req.Category)
	if err != nil {
		return nil, err
	}
	return f.updateEntry(t)
}

func (f *FamilySession) updateEntry(t *models.Transaction) (any, error) {
	t.UpdatedByMemberId = f.me.MemberId
	t.FamilyRevision++
	err := Transactions.modifyTransaction(f.ctx, f.sess, t, false, 0, nil, nil, nil, nil)
	return true, err
}

func (f *FamilySession) replaceTags(t *models.Transaction, ids []string) error {
	if ids == nil {
		return nil
	}
	if f.me.Scope != "all" {
		if len(ids) > 0 {
			return errFamilyDenied
		}
		return nil
	}
	var current []models.TransactionTagIndex
	if err := f.sess.Where("uid=? AND transaction_id=? AND deleted=?", f.me.FamilyId, t.TransactionId, false).Find(&current); err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, link := range current {
		if slices.Contains(ids, idText(link.TagId)) {
			continue
		}
		link.Deleted, link.DeletedUnixTime = true, now
		if _, err := f.sess.ID(link.TagIndexId).Cols("deleted", "deleted_unix_time").Update(&link); err != nil {
			return err
		}
	}
	for _, id := range ids {
		tag, err := strconv.ParseInt(id, 10, 64)
		if err != nil || tag <= 0 || idText(tag) != id {
			return errs.ErrParameterInvalid
		}
		if slices.ContainsFunc(current, func(link models.TransactionTagIndex) bool { return link.TagId == tag }) {
			continue
		}
		link := models.TransactionTagIndex{TagIndexId: uuid.Container.GenerateUuid(uuid.UUID_TYPE_TAG_INDEX), Uid: f.me.FamilyId, TransactionId: t.TransactionId, TransactionTime: t.TransactionTime, TagId: tag, CreatedUnixTime: now, UpdatedUnixTime: now}
		if link.TagIndexId <= 0 {
			return errs.ErrSystemIsBusy
		}
		if err = Transactions.isTagsValid(f.sess, f.me.FamilyId, []*models.TransactionTagIndex{&link}, []int64{tag}); err != nil {
			return err
		}
		if _, err = f.sess.Insert(&link); err != nil {
			return err
		}
		current = append(current, link)
	}
	return nil
}

func (f *FamilySession) replacePictures(t *models.Transaction, ids []string) error {
	if ids == nil {
		return nil
	}
	if f.me.Scope != "all" {
		if len(ids) > 0 {
			return errFamilyDenied
		}
		return nil
	}
	var current []models.TransactionPictureInfo
	if err := f.sess.Where("uid=? AND transaction_id=? AND deleted=?", f.me.FamilyId, t.TransactionId, false).Find(&current); err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, pic := range current {
		if slices.Contains(ids, idText(pic.PictureId)) {
			continue
		}
		pic.Deleted, pic.DeletedUnixTime = true, now
		if _, err := f.sess.ID(pic.PictureId).Cols("deleted", "deleted_unix_time").Update(&pic); err != nil {
			return err
		}
	}
	for _, id := range ids {
		picture, err := strconv.ParseInt(id, 10, 64)
		if err != nil || picture <= 0 || idText(picture) != id {
			return errs.ErrParameterInvalid
		}
		if slices.ContainsFunc(current, func(pic models.TransactionPictureInfo) bool { return pic.PictureId == picture }) {
			continue
		}
		changed, err := f.sess.ID(picture).Where("uid=? AND deleted=? AND transaction_id=0", f.me.FamilyId, false).Cols("transaction_id", "updated_unix_time").Update(&models.TransactionPictureInfo{TransactionId: t.TransactionId, UpdatedUnixTime: now})
		if err != nil {
			return err
		}
		if changed != 1 {
			return errFamilyDenied
		}
	}
	return nil
}

func (f *FamilySession) Reconcile(req models.AccountUpdateLastReconciledTimeRequest) (any, error) {
	if err := f.canWrite(req.Id, 0, req.LastReconciledTime); err != nil {
		return nil, err
	}
	a, err := f.account(req.Id)
	if err != nil {
		return nil, err
	}
	if a.Extend == nil {
		a.Extend = &models.AccountExtend{}
	}
	if req.LastReconciledTime > time.Now().Unix() || (a.Extend.LastReconciledTime != nil && req.LastReconciledTime < *a.Extend.LastReconciledTime) {
		return nil, errs.ErrDateRangeInvalid
	}
	a.Extend.LastReconciledTime = &req.LastReconciledTime
	_, err = f.sess.ID(req.Id).Cols("extend").Update(a)
	return true, err
}

func (f *FamilySession) SortClasses(req models.TransactionCategoryMoveRequest) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	for _, line := range req.NewDisplayOrders {
		if line == nil || line.Id <= 0 || line.DisplayOrder < 0 {
			return nil, errs.ErrParameterInvalid
		}
		var c models.TransactionCategory
		ok, err := f.sess.ID(line.Id).Where("uid=? AND deleted=?", f.me.FamilyId, false).Get(&c)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errFamilyDenied
		}
		c.DisplayOrder = line.DisplayOrder
		if _, err = f.sess.ID(c.CategoryId).Cols("display_order").Update(&c); err != nil {
			return nil, err
		}
	}
	return true, nil
}

func (f *FamilySession) SortAccounts(req models.AccountMoveRequest) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	for _, line := range req.NewDisplayOrders {
		if line == nil || line.Id <= 0 || line.DisplayOrder < 0 {
			return nil, errs.ErrParameterInvalid
		}
		a, err := f.account(line.Id)
		if err != nil {
			return nil, err
		}
		a.DisplayOrder = line.DisplayOrder
		if _, err = f.sess.ID(a.AccountId).Cols("display_order").Update(a); err != nil {
			return nil, err
		}
	}
	return true, nil
}

// Postings is one atomic save for ordinary transactions, including CSV preview
// confirmations. A retried client submission returns its first set of IDs.
func (f *FamilySession) Postings(req models.FamilyImportRequest) (any, error) {
	if f.me.MemberId == 0 || f.me.ReadOnly {
		return nil, errFamilyDenied
	}
	var saved models.FamilyPosting
	found, err := f.sess.Where("family_id=? AND member_id=? AND client_id=?", f.me.FamilyId, f.me.MemberId, req.ClientId).Get(&saved)
	if err != nil {
		return nil, err
	}
	if found {
		for _, id := range saved.Entries {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil {
				return nil, err
			}
			if _, err = f.editableEntry(n); err != nil {
				return nil, err
			}
		}
		return saved.Entries, nil
	}
	saved = models.FamilyPosting{Id: uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY), FamilyId: f.me.FamilyId, MemberId: f.me.MemberId, ClientId: req.ClientId}
	if saved.Id <= 0 {
		return nil, errs.ErrSystemIsBusy
	}
	if req.BatchTotal != 0 {
		if len(req.Entries) < 2 || len(req.Entries) > 8 {
			return nil, errs.ErrParameterInvalid
		}
		batch := models.FamilyBatchRequest{Total: req.BatchTotal}
		for _, entry := range req.Entries {
			batch.Entries = append(batch.Entries, models.FamilyBatchItem{FamilyEntryRequest: entry})
		}
		if _, err := f.batch(batch, &saved); err != nil {
			return nil, err
		}
	} else {
		for _, entry := range req.Entries {
			id, err := f.AddEntry(entry)
			if err != nil {
				return nil, err
			}
			saved.Entries = append(saved.Entries, id.(string))
		}
	}
	_, err = f.sess.Insert(&saved)
	return saved.Entries, err
}

// Recurring household entries re-check the editor's current permission at execution.
func postFamilyTemplate(c core.Context, template *models.TransactionTemplate, t *models.Transaction, tags []int64) error {
	when := time.UnixMilli(t.TransactionTime).In(familyZone).Format(familyMinute)
	r := models.FamilyEntryRequest{OccurredAt: when, CategoryId: t.CategoryId, AccountId: t.AccountId, ToId: t.RelatedAccountId,
		Amount: t.Amount, HideAmount: t.HideAmount, Comment: t.Comment}
	switch t.Type {
	case models.TRANSACTION_DB_TYPE_EXPENSE:
		r.Kind = "expense"
	case models.TRANSACTION_DB_TYPE_TRANSFER_OUT:
		r.Kind = "transfer"
	default:
		r.Kind = "income"
	}
	for _, tag := range tags {
		r.TagIds = append(r.TagIds, idText(tag))
	}
	req := models.FamilyImportRequest{ClientId: "scheduled/" + idText(template.TemplateId) + "/" + when, Entries: []models.FamilyEntryRequest{r}}
	_, err := WithFamily(c, template.FamilyAuthor, req, func(f *FamilySession, v models.FamilyImportRequest) (any, error) {
		if f.me.FamilyId != t.Uid || f.me.Scope != "all" || f.me.ReadOnly {
			return nil, errFamilyDenied
		}
		var current models.TransactionTemplate
		ok, err := f.sess.Where("template_id=? AND uid=? AND deleted=? AND hidden=? AND updated_unix_time=? AND family_author=?", template.TemplateId, t.Uid, false, false, template.UpdatedUnixTime, template.FamilyAuthor).Get(&current)
		if err != nil {
			return nil, err
		}
		if !ok || current.ScheduledFrequencyType == models.TRANSACTION_SCHEDULE_FREQUENCY_TYPE_DISABLED {
			return nil, errFamilyDenied
		}
		return f.Postings(v)
	})
	return err
}
