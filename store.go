package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

var db *gorm.DB
var cache *redis.Client

type User struct {
	ID                   string `gorm:"primaryKey;size:32"`
	CreatedAt, UpdatedAt time.Time
}
type APIKey struct {
	ID                         string `gorm:"primaryKey;size:32"`
	Owner                      string `gorm:"index;size:32"`
	Hash                       string `gorm:"uniqueIndex;size:64" json:"-"`
	Scope                      string
	CreatedAt, UpdatedAt       time.Time
	Expires, LastUsed, Revoked *time.Time
}
type Execution struct {
	ID                  string    `gorm:"primaryKey;size:32" json:"execution_id"`
	Owner               string    `gorm:"index:history;size:32"`
	SessionID           string    `gorm:"index;size:32" json:"session_id"`
	Status              string    `json:"status"`
	CreatedAt           time.Time `gorm:"index:history"`
	UpdatedAt           time.Time
	Duration            int64 `json:"duration_ms"`
	Queue               int64 `json:"queue_ms"`
	Bytes               int
	StartedAt, EndedAt  *time.Time
	MemoryBytes, CPUNS  *uint64
	ErrorType           string
	TimedOut, Cancelled bool
	Truncated           bool `json:"truncated"`
}
type UsageRecord struct {
	ID        string `gorm:"primaryKey;size:32"`
	Owner     string `gorm:"index;size:32"`
	Bytes     int
	Duration  int64
	CreatedAt time.Time
}

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func setting(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func initStore() {
	var e error
	db, e = gorm.Open(mysql.Open("agentbox:"+env("DB_PASSWORD")+"@tcp("+setting("DB_HOST", "127.0.0.1:13316")+")/agentbox?parseTime=true&timeout=3s&readTimeout=4s&writeTimeout=4s"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), NowFunc: func() time.Time { return time.Now().UTC() }})
	must(e)
	sql, e := db.DB()
	must(e)
	sql.SetMaxOpenConns(20)
	sql.SetMaxIdleConns(5)
	must(db.AutoMigrate(&User{}, &APIKey{}, &Session{}, &Execution{}, &UsageRecord{}))
	admin := env("ADMIN_KEY")
	if len(admin) < 32 {
		panic("weak admin key")
	}
	must(db.FirstOrCreate(&User{ID: "admin"}, "id=?", "admin").Error)
	must(db.Where("id=?", "bootstrap").FirstOrCreate(&APIKey{ID: "bootstrap", Owner: "admin", Scope: "admin", Hash: digest(admin)}).Error)
	cache = redis.NewClient(&redis.Options{Addr: setting("REDIS", "127.0.0.1:16389")})
	must(cache.Ping(context.Background()).Err())
}

var bucket = redis.NewScript(`
local now=redis.call('TIME')
local t=tonumber(now[1])+now[2]/1000000
local a=redis.call('HMGET',KEYS[1],'tokens','last')
local cap=tonumber(ARGV[1])
local rate=tonumber(ARGV[2])
local n=math.min(cap,(tonumber(a[1]) or cap)+math.max(0,t-(tonumber(a[2]) or t))*rate)
if n<1 then return 0 end
redis.call('HSET',KEYS[1],'tokens',n-1,'last',t)
redis.call('EXPIRE',KEYS[1],math.ceil(cap/rate)+1)
return 1`)

func allow(ctx context.Context, k string) bool {
	n, e := bucket.Run(ctx, cache, []string{"ab:" + digest(secret)[:12] + ":" + k}, cfg.Burst, cfg.Rate).Int()
	return e == nil && n == 1
}
func valid(k APIKey, t time.Time) bool {
	return k.Revoked == nil && (k.Expires == nil || k.Expires.After(t))
}
func auth(w http.ResponseWriter, r *http.Request) (APIKey, bool) {
	var k APIKey
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	now := time.Now().UTC()
	if !ok || len(token) < 32 || db.Where("hash=?", digest(token)).First(&k).Error != nil || !valid(k, now) {
		fail(w, 401, "UNAUTHORIZED")
		return k, false
	}
	if !allow(r.Context(), "key:"+k.ID) || !allow(r.Context(), "user:"+k.Owner) {
		fail(w, 429, "RATE_LIMITED")
		return k, false
	}
	if k.Scope != "admin" && (strings.Contains(r.URL.Path, "/api-keys") || k.Scope == "read" && r.Method != "GET") {
		fail(w, 403, "FORBIDDEN")
		return k, false
	}
	if db.Model(&k).Update("last_used", now).Error != nil {
		fail(w, 503, "AUDIT_UNAVAILABLE")
		return k, false
	}
	return k, true
}
func finish(x *Execution) {
	end := time.Now().UTC()
	x.EndedAt = &end
	x.TimedOut = x.Status == "timeout" || x.Status == "queue_timeout"
	x.Cancelled = x.Status == "cancelled"
	if x.Status != "completed" && x.ErrorType == "" {
		x.ErrorType = x.Status
	}
	if x.StartedAt == nil {
		x.Queue = end.Sub(x.CreatedAt).Milliseconds()
	}
	e := db.Transaction(func(tx *gorm.DB) error {
		a := tx.Model(&Execution{}).Where("id=? AND status IN ?", x.ID, []string{"queued", "running"}).Updates(x)
		if a.Error != nil || a.RowsAffected == 0 {
			return a.Error
		}
		return tx.Create(&UsageRecord{ID: x.ID, Owner: x.Owner, Bytes: x.Bytes, Duration: x.Duration}).Error
	})
	if e != nil {
		slog.Error("audit failed", "execution_id", x.ID)
	}
}
