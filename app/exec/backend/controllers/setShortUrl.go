package controllers

import (
	"durl/app/share/dao/db"
	dbstruct "durl/app/share/dao/db/struct"
	"durl/app/share/tool"
	"errors"
)

type setShortUrlReq struct {
	FullUrl        string `form:"fullUrl" valid:"Required"`
	ShortKey       string `form:"shortKey"`
	IsFrozen       int    `form:"isFrozen"`
	ExpirationTime int    `form:"expirationTime"`
}

func (c *BackendController) SetShortUrl() {
	req := setShortUrlReq{}
	c.BaseCheckParams(&req)
	if req.ShortKey != "" && !tool.ValidCustomCode(req.ShortKey) {
		c.FormatResp(400, 400, "短码须为 3–32 位字母、数字、下划线或连字符，且不能使用系统保留名称")
		return
	}
	req.FullUrl = tool.DisposeUrlProto(req.FullUrl)
	if !tool.ValidTargetURL(req.FullUrl) || req.ExpirationTime < 0 || (req.IsFrozen != 0 && req.IsFrozen != 1) {
		c.FormatResp(400, 400, "请输入有效的 HTTP/HTTPS 地址和有效的过期时间、冻结状态")
		return
	}
	row, err := dbstruct.CreateShortURL(db.Engine, req.ShortKey, req.FullUrl, req.ExpirationTime, req.IsFrozen)
	if errors.Is(err, dbstruct.ErrCodeConflict) {
		c.FormatResp(409, 409, "该短码已被使用，请更换（已删除的短码也不重复使用）")
		return
	}
	if err != nil {
		c.FormatResp(500, 500, "创建短链失败，请稍后重试")
		return
	}
	c.FormatInterfaceResp(200, 200, "成功", map[string]interface{}{"id": row.Id, "shortKey": row.ShortCode, "shortUrl": tool.FullShortURL(row.ShortCode), "fullUrl": row.FullUrl, "expirationTime": row.ExpirationTime})
}
