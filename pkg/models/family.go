package models

import "encoding/json/v2"

// FamilyId is a book key, never a login uid. Only members with a login have a Uid.
type FamilyMember struct {
	Inventory        bool
	Sharing          bool
	MemberId         int64  `xorm:"PK"`
	FamilyId         int64  `xorm:"UNIQUE(family_name) NOT NULL"`
	Name             string `xorm:"VARCHAR(32) UNIQUE(family_name) NOT NULL"`
	RealName         string `xorm:"VARCHAR(32) NOT NULL DEFAULT ''"`
	Uid              *int64 `xorm:"UNIQUE"`
	Admin            bool
	Scope            string
	AccountIds       []string `xorm:"TEXT"`
	ReadOnly         bool
	Disabled         bool
	InviteHash       string `xorm:"VARCHAR(64)"`
	InviteUntil      int64
	DefaultAccountId int64
	ThemeColor       string `xorm:"VARCHAR(7)"`
}

type FamilyPreferenceRequest struct {
	AccountId int64 `json:"accountId,string" binding:"min=0"`
}

type FamilyNameRequest struct {
	Name string `json:"name" binding:"required,notBlank,max=32"`
}

type FamilyAccess struct {
	Inventory  bool     `json:"inventory"`
	Sharing    bool     `json:"sharing"`
	Scope      string   `json:"scope" binding:"required,oneof=none all own selected"`
	AccountIds []string `json:"accountIds" binding:"max=500,dive,numeric"`
	ReadOnly   bool     `json:"readOnly"`
	Disabled   bool     `json:"disabled"`
}

type FamilyRealNameRequest struct {
	FamilyMemberIdRequest
	RealName string `json:"realName" binding:"required,notBlank,max=32"`
}

type FamilyMemberRequest struct {
	RealName string `json:"realName" binding:"max=32"`
	FamilyNameRequest
	FamilyAccess
}

type FamilyMemberIdRequest struct {
	MemberId int64 `json:"memberId,string" binding:"min=1"`
}

type FamilyPermissionRequest struct {
	Name string `json:"name" binding:"max=32"`
	FamilyMemberIdRequest
	FamilyAccess
}

type FamilyJoinRequest struct {
	Code string `json:"code" binding:"required,max=64"`
}

type FamilyBookRequest struct {
	Month string `form:"month"`
}

type FamilyOpeningPlan struct {
	Principal int64  `json:"principal" binding:"min=1,max=999999999999999"`
	Periods   int    `json:"periods" binding:"min=1,max=600"`
	Bill      string `json:"bill" binding:"required"`
}

type FamilyIcon struct {
	Icon   int64  `json:"icon,string" binding:"min=0,max=9999"`
	Color  string `json:"color" binding:"omitempty,len=6,validHexRGBColor"`
	Custom string `json:"custom,omitempty" binding:"max=65536"`
}

type FamilyAccountRequest struct {
	Group       string              `json:"group" binding:"max=32"`
	CreditLimit *int64              `json:"creditLimit" binding:"omitempty,min=0,max=999999999999999"`
	DueDay      int                 `json:"dueDay" binding:"min=0,max=31"`
	Plans       []FamilyOpeningPlan `json:"plans" binding:"max=60,dive"`
	Appearance  *FamilyIcon         `json:"appearance"`
	Limit       *int64              `json:"limit" binding:"omitempty,min=0,max=999999999999999"`
	Plan        *FamilyOpeningPlan  `json:"plan"`
	OpeningDate string              `json:"openingDate"`
	AccountType string              `json:"accountType" binding:"omitempty,oneof=cash bank wallet fixed fund securities restricted receivable property credit loan margin payable"`
	BillDay     int                 `json:"billDay" binding:"min=0,max=31"`
	Cost        int64               `json:"cost" binding:"min=0,max=999999999999999"`
	Available   bool                `json:"available"`
	FamilyNameRequest
	OwnerId int64 `json:"ownerId,string" binding:"min=0"`
	Opening int64 `json:"opening" binding:"min=0,max=999999999999999"`
}

type FamilyAccountUpdate struct {
	OwnerId     *int64 `json:"ownerId,string" binding:"omitempty,min=0"`
	Group       string `json:"group" binding:"max=32"`
	CreditLimit *int64 `json:"creditLimit" binding:"omitempty,min=0,max=999999999999999"`
	DueDay      int    `json:"dueDay" binding:"min=0,max=31"`

	Appearance *FamilyIcon `json:"appearance"`
	FamilyNameRequest
	Limit     *int64 `json:"limit" binding:"omitempty,min=0,max=999999999999999"`
	Id        int64  `json:"id,string" binding:"min=1"`
	Hidden    bool   `json:"hidden"`
	Available bool   `json:"available"`
}

