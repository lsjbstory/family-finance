package models

// One active device per member. Rotation replaces the digest in a transaction.
type FamilyShortcutGrant struct {
	MemberId int64    `xorm:"PK"`
	FamilyId int64    `xorm:"NOT NULL"`
	Uid      int64    `xorm:"NOT NULL"`
	Digest   string   `xorm:"CHAR(64) UNIQUE NOT NULL" json:"-"`
	Suffix   string   `xorm:"CHAR(6) NOT NULL"`
	Expires  int64    `xorm:"NOT NULL"`
	Accounts []string `xorm:"TEXT NOT NULL"`
}

// Receipt and expense commit or roll back together. Request keys survive rotation.
type FamilyShortcutReceipt struct {
	RequestKey  string `xorm:"CHAR(64) PK"`
	Payload     string `xorm:"CHAR(64) NOT NULL"`
	Fingerprint string `xorm:"CHAR(64) INDEX NOT NULL"`
	EntryId     string `xorm:"VARCHAR(20) NOT NULL"`
}
