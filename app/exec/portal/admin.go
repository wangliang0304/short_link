package main

import (
	"database/sql"
	"durl/app/share/tool"
	"net/http"
	"strconv"
	"strings"
)

func query(tx *sql.Tx, r *http.Request, q string, args ...any) obj {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	require(page >= 0 && page <= 10000000)
	rows, e := tx.Query(q+" ORDER BY 1 DESC LIMIT 21 OFFSET ?", append(args, page*20)...)
	check(e)
	defer rows.Close()
	cols, e := rows.Columns()
	check(e)
	data := []obj{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptr := make([]any, len(cols))
		for i := range ptr {
			ptr[i] = &vals[i]
		}
		check(rows.Scan(ptr...))
		item := obj{}
		for i, c := range cols {
			v := vals[i]
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			item[c] = v
		}
		if code, ok := item["short_code"].(string); ok {
			item["url"] = tool.FullShortURL(code)
		}
		data = append(data, item)
	}
	check(rows.Err())
	more := len(data) > 20
	if more {
		data = data[:20]
	}
	return obj{"rows": data, "more": more}
}
func listLinks(tx *sql.Tx, r *http.Request, uid int64) obj {
	q := "SELECT l.id,l.short_code,l.full_url,l.expiration_time,l.remark,l.is_disabled,l.is_frozen,l.quota_type,l.code_type,COALESCE(u.username,'后台创建') owner FROM durl_url l LEFT JOIN durl_user u ON u.id=l.user_id WHERE l.is_del=0"
	args := []any{}
	if uid != 0 {
		q += " AND l.user_id=?"
		args = append(args, uid)
	}
	if s := r.URL.Query().Get("q"); s != "" {
		q += " AND (LOCATE(?,CONVERT(l.short_code USING utf8mb4)) OR LOCATE(?,l.full_url) OR LOCATE(?,l.remark) OR LOCATE(?,u.username))"
		args = append(args, s, s, s, s)
	}
	return query(tx, r, q, args...)
}
func manage(r *http.Request, path string) obj {
	tx, e := db.Begin()
	check(e)
	defer tx.Rollback()
	table := map[string]string{"invite": "durl_invite_code", "redeem": "durl_redeem_code"}[path]
	if r.Method == "GET" {
		switch path {
		case "links":
			return listLinks(tx, r, 0)
		case "users":
			return query(tx, r, "SELECT id,username,frozen,trial_remaining,trial_expired_at,random_remaining,custom_remaining,created_at FROM durl_user WHERE LOCATE(?,username)>0 OR ?=''", r.URL.Query().Get("q"), r.URL.Query().Get("q"))
		case "logs":
			return query(tx, r, "SELECT l.id,u.username,l.quota_type,l.delta,l.balance_after,l.reason,l.operator,l.ref_id,l.created_at FROM durl_quota_log l JOIN durl_user u ON u.id=l.user_id WHERE LOCATE(?,u.username)>0 OR ?=''", r.URL.Query().Get("q"), r.URL.Query().Get("q"))
		case "settings":
			var v string
			check(tx.QueryRow("SELECT purchase FROM durl_settings WHERE id=1").Scan(&v))
			return obj{"purchase": v}
		case "invite", "redeem":
			extra := ""
			if path == "redeem" {
				extra = ",c.kind,c.quantity"
			}
			return query(tx, r, "SELECT c.id,c.mask,c.status,c.remark,c.used_at,u.username,c.created_at"+extra+" FROM "+table+" c LEFT JOIN durl_user u ON u.id=c.used_by")
		}
	}
	require(r.Method == "POST")
	var p struct {
		ID, Quantity, Count                                 int64
		Kind, Remark, Password, Action, Purchase, RequestId string
		Frozen                                              bool
	}
	decode(r, &p)
	require(len([]rune(p.Remark)) <= 200)
	out := obj{"ok": true}
	switch path {
	case "invite", "redeem":
		if p.Action == "void" {
			if !changed(tx.Exec("UPDATE "+table+" SET status='void' WHERE id=? AND status='ready'", p.ID)) {
				fail(409, "只能作废未使用的码")
			}
		} else {
			require(p.Action == "generate" && p.Count > 0 && p.Count <= 500)
			prefix := "INV"
			if path == "redeem" {
				require(p.Quantity > 0 && p.Quantity <= 4294967295 && (p.Kind == "random" || p.Kind == "custom"))
				prefix = map[string]string{"random": "RND", "custom": "CUS"}[p.Kind]
			}
			codes := []string{}
			for i := int64(0); i < p.Count; i++ {
				code := prefix + "-" + token()[:32]
				mask := prefix + "-••••" + code[len(code)-6:]
				if path == "invite" {
					exec(tx, "INSERT INTO durl_invite_code(code_hash,mask,created_at,remark) VALUES(?,?,?,?)", digest(code), mask, now(), p.Remark)
				} else {
					exec(tx, "INSERT INTO durl_redeem_code(code_hash,mask,created_at,remark,kind,quantity) VALUES(?,?,?,?,?,?)", digest(code), mask, now(), p.Remark, p.Kind, p.Quantity)
				}
				codes = append(codes, code)
			}
			out["codes"] = codes
		}
	case "settings":
		require(strings.TrimSpace(p.Purchase) != "" && len([]rune(p.Purchase)) <= 500)
		exec(tx, "UPDATE durl_settings SET purchase=? WHERE id=1", p.Purchase)
	case "users":
		var u user
		e = tx.QueryRow("SELECT id,random_remaining,custom_remaining FROM durl_user WHERE id=? FOR UPDATE", p.ID).Scan(&u.id, &u.random, &u.custom)
		if e == sql.ErrNoRows {
			fail(404, "用户不存在")
		}
		check(e)
		switch p.Action {
		case "freeze":
			exec(tx, "UPDATE durl_user SET frozen=?,session_hash=NULL WHERE id=?", p.Frozen, u.id)
		case "reset":
			exec(tx, "UPDATE durl_user SET password_hash=?,session_hash=NULL WHERE id=?", password(p.Password), u.id)
		case "adjust":
			require(validKey.MatchString(p.RequestId) && p.Quantity != 0 && p.Quantity >= -4294967295 && p.Quantity <= 4294967295 && strings.TrimSpace(p.Remark) != "" && (p.Kind == "random" || p.Kind == "custom"))
			after := change(tx, &u, p.Kind, p.Quantity, now())
			record(tx, u.id, p.Kind, p.Quantity, after, "adjust", p.Remark, 0, r.Header.Get("X-Admin"), p.RequestId, "")
		default:
			fail(422, "操作无效")
		}
	default:
		fail(404, "不存在")
	}
	check(tx.Commit())
	return out
}
