package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/beego/beego/v2/core/config"
	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

//go:embed admin.html
var adminPage []byte

//go:embed style.css
var css []byte

//go:embed common.js
var common []byte
var db *sql.DB
var base = os.Getenv("SHORT_BASE_URL")
var adminBase = os.Getenv("ADMIN_BASE_URL")

type obj map[string]any
type failure struct {
	status int
	data   obj
}

func fail(status int, msg string) { panic(failure{status, obj{"error": msg}}) }
func check(err error) {
	if err != nil {
		panic(err)
	}
}
func require(ok bool) {
	if !ok {
		fail(422, "参数不正确")
	}
}
func digest(v string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(v))) }
func token() string {
	b := make([]byte, 24)
	_, e := rand.Read(b)
	check(e)
	return fmt.Sprintf("%x", b)
}
func now() int64                         { return time.Now().Unix() }
func changed(r sql.Result, e error) bool { check(e); n, e := r.RowsAffected(); check(e); return n == 1 }
func duplicate(e error) bool             { var m *mysql.MySQLError; return errors.As(e, &m) && m.Number == 1062 }
func exec(tx *sql.Tx, q string, args ...any) int64 {
	r, e := tx.Exec(q, args...)
	check(e)
	id, e := r.LastInsertId()
	check(e)
	return id
}
func decode(r *http.Request, v any) {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	require(d.Decode(v) == nil)
}

var limits = map[string]int{}
var minute int64
var lock sync.Mutex

