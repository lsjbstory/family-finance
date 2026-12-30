package models

import "encoding/json/v2"

// Empty buyer means unknown. An empty user list means shared use.
type StockAssignment struct {
	Buyer string   `json:"buyer" binding:"omitempty,numeric"`
	Users []string `json:"users" binding:"max=100,dive,numeric"`
}

func (a *StockAssignment) FromDB(data []byte) error {
	if len(data) == 0 {
		*a = StockAssignment{}
		return nil
	}
	return json.Unmarshal(data, a)
}
func (a *StockAssignment) ToDB() ([]byte, error) { return json.Marshal(a) }

type FamilyStock struct {
	Assignment StockAssignment `xorm:"TEXT" json:"assignment,omitempty"`
	Id         int64           `xorm:"PK" json:"id,string"`
	FamilyId   int64           `xorm:"INDEX" json:"-"`
	Revision   int64           `json:"revision"`
	Name       string          `json:"name"`
	Alias      string          `json:"alias"`
	Unit       string          `json:"unit"`
	Place      string          `json:"place"`
	State      string          `json:"state"`
	Quantity   int64           `json:"quantity"`
	Updated    string          `json:"updated"`
	Purchases  []string        `xorm:"MEDIUMTEXT" json:"purchases,omitempty"`
}
type FamilyParty struct {
	Name   string   `json:"name" binding:"required,notBlank,max=32"`
	People []string `json:"people" binding:"min=1,max=100,dive,required,notBlank,max=32"`
}
type FamilyCharge struct {
	Date     string     `json:"date" binding:"required,datetime=2006-01-02"`
	Name     string     `json:"name" binding:"required,notBlank,max=64"`
	Amount   int64      `json:"amount" binding:"min=1,max=99999999999"`
	PaidBy   int        `json:"paidBy" binding:"min=0"`
	Payer    string     `json:"payer" binding:"max=32"`
	Author   string     `json:"author" binding:"max=32"`
	Exact    [][]int64  `json:"exact,omitempty" binding:"omitempty,max=50,dive,max=100,dive,min=0,max=99999999999"`
	ByPeople bool       `json:"byPeople"`
	Included [][]string `json:"included" binding:"max=50,dive,max=100,dive,max=32"`
	Shares   []int64    `json:"shares" binding:"max=50,dive,min=0,max=99999999999"`
}
type FamilySettlementLine struct {
	From   int   `json:"from" binding:"min=0"`
	To     int   `json:"to" binding:"min=0"`
	Amount int64 `json:"amount" binding:"min=1,max=99999999999"`
}
type FamilyActivity struct {
	Id       int64                  `xorm:"PK" json:"id,string"`
	Owner    int64                  `xorm:"INDEX" json:"-"`
	Revision int64                  `json:"revision"`
	Name     string                 `json:"name"`
	State    string                 `json:"state"`
	Parties  []FamilyParty          `xorm:"MEDIUMTEXT" json:"parties"`
	Charges  []FamilyCharge         `xorm:"MEDIUMTEXT" json:"charges"`
	Lines    []FamilySettlementLine `xorm:"MEDIUMTEXT" json:"lines"`
}
type FamilyTicket struct {
	Favorite bool
	Id       int64 `xorm:"PK"`
	Activity int64 `xorm:"INDEX"`
	Uid      int64 `xorm:"INDEX"`
	Party    int
	Alias    string
	Hash     string
	Until    int64
}
type FamilyToolsRequest struct {
	Favorite   bool                   `json:"favorite"`
	People     []string               `json:"people" binding:"omitempty,min=1,max=100,dive,required,notBlank,max=32"`
	Assignment *StockAssignment       `json:"assignment"`
	ThemeColor string                 `json:"themeColor" binding:"omitempty,hexcolor,len=7"`
	Action     string                 `json:"action" binding:"required,oneof=list theme stock roster favorite create invite guestInvite join charge review reopen confirm"`
	Id         int64                  `json:"id,string" binding:"min=0"`
	Revision   int64                  `json:"revision" binding:"min=0"`
	Name       string                 `json:"name" binding:"max=64"`
	Alias      string                 `json:"alias" binding:"max=64"`
	Unit       string                 `json:"unit" binding:"max=12"`
	Place      string                 `json:"place" binding:"max=64"`
	State      string                 `json:"state" binding:"max=20"`
	Quantity   int64                  `json:"quantity" binding:"min=0,max=999999"`
	Entry      string                 `json:"entry" binding:"omitempty,numeric"`
	Code       string                 `json:"code" binding:"max=64"`
	Party      int                    `json:"party" binding:"min=0"`
	Index      *int                   `json:"index" binding:"omitempty,min=0"`
	Parties    []FamilyParty          `json:"parties" binding:"omitempty,min=2,max=50,dive"`
	Charge     *FamilyCharge          `json:"charge"`
	Lines      []FamilySettlementLine `json:"lines" binding:"max=2500,dive"`
}

type FamilySplitBook struct {
	Id         int64       `xorm:"PK" json:"id,string"`
	FamilyId   int64       `xorm:"UNIQUE(aa)" json:"-"`
	Source     string      `xorm:"UNIQUE(aa)" json:"source"`
	Name       string      `json:"name"`
	Receivable int64       `json:"receivable,string"`
	Payable    int64       `json:"payable,string"`
	Share      int64       `json:"share"`
	Revision   int64       `json:"revision"`
	Lines      []FamilyDue `xorm:"MEDIUMTEXT" json:"lines"`
}
type FamilyDue struct {
	Contact string `json:"contact" binding:"required,notBlank,max=32"`
	Receive bool   `json:"receive"`
	Amount  int64  `json:"amount" binding:"min=1,max=99999999999"`
	Settled int64  `json:"settled" binding:"max=0"`
}
type FamilyPayment struct {
	Bank     int64 `json:"bank,string" binding:"min=0"`
	Entry    int64 `json:"entry,string" binding:"min=0"`
	Revision int64 `json:"revision" binding:"min=0"`
}
type FamilySplitRequest struct {
	Id         int64           `json:"id,string" binding:"min=0"`
	Revision   int64           `json:"revision" binding:"min=0"`
	Activity   int64           `json:"activity,string" binding:"min=0"`
	Name       string          `json:"name" binding:"max=64"`
	Date       string          `json:"date" binding:"omitempty,datetime=2006-01-02"`
	Receivable int64           `json:"receivable,string" binding:"min=0"`
	Payable    int64           `json:"payable,string" binding:"min=0"`
	Share      int64           `json:"share" binding:"min=0,max=99999999999"`
	Paid       int64           `json:"paid" binding:"min=0,max=99999999999"`
	Lines      []FamilyDue     `json:"lines" binding:"max=500,dive"`
	Payments   []FamilyPayment `json:"payments" binding:"max=2000,dive"`
	Index      int             `json:"index" binding:"min=0"`
}

// Guest requests cannot select an activity, change a charge or act as organizer.
type FamilyGuestRequest struct {
	People   []string      `json:"people" binding:"omitempty,min=1,max=100,dive,required,notBlank,max=32"`
	Action   string        `json:"action" binding:"required,oneof=open charge roster"`
	Code     string        `json:"code" binding:"required,alphanum,len=26"`
	Device   string        `json:"device" binding:"required,hexadecimal,len=64"`
	Revision int64         `json:"revision" binding:"min=0"`
	Charge   *FamilyCharge `json:"charge"`
}
