package main

import (
	"crypto/rand"
	"database/sql"
	"durl/app/share/tool"
	"encoding/json"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type user struct {
	id, trial, until, random, custom int64
	name                             string
	frozen                           bool
}

func (u user) balances() obj {
	state := "可用"
	if u.trial == 0 {
		state = "已用完"
	} else if u.until <= now() {
		state = "已过期"
		u.trial = 0
	}
	return obj{"trial": u.trial, "until": u.until, "trialState": state, "random": u.random, "custom": u.custom}
}
func record(tx *sql.Tx, uid int64, k string, delta, after int64, action, reason string, ref int64, actor, key, hash string) {
	exec(tx, "INSERT INTO durl_quota_log(user_id,quota_type,delta,balance_after,action,reason,ref_id,operator,request_id,payload_hash,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)", uid, k, delta, after, action, reason, ref, actor, key, hash, now())
}
func change(tx *sql.Tx, u *user, k string, delta, t int64) int64 {
	field := map[string]*int64{"trial": &u.trial, "random": &u.random, "custom": &u.custom}[k]
	require(field != nil)
	next := *field + delta
	if next < 0 || next > 4294967295 {
		fail(409, "额度不足或超出上限")
	}
	if !changed(tx.Exec("UPDATE durl_user SET "+k+"_remaining=? WHERE id=? AND "+k+"_remaining=? AND (?<>'trial' OR trial_expired_at>?)", next, u.id, *field, k, t)) {
		fail(409, "余额变动，请刷新")
	}
	*field = next
	return next
}

type request struct{ RequestId, Code, Mode, Term, Target, CustomCode, Remark string }

var validKey = regexp.MustCompile("^[a-zA-Z0-9_-]{8,64}$")

func consume(tx *sql.Tx, r *http.Request, u user, action string) obj {
	var p request
	decode(r, &p)
	require(validKey.MatchString(p.RequestId))
	raw, e := json.Marshal(p)
	check(e)
	hash := digest(string(raw))
	var old, k string
	var ref, delta int64
	e = tx.QueryRow("SELECT payload_hash,quota_type,ref_id,delta FROM durl_quota_log WHERE user_id=? AND action=? AND request_id=?", u.id, action, p.RequestId).Scan(&old, &k, &ref, &delta)
	if e == nil {
		if old != hash {
			fail(409, "请求编号重复")
		}
	} else {
		if e != sql.ErrNoRows {
			check(e)
		}
		if action == "redeem" {
			e = tx.QueryRow("SELECT id,kind,quantity FROM durl_redeem_code WHERE code_hash=? AND status='ready' FOR UPDATE", digest(strings.TrimSpace(p.Code))).Scan(&ref, &k, &delta)
			if e == sql.ErrNoRows {
				fail(409, "兑换码无效或已使用")
			}
			check(e)
			exec(tx, "UPDATE durl_redeem_code SET status='used',used_by=?,used_at=? WHERE id=?", u.id, now(), ref)
			balance := change(tx, &u, k, delta, now())
			record(tx, u.id, k, delta, balance, action, "兑换", ref, u.name, p.RequestId, hash)
		} else {
			k, ref = createLink(tx, &u, p)
			delta = -1
			record(tx, u.id, k, -1, u.balances()[k].(int64), action, "创建短链", ref, u.name, p.RequestId, hash)
		}
	}
	result := obj{"balances": u.balances(), "kind": k, "delta": delta}
	if action == "links" {
		var code string
		var expires int64
		check(tx.QueryRow("SELECT short_code,expiration_time FROM durl_url WHERE id=? AND user_id=?", ref, u.id).Scan(&code, &expires))
		result["url"] = tool.FullShortURL(code)
		result["expires"] = expires
		result["id"] = ref
	}
	return result
}
func randomCode() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	var b [7]byte
	for i := range b {
		n, e := rand.Int(rand.Reader, big.NewInt(62))
		check(e)
		b[i] = alphabet[n.Int64()]
	}
	return string(b[:])
}
func createLink(tx *sql.Tx, u *user, p request) (string, int64) {
	require(p.Term == "trial_7d" || p.Term == "trial_3d" || p.Term == "permanent")
	require(p.Mode == "custom" && tool.ValidCustomCode(p.CustomCode) || p.Mode == "random" && p.CustomCode == "")
	require(len([]rune(p.Remark)) <= 200 && tool.ValidTargetURL(p.Target) && !strings.ContainsAny(p.Target, " \\"))
	target, _ := url.Parse(p.Target)
	site, _ := url.Parse(base)
	if strings.EqualFold(strings.TrimRight(target.Hostname(), "."), site.Hostname()) {
		fail(422, "不能指向本站短链")
	}
	k := p.Mode
	var expiry int64
	if p.Term == "trial_7d" || p.Term == "trial_3d" {
		k = "trial"
	}
	t := now()
	if k == "trial" {
		expiry = t + trialLinkSeconds
	}
	balances := u.balances()
	if balances[k].(int64) == 0 {
		msg, purchase := "QUOTA_INSUFFICIENT", k
		if k == "trial" {
			msg = "TRIAL_USED"
			purchase = ""
			if u.trial > 0 {
				msg = "TRIAL_EXPIRED"
			}
		}
		panic(failure{409, obj{"error": msg, "requiredQuota": k, "balances": balances, "purchaseType": purchase}})
	}
	change(tx, u, k, -1, t)
	// Serialize with the legacy admin allocator. Never commit a failed allocation.
	var num int64
	check(tx.QueryRow("SELECT max_num FROM durl_short_num WHERE id=1 FOR UPDATE").Scan(&num))
	num++
	exec(tx, "UPDATE durl_short_num SET max_num=?,version=version+1 WHERE id=1", num)
	for i := 0; i < 10; i++ {
		code := p.CustomCode
		if p.Mode == "random" {
			code = randomCode()
			if !tool.ValidCustomCode(code) {
				continue
			}
		}
		res, e := tx.Exec("INSERT INTO durl_url(short_num,short_code,full_url,expiration_time,create_time,update_time,user_id,code_type,quota_type,remark) VALUES(?,?,?,?,?,?,?,?,?,?)", num, code, p.Target, expiry, t, t, u.id, p.Mode, k, p.Remark)
		if duplicate(e) && strings.Contains(strings.ToLower(e.Error()), "short_code") {
			if p.Mode == "custom" {
				fail(409, "CODE_TAKEN")
			}
			continue
		}
		check(e)
		id, e := res.LastInsertId()
		check(e)
		return k, id
	}
	fail(503, "短码生成失败，请重试")
	return "", 0
}