func limit(key string, max int) {
	lock.Lock()
	defer lock.Unlock()
	if now()/60 != minute {
		minute = now() / 60
		limits = map[string]int{}
	}
	limits[key]++
	if limits[key] > max {
		fail(429, "操作频繁，请稍后重试")
	}
}
func serve(admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		prefix, origin, html := "/app/", base, page
		if admin {
			prefix, origin, html = "/members/", adminBase, adminPage
			if r.Header.Get("X-Admin") == "" {
				http.Error(w, "Forbidden", 403)
				return
			}
		}
		switch r.URL.Path {
		case "/", prefix:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(html)
			return
		case prefix + "style.css":
			w.Header().Set("Content-Type", "text/css")
			w.Write(css)
			return
		case prefix + "common.js":
			w.Header().Set("Content-Type", "text/javascript")
			w.Write(common)
			return
		case "/health":
			if db.Ping() != nil {
				w.WriteHeader(503)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		defer func() {
			if x := recover(); x != nil {
				f, ok := x.(failure)
				if !ok {
					log.Printf("request failed %s: %T", r.URL.Path, x)
					f = failure{500, obj{"error": "服务暂时不可用"}}
				}
				w.WriteHeader(f.status)
				json.NewEncoder(w).Encode(f.data)
			}
		}()
		require(strings.HasPrefix(r.URL.Path, prefix+"api/"))
		path := strings.TrimPrefix(r.URL.Path, prefix+"api/")
		if r.Method != "GET" {
			if origin == "" || r.Header.Get("Origin") != origin || r.Header.Get("X-ShortLink") != "1" {
				fail(403, "请从本站提交")
			}
			r.Body = http.MaxBytesReader(w, r.Body, 16384)
			limit("ip:"+r.Header.Get("X-Real-IP")+path, 60)
		}
		var result obj
		if admin {
			result = manage(r, path)
		} else {
			result = portal(w, r, path)
		}
		json.NewEncoder(w).Encode(result)
	}
}
func main() {
	cfg, e := config.NewConfig("ini", "conf/db.conf")
	check(e)
	dsn, e := cfg.String("prod::Db_Mysql_Master")
	check(e)
	db, e = sql.Open("mysql", dsn)
	check(e)
	db.SetMaxOpenConns(16)
	db.SetConnMaxLifetime(3 * time.Minute)
	check(db.Ping())
	start := func(port string, admin bool) {
		s := http.Server{Addr: port, Handler: serve(admin), ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
		log.Fatal(s.ListenAndServe())
	}
	go start(":8085", true)
	start(":8084", false)
}

var username = regexp.MustCompile("^[a-zA-Z0-9_-]{3,32}$")

const trialCreationSeconds = 14 * 24 * 3600
const trialLinkSeconds = 7 * 24 * 3600

func password(v string) string {
	require(len(v) >= 8 && len(v) <= 72)
	b, e := bcrypt.GenerateFromPassword([]byte(v), bcrypt.DefaultCost)
	check(e)
	return string(b)
}
func auth(w http.ResponseWriter, r *http.Request, register bool) obj {
	var p struct{ Username, Password, InviteCode string }
	decode(r, &p)
	require(username.MatchString(p.Username))
	limit("auth:"+strings.ToLower(p.Username), 12)
	limit("authip:"+r.Header.Get("X-Real-IP"), 30)
	tx, e := db.Begin()
	check(e)
	defer tx.Rollback()
	var id int64
	if register {
		require(p.InviteCode != "")
		var invite int64
		e = tx.QueryRow("SELECT id FROM durl_invite_code WHERE code_hash=? AND status='ready' FOR UPDATE", digest(strings.TrimSpace(p.InviteCode))).Scan(&invite)
		if e == sql.ErrNoRows {
			fail(409, "邀请码无效或已使用")
		}
		check(e)
		h := password(p.Password)
		t := now()
		res, e := tx.Exec("INSERT INTO durl_user(username,password_hash,trial_expired_at,created_at) VALUES(?,?,?,?)", p.Username, h, t+trialCreationSeconds, t)
		if duplicate(e) {
			fail(409, "用户名已存在")
		}
		check(e)
		id, e = res.LastInsertId()
		check(e)
		exec(tx, "UPDATE durl_invite_code SET status='used',used_by=?,used_at=? WHERE id=?", id, t, invite)
		record(tx, id, "trial", 1, 1, "register", "注册赠送", invite, p.Username, token(), "")
	} else {
		var h string
		var frozen bool
		e = tx.QueryRow("SELECT id,password_hash,frozen FROM durl_user WHERE username=? FOR UPDATE", p.Username).Scan(&id, &h, &frozen)
		if e == sql.ErrNoRows || bcrypt.CompareHashAndPassword([]byte(h), []byte(p.Password)) != nil {
			fail(401, "用户名或密码错误")
		}
		check(e)
		if frozen {
			fail(403, "账号已冻结")
		}
	}
	sid := token()
	exec(tx, "UPDATE durl_user SET session_hash=?,session_until=? WHERE id=?", digest(sid), now()+604800, id)
	check(tx.Commit())
	http.SetCookie(w, &http.Cookie{Name: "__Host-sl", Value: sid, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 604800})
	return obj{"ok": true}
}
func portal(w http.ResponseWriter, r *http.Request, path string) obj {
	if r.Method == "POST" && (path == "login" || path == "register") {
		return auth(w, r, path == "register")
	}
	cookie, e := r.Cookie("__Host-sl")
	if e != nil {
		fail(401, "请登录")
	}
	tx, e := db.Begin()
	check(e)
	defer tx.Rollback()
	var u user
	e = tx.QueryRow("SELECT id,username,trial_remaining,trial_expired_at,random_remaining,custom_remaining,frozen FROM durl_user WHERE session_hash=? AND session_until>? FOR UPDATE", digest(cookie.Value), now()).Scan(&u.id, &u.name, &u.trial, &u.until, &u.random, &u.custom, &u.frozen)
	if e == sql.ErrNoRows {
		fail(401, "请重新登录")
	}
	check(e)
	if u.frozen {
		fail(403, "账号已冻结")
	}
	result := obj{"ok": true}
	switch r.Method + " " + path {
	case "POST logout":
		exec(tx, "UPDATE durl_user SET session_hash=NULL WHERE id=?", u.id)
		http.SetCookie(w, &http.Cookie{Name: "__Host-sl", Path: "/", Secure: true, HttpOnly: true, MaxAge: -1})
	case "GET me":
		var buy string
		check(tx.QueryRow("SELECT purchase FROM durl_settings WHERE id=1").Scan(&buy))
		result = obj{"username": u.name, "balances": u.balances(), "purchase": buy, "base": base}
	case "POST redeem", "POST links":
		limit(path+":"+u.name, 20)
		result = consume(tx, r, u, path)
	case "GET links":
		result = listLinks(tx, r, u.id)
	default:
		if r.Method == "POST" && strings.HasPrefix(path, "links/") && strings.HasSuffix(path, "/permanent") {
			id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(path, "links/"), "/permanent"), 10, 64)
			require(err == nil && id > 0)
			limit("upgrade:"+u.name, 20)
			result = upgradeLink(tx, &u, id)
			break
		}
		if !strings.HasPrefix(path, "links/") || (r.Method != "PATCH" && r.Method != "DELETE") {
			fail(404, "不存在")
		}
		id, e := strconv.ParseInt(strings.TrimPrefix(path, "links/"), 10, 64)
		require(e == nil)
		var found int64
		e = tx.QueryRow("SELECT id FROM durl_url WHERE id=? AND user_id=? AND is_del=0 FOR UPDATE", id, u.id).Scan(&found)
		if e == sql.ErrNoRows {
			fail(404, "短链不存在")
		}
		check(e)
		if r.Method == "DELETE" {
			exec(tx, "UPDATE durl_url SET is_del=1,update_time=? WHERE id=?", now(), id)
		} else {
			var p struct {
				Remark   *string
				Disabled *bool
			}
			decode(r, &p)
			require(p.Remark != nil || p.Disabled != nil)
			if p.Remark != nil {
				require(len([]rune(*p.Remark)) <= 200)
			}
			exec(tx, "UPDATE durl_url SET remark=COALESCE(?,remark),is_disabled=COALESCE(?,is_disabled),update_time=? WHERE id=?", p.Remark, p.Disabled, now(), id)
		}
	}
	check(tx.Commit())
	return result
}
