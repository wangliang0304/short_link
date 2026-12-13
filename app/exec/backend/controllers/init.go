package controllers

import "durl/app/share/comm"

type BackendController struct {
 comm.BaseController
}

// Short-code allocation is handled transactionally by CreateShortURL.
func InitCon() {}