// The caller locks the user first. Link state makes retries idempotent even
// across different browsers; the debit, update and ledger commit together.
func upgradeLink(tx *sql.Tx, u *user, id int64) obj {
	var code, kind, source string
	var expiry int64
	var frozen bool
	err := tx.QueryRow("SELECT short_code,code_type,quota_type,expiration_time,is_frozen FROM durl_url WHERE id=? AND user_id=? AND is_del=0 FOR UPDATE", id, u.id).Scan(&code, &kind, &source, &expiry, &frozen)
	if err == sql.ErrNoRows {
		fail(404, "短链不存在")
	}
	check(err)
	if source != "trial" {
		fail(409, "仅体验短链支持转为长期")
	}
	if frozen {
		fail(409, "短链已被管理员冻结，请联系管理员")
	}
	require(kind == "random" || kind == "custom")
	charged := false
	if expiry != 0 {
		if u.balances()[kind].(int64) == 0 {
			panic(failure{409, obj{"error": "QUOTA_INSUFFICIENT", "requiredQuota": kind, "purchaseType": kind, "balances": u.balances()}})
		}
		t := now()
		after := change(tx, u, kind, -1, t)
		exec(tx, "UPDATE durl_url SET expiration_time=0,update_time=? WHERE id=?", t, id)
		// Keep quota_type=trial as the original creation source for audit.
		record(tx, u.id, kind, -1, after, "upgrade", "体验短链转为长期", id, u.name, "permanent-"+strconv.FormatInt(id, 10), "")
		charged = true
	}
	return obj{"id": id, "url": tool.FullShortURL(code), "expires": 0, "kind": kind, "charged": charged, "balances": u.balances()}
}
