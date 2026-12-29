package models

import "encoding/json/v2"

// Reconciliation records and plans never post transactions by themselves.
type FamilyRecord struct {
	Id       int64            `xorm:"PK" json:"id,string"`
	FamilyId int64            `xorm:"INDEX" json:"-"`
	Revision int64            `json:"revision"`
	Data     FamilyRecordData `xorm:"MEDIUMTEXT" json:"data"`
}

type FamilyRecordData struct {
	Kind    string             `json:"kind" binding:"required,oneof=授信 贷款 保单 对账 待补估值 逆回购 融资息费"`
	Name    string             `json:"name" binding:"required,notBlank,max=64"`
	Start   string             `json:"start" binding:"required,datetime=2006-01-02"`
	End     string             `json:"end" binding:"omitempty,datetime=2006-01-02"`
	Stop    string             `json:"stop" binding:"omitempty,datetime=2006-01-02"`
	Since   string             `json:"since" binding:"omitempty,datetime=2006-01-02"`
	Member  string             `json:"member" binding:"omitempty,numeric"`
	Account string             `json:"account" binding:"omitempty,numeric"`
	Parent  string             `json:"parent" binding:"omitempty,numeric"`
	Card    string             `json:"card" binding:"omitempty,numeric"`
	Amount  int64              `json:"amount" binding:"min=0,max=999999999999999"`
	Note    string             `json:"note" binding:"max=512"`
	Mode    string             `json:"mode" binding:"max=32"`
	Lines   []FamilyRecordLine `json:"lines" binding:"max=2000,dive"`
}

func (d *FamilyRecordData) FromDB(data []byte) error { return json.Unmarshal(data, d) }
func (d *FamilyRecordData) ToDB() ([]byte, error)    { return json.Marshal(d) }

type FamilyRecordLine struct {
	Date   string `json:"date" binding:"required,datetime=2006-01-02"`
	Amount int64  `json:"amount" binding:"min=-999999999999999,max=999999999999999"`
	Fee    int64  `json:"fee" binding:"min=0,max=999999999999999"`
	Entry  string `json:"entry" binding:"omitempty,numeric"`
	Type   string `json:"type" binding:"max=32"`
	Note   string `json:"note" binding:"max=128"`
}
type FamilyRecordRequest struct {
	Id       int64            `json:"id,string" binding:"min=0"`
	Revision int64            `json:"revision" binding:"min=0"`
	Data     FamilyRecordData `json:"data"`
}
