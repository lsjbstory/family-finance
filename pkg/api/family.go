package api

import (
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"net/http"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/services"
)

var (
	FamilyOpening       = limitedOpening(familyHandler((*services.FamilySession).Opening))
	FamilySplitBook     = familyHandler((*services.FamilySession).SplitBook)
	FamilyTools         = familyHandler((*services.FamilySession).Tools)
	FamilyRecord        = familyHandler((*services.FamilySession).SaveRecord)
	FamilyPostings      = familyHandler((*services.FamilySession).Postings)
	FamilyBook          = familyBookWithPictures(familyHandler((*services.FamilySession).Book))
	FamilyReconcile     = familyHandler((*services.FamilySession).Reconcile)
	FamilySort          = familyHandler((*services.FamilySession).SortAccounts)
	FamilyCreate        = familyHandler((*services.FamilySession).Create)
	FamilyJoin          = familyHandler((*services.FamilySession).Join)
	FamilyMember        = familyHandler((*services.FamilySession).AddMember)
	FamilyInvite        = familyHandler((*services.FamilySession).Invite)
	FamilyRealName      = familyHandler((*services.FamilySession).SetRealName)
	FamilyPermission    = familyHandler((*services.FamilySession).SetPermission)
	FamilyAccount       = familyHandler((*services.FamilySession).AddAccount)
	FamilyPreference    = familyHandler((*services.FamilySession).SetDefaultAccount)
	FamilyUpdateAccount = familyHandler((*services.FamilySession).UpdateAccount)
	FamilyClass         = familyHandler((*services.FamilySession).SaveClass)
	FamilyBatch         = familyHandler((*services.FamilySession).Batch)
	FamilySplitRefund   = familyHandler((*services.FamilySession).SplitRefund)
	FamilyAsset         = familyHandler((*services.FamilySession).Asset)
	FamilySchedule      = familyHandler((*services.FamilySession).Schedule)
	FamilyBroker        = familyHandler((*services.FamilySession).Broker)
	FamilyTrades        = familyHandler((*services.FamilySession).Trades)
	FamilyRemove        = familyHandler((*services.FamilySession).Remove)
	FamilyEntry         = familyHandler((*services.FamilySession).AddEntry)
	FamilyBulkEdit      = familyHandler((*services.FamilySession).BulkEdit)
	FamilySortClasses   = familyHandler((*services.FamilySession).SortClasses)
	FamilyEdit          = familyHandler((*services.FamilySession).EditEntry)
	FamilyCategory      = familyHandler((*services.FamilySession).ChangeCategory)
)

func familyHandler[T any](action func(*services.FamilySession, T) (any, error)) core.ApiHandlerFunc {
	return func(c *core.WebContext) (any, *errs.Error) {
		c.Header("Cache-Control", "no-store")
		var req T
		if c.Request.Method == http.MethodGet && c.ShouldBindQuery(&req) != nil {
			return nil, errs.ErrIncompleteOrIncorrectSubmission
		}
		if c.Request.Method == http.MethodPost && c.ShouldBindJSON(&req) != nil {
			return nil, errs.ErrIncompleteOrIncorrectSubmission
		}
		result, err := services.WithFamily(c, c.GetCurrentUid(), req, action)
		if err != nil {
			return nil, errs.Or(err, errs.ErrOperationFailed)
		}
		return result, nil
	}
}

// Only explicitly registered resources use the shared data owner. Authentication
// continues to refer to the actual login throughout the request.
func FamilyResource(handler core.ApiHandlerFunc) core.ApiHandlerFunc {
	return func(c *core.WebContext) (any, *errs.Error) {
		owner, err := services.FamilyResourceOwner(c, c.GetCurrentUid(), c.Request.Method != http.MethodGet)
		if err != nil {
			return nil, errs.Or(err, errs.ErrOperationFailed)
		}
		c.Header("Cache-Control", "no-store")
		c.Set("familyResourceOwner", owner)
		return handler(c)
	}
}
func resourceOwner(c *core.WebContext) int64 {
	if owner := c.GetInt64("familyResourceOwner"); owner > 0 {
		return owner
	}
	return c.GetCurrentUid()
}

func familyBookWithPictures(handler core.ApiHandlerFunc) core.ApiHandlerFunc {
	return func(c *core.WebContext) (any, *errs.Error) {
		result, failure := handler(c)
		if failure != nil {
			return nil, failure
		}
		book, ok := result.(core.O)
		if !ok {
			return result, nil
		}
		entries, _ := book["entries"].([]core.O)
		var token string
		for _, e := range entries {
			pics, _ := e["pictures"].([]core.O)
			for _, pic := range pics {
				if token == "" {
					t, err := TransactionPictures.GetTransactionPictureToken(c, c.GetCurrentUid())
					if err != nil {
						return nil, errs.Or(err, errs.ErrTokenGenerating)
					}
					token = t
				}
				pic["originalUrl"] = "/pictures/" + pic["pictureId"].(string) + "." + pic["extension"].(string) + "?family=1&token=" + token
				delete(pic, "extension")
			}
		}
		return result, nil
	}
}

func limitedOpening(next core.ApiHandlerFunc) core.ApiHandlerFunc {
	return func(c *core.WebContext) (any, *errs.Error) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 3<<20)
		return next(c)
	}
}

func FamilyGuest(c *core.WebContext) (any, *errs.Error) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024*1024)
	var r models.FamilyGuestRequest
	if c.ShouldBindJSON(&r) != nil {
		return nil, errs.ErrIncompleteOrIncorrectSubmission
	}
	result, err := services.OpenFamilyGuest(c, r)
	if err != nil {
		return nil, errs.Or(err, errs.ErrOperationFailed)
	}
	return result, nil
}

func Maintenance(c *core.WebContext) (any, *errs.Error) {
	c.Header("Cache-Control", "no-store")
	var r services.SystemRequest
	if c.ShouldBindJSON(&r) != nil {
		return nil, errs.ErrIncompleteOrIncorrectSubmission
	}
	out, e := services.System(c, r)
	if e != nil {
		return nil, errs.ErrNotPermittedToPerformThisAction
	}
	return out, nil
}
