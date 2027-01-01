package api

import (
	"encoding/json/v2"
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/services"
	"net/http"
)

func shortcutResponse(result any, err error) (any, *errs.Error) {
	if err != nil {
		return nil, errs.Or(err, errs.ErrOperationFailed)
	}
	return result, nil
}
func shortcutBody(c *core.WebContext, v any) error {
	return json.UnmarshalRead(http.MaxBytesReader(c.Writer, c.Request.Body, 16384), v, json.RejectUnknownMembers(true))
}
func ShortcutStatus(c *core.WebContext) (any, *errs.Error) {
	c.Header("Cache-Control", "no-store")
	return shortcutResponse(services.WithFamily(c, c.GetCurrentUid(), services.ShortcutManagement{Action: "status"}, (*services.FamilySession).ManageShortcut))
}
func ShortcutManage(c *core.WebContext) (any, *errs.Error) {
	c.Header("Cache-Control", "no-store")
	var r services.ShortcutManagement
	if shortcutBody(c, &r) != nil {
		return nil, errs.ErrIncompleteOrIncorrectSubmission
	}
	return shortcutResponse(services.WithFamily(c, c.GetCurrentUid(), r, (*services.FamilySession).ManageShortcut))
}
func ShortcutOptions(c *core.WebContext) (any, *errs.Error) {
	c.Header("Cache-Control", "no-store")
	return shortcutResponse(services.UseShortcut(c, c.GetHeader("Authorization"), nil))
}
func ShortcutExpense(c *core.WebContext) (any, *errs.Error) {
	c.Header("Cache-Control", "no-store")
	var r services.ShortcutExpense
	if shortcutBody(c, &r) != nil {
		return nil, errs.ErrIncompleteOrIncorrectSubmission
	}
	return shortcutResponse(services.UseShortcut(c, c.GetHeader("Authorization"), &r))
}
