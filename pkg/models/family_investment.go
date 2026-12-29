package models

// The reference fields describe one broker statement. They are never balances.
type FamilyBroker struct {
	MarginId     int64  `json:"marginId,string" binding:"min=0"`
	Debt         int64  `json:"debt" binding:"min=0,max=999999999999999"`
	Net          *int64 `json:"net" binding:"required,min=-999999999999999,max=999999999999999"`
	Market       *int64 `json:"market,omitempty" binding:"omitempty,min=0,max=999999999999999"`
	Available    *int64 `json:"available,omitempty" binding:"omitempty,min=0,max=999999999999999"`
	Withdrawable *int64 `json:"withdrawable,omitempty" binding:"omitempty,min=0,max=999999999999999"`
	Collateral   *int64 `json:"collateral,omitempty" binding:"omitempty,min=-999999999999999,max=999999999999999"`
	Coverage     *int64 `json:"coverage,omitempty" binding:"omitempty,min=0,max=999999999"`
}

type FamilyBrokerRequest struct {
	AccountId    int64            `json:"accountId,string" binding:"min=1"`
	UndoId       int64            `json:"undoId,string" binding:"min=0"`
	OccurredAt   string           `json:"occurredAt"`
	Expected     int64            `json:"expected"`
	ExpectedDebt int64            `json:"expectedDebt"`
	Assets       int64            `json:"assets" binding:"min=0,max=999999999999999"`
	Broker       *FamilyBroker    `json:"broker"`
	Holdings     map[string]int64 `json:"holdings" binding:"max=5,dive,keys,oneof=证券现金 股票 ETF 逆回购 其他投资,endkeys,min=0,max=999999999999999"`
}

type FamilyTrade struct {
	Ref     string `json:"ref" binding:"required,notBlank,max=64"`
	Time    string `json:"time" binding:"required"`
	Code    string `json:"code" binding:"required,notBlank,max=24"`
	Product string `json:"product" binding:"oneof=股票 ETF"`
	Kind    string `json:"kind" binding:"oneof=期初 买入 卖出 分红 费用 估值"`
	Units   int64  `json:"units" binding:"min=0,max=999999999999"`
	Value   int64  `json:"value" binding:"min=0,max=999999999999999"`
	Fee     int64  `json:"fee" binding:"min=0,max=999999999999999"`
	Cost    *int64 `json:"cost,omitempty" binding:"omitempty,min=0,max=999999999999999"`
}

type FamilyTradesRequest struct {
	AccountId int64         `json:"accountId,string" binding:"min=1"`
	Revision  int64         `json:"revision" binding:"min=0"`
	RemoveRef string        `json:"removeRef" binding:"max=64"`
	Trades    []FamilyTrade `json:"trades" binding:"max=500,dive"`
}