type FamilyClassRequest struct {
	Appearance *FamilyIcon             `json:"appearance"`
	Id         int64                   `json:"id,string" binding:"min=0"`
	ParentId   int64                   `json:"parentId,string" binding:"min=0"`
	Type       TransactionCategoryType `json:"type" binding:"min=1,max=3"`
	FamilyNameRequest
	Hidden bool   `json:"hidden"`
	Remove bool   `json:"remove"`
	Order  int32  `json:"order" binding:"min=0"`
	Group  string `json:"group" binding:"omitempty,oneof=稳定收入 偶发收入 固定支出 日常支出 偶发支出"`
	Flow   string `json:"flow" binding:"omitempty,oneof=日常生活 投资理财 借贷 大额资产 往来 其他资金调拨 待核对"`
}

type FamilyDetails struct {
	Contact     string           `json:"contact,omitempty" binding:"max=64"`
	Event       string           `json:"event,omitempty" binding:"max=64"`
	PostingDate string           `json:"postingDate,omitempty" binding:"omitempty,datetime=2006-01-02"`
	Broker      *FamilyBroker    `json:"broker,omitempty"`
	AssetId     int64            `json:"assetId,string,omitempty" binding:"min=0"`
	Operation   string           `json:"operation,omitempty" binding:"len=0"`
	FeeFor      string           `json:"feeFor,omitempty" binding:"max=40"`
	Effect      string           `json:"effect,omitempty" binding:"omitempty,oneof=refund claim profit value"`
	Year        int              `json:"year,omitempty" binding:"omitempty,min=1970,max=9999"`
	Periods     int              `json:"periods,omitempty" binding:"min=0,max=600"`
	Bill        string           `json:"bill,omitempty"`
	Holdings    map[string]int64 `json:"holdings,omitempty" binding:"max=5,dive,keys,oneof=证券现金 股票 ETF 逆回购 其他投资,endkeys,min=0,max=999999999999999"`
	Verified    *int64           `json:"verified,omitempty" binding:"omitempty,min=0,max=999999999999999"`
}

func (d *FamilyDetails) FromDB(data []byte) error { return json.Unmarshal(data, d) }
func (d *FamilyDetails) ToDB() ([]byte, error)    { return json.Marshal(d) }

type FamilyPosting struct {
	Id       int64    `xorm:"PK"`
	FamilyId int64    `xorm:"UNIQUE(family_submission)"`
	MemberId int64    `xorm:"UNIQUE(family_submission)"`
	ClientId string   `xorm:"UNIQUE(family_submission) VARCHAR(96)"`
	Entries  []string `xorm:"TEXT"`
}
type FamilyImportRequest struct {
	BatchTotal int64                `json:"batchTotal" binding:"min=0,max=999999999999999"`
	ClientId   string               `json:"clientId" binding:"required,max=96"`
	Entries    []FamilyEntryRequest `json:"entries" binding:"min=1,max=2000,dive"`
}
type FamilyEntryRequest struct {
	Location *TransactionGeoLocationRequest `json:"geoLocation"`

	PictureIds []string `json:"pictureIds" binding:"max=10,dive,numeric"`
	HideAmount bool     `json:"hideAmount"`

	TagIds []string `json:"tagIds" binding:"max=10,dive,numeric"`
	FamilyDetails
	RefundOf      int64  `json:"refundOf,string" binding:"min=0"`
	CategoryId    int64  `json:"categoryId,string" binding:"min=0"`
	OccurredAt    string `json:"occurredAt"`
	Kind          string `json:"kind" binding:"required,oneof=expense income transfer"`
	AccountId     int64  `json:"accountId,string" binding:"min=1"`
	ToId          int64  `json:"toId,string" binding:"min=0"`
	Amount        int64  `json:"amount" binding:"min=-999999999999999,max=999999999999999"`
	BeneficiaryId int64  `json:"beneficiaryId,string" binding:"min=-1"` // -1 shared, 0 unassigned
	Category      string `json:"category" binding:"required,notBlank,max=64"`
	Comment       string `json:"comment" binding:"max=255"`
}

type FamilyBulkEditRequest struct {
	Entries []FamilyEditRequest `json:"entries" binding:"min=1,max=5000,dive"`
}

type FamilyEditRequest struct {
	FamilyEntryRequest
	Id       int64  `json:"id,string" binding:"min=1"`
	Revision *int64 `json:"revision" binding:"required,min=0"`
}

type FamilyCategoryRequest struct {
	Id       int64  `json:"id,string" binding:"min=1"`
	Category string `json:"category" binding:"required,notBlank,max=64"`
}

type FamilyBatchRequest struct {
	Removed []FamilyRemoveRequest `json:"removed" binding:"max=6,dive"`
	Total   int64                 `json:"total" binding:"min=1,max=999999999999999"`
	Entries []FamilyBatchItem     `json:"entries" binding:"min=2,max=8,dive"`
}

type FamilyBatchItem struct {
	FamilyEntryRequest
	Id       int64 `json:"id,string" binding:"min=0"`
	Revision int64 `json:"revision" binding:"min=0"`
}

type FamilyRemoveRequest struct {
	Id       int64  `json:"id,string" binding:"min=1"`
	Revision *int64 `json:"revision" binding:"required,min=0"`
}

type FamilyInstallment struct {
	Month     string `json:"month" binding:"required"`
	Principal int64  `json:"principal" binding:"min=1,max=999999999999999"`
	Fee       *int64 `json:"fee" binding:"omitempty,min=0,max=999999999999999"`
	Paid      int64  `json:"paid" binding:"min=0,max=999999999999999"`
}

type FamilyScheduleRequest struct {
	AccountId int64               `json:"accountId,string" binding:"min=1"`
	Source    string              `json:"source" binding:"required,max=20"`
	Revision  int64               `json:"revision" binding:"min=0"`
	Lines     []FamilyInstallment `json:"lines" binding:"max=600,dive"`
}

type FamilyAssetLeg struct {
	AccountId int64 `json:"accountId,string" binding:"min=1"`
	Amount    int64 `json:"amount" binding:"min=1,max=999999999999999"`
}
type FamilyAsset struct {
	AdditionalLoans []string         `json:"additionalLoans,omitempty"`
	Price           int64            `json:"price"`
	LoanId          int64            `json:"loanId,string"`
	Bought          string           `json:"bought,omitempty"`
	Borrowed        int64            `json:"borrowed"`
	Sold            string           `json:"sold,omitempty"`
	Method          string           `json:"method,omitempty"`
	Proceeds        int64            `json:"proceeds"`
	Fee             int64            `json:"fee"`
	Fees            []FamilyAssetFee `json:"fees,omitempty"`
	Repaid          int64            `json:"repaid"`
	Revision        int64            `json:"revision"`
}

type FamilyAssetRequest struct {
	Other      []FamilyAssetLeg `json:"other" binding:"max=20,dive"`
	Id         int64            `json:"id,string" binding:"min=0"`
	Name       string           `json:"name" binding:"max=32"`
	OwnerId    int64            `json:"ownerId,string" binding:"min=0"`
	Expected   int64            `json:"expected" binding:"min=0,max=999999999999999"`
	Revision   int64            `json:"revision" binding:"min=0"`
	Action     string           `json:"action" binding:"required,oneof=profile buy sell undo"`
	OccurredAt string           `json:"occurredAt"`
	BankId     int64            `json:"bankId,string" binding:"min=0"`
	LoanId     int64            `json:"loanId,string" binding:"min=0"`
	Price      int64            `json:"price" binding:"min=0,max=999999999999999"`
	Principal  int64            `json:"principal" binding:"min=0,max=999999999999999"`
	Method     string           `json:"method" binding:"omitempty,oneof=出售 赠与 报废 其他处置"`
	Fees       []FamilyAssetFee `json:"fees" binding:"max=30,dive"`
}

type FamilyAssetFee struct {
	Name   string `json:"name" binding:"required,notBlank,max=64"`
	Amount int64  `json:"amount" binding:"min=1,max=999999999999999"`
}

type FamilySplitRefundRequest struct {
	Id         int64            `json:"id,string" binding:"min=1"`
	Revision   int64            `json:"revision" binding:"min=0"`
	OccurredAt string           `json:"occurredAt" binding:"required"`
	Amounts    map[string]int64 `json:"amounts" binding:"min=1,max=8,dive,min=0,max=999999999999999"`
	Total      int64            `json:"total" binding:"min=1,max=999999999999999"`
}
