package biz

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	v1 "momoko/api/gen/v1"
	"momoko/pkg/cache"
	"momoko/pkg/response"
	"momoko/pkg/utils"
)

// 登录失败锁定：按「账号 + IP」计数，连续失败达到系统设置里的次数后，在锁定时长内拒绝该 IP 再尝试该账号。
// 计数保存在内存里（进程重启清零），成功登录即清除。

type loginAttempt struct {
	fails       int32
	last        time.Time
	lockedUntil time.Time
}

var (
	loginAttempts   = cache.New[string, *loginAttempt](24 * time.Hour)
	loginAttemptsMu sync.Mutex
)

// LoginAttemptKey 由登录标识（用户名 / 邮箱）与客户端 IP 组成计数键。
func LoginAttemptKey(ctx context.Context, req *v1.LoginRequest) string {
	identity := req.GetUsername()
	if identity == "" {
		identity = req.GetEmail()
	}
	return strings.ToLower(strings.TrimSpace(identity)) + "|" + utils.ClientIPFromContext(ctx)
}

// CheckLoginLocked 处于锁定期时返回错误（告知剩余分钟数）。
func CheckLoginLocked(key string, cfg *v1.LoginConfig) error {
	if cfg.GetLockoutThreshold() <= 0 {
		return nil
	}
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	a, ok := loginAttempts.Get(key)
	if !ok || a == nil || !time.Now().Before(a.lockedUntil) {
		return nil
	}
	return loginLockedError(time.Until(a.lockedUntil))
}

// RecordLoginFailure 记一次失败；达到阈值时进入锁定并返回锁定错误，否则返回 nil。
func RecordLoginFailure(key string, cfg *v1.LoginConfig) error {
	threshold := cfg.GetLockoutThreshold()
	if threshold <= 0 {
		return nil
	}
	lockFor := time.Duration(cfg.GetLockoutMinutes()) * time.Minute
	if lockFor <= 0 {
		lockFor = 15 * time.Minute
	}
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	now := time.Now()
	a, ok := loginAttempts.Get(key)
	// 距上次失败已超过一个锁定周期，重新计数
	if !ok || a == nil || now.Sub(a.last) > lockFor {
		a = &loginAttempt{}
	}
	a.fails++
	a.last = now
	if a.fails >= threshold {
		a.fails = 0
		a.lockedUntil = now.Add(lockFor)
		loginAttempts.Set(key, a)
		return loginLockedError(lockFor)
	}
	loginAttempts.Set(key, a)
	return nil
}

// ClearLoginFailures 登录成功后清除计数。
func ClearLoginFailures(key string) {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	loginAttempts.Del(key)
}

// 按账号的失败计数：「账号 + IP」的锁定挡不住每次换一个 IP 的爆破，所以同一账号不管从哪来，
// 一个锁定周期内失败满 accountLockoutThreshold 次就锁住这个账号；锁定期间只有以前在这个账号上
// 成功登录过的设备（device_id）还能登录，免得攻击者一直猜错就能把管理员挡在外面。
// 登录失败锁定在系统设置里关掉时这里也照样生效（阈值取下限）。
const (
	accountLockoutFactor = 4
	accountLockoutMin    = 20
)

var accountAttempts = cache.New[string, *loginAttempt](24 * time.Hour)

// LoginAccountKey 按账号计数的键：只有登录标识（用户名 / 邮箱），不含 IP。
func LoginAccountKey(req *v1.LoginRequest) string {
	identity := req.GetUsername()
	if identity == "" {
		identity = req.GetEmail()
	}
	return strings.ToLower(strings.TrimSpace(identity))
}

func accountLockout(cfg *v1.LoginConfig) (int32, time.Duration) {
	threshold := cfg.GetLockoutThreshold() * accountLockoutFactor
	if threshold < accountLockoutMin {
		threshold = accountLockoutMin
	}
	lockFor := time.Duration(cfg.GetLockoutMinutes()) * time.Minute
	if lockFor <= 0 {
		lockFor = 15 * time.Minute
	}
	return threshold, lockFor
}

// AccountLoginLocked 账号是否处于按账号的锁定中，返回剩余时长。
func AccountLoginLocked(key string) (time.Duration, bool) {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	a, ok := accountAttempts.Get(key)
	if !ok || a == nil {
		return 0, false
	}
	left := time.Until(a.lockedUntil)
	return left, left > 0
}

// RecordAccountLoginFailure 给账号记一次失败，满阈值时锁住账号。
func RecordAccountLoginFailure(key string, cfg *v1.LoginConfig) {
	threshold, lockFor := accountLockout(cfg)
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	now := time.Now()
	a, ok := accountAttempts.Get(key)
	if !ok || a == nil || (now.Sub(a.last) > lockFor && !now.Before(a.lockedUntil)) {
		a = &loginAttempt{}
	}
	a.fails++
	a.last = now
	if a.fails >= threshold {
		a.fails = 0
		a.lockedUntil = now.Add(lockFor)
	}
	accountAttempts.Set(key, a)
}

// ClearAccountLoginFailures 登录成功后清掉账号的失败计数；账号正锁着时（锁定期间从登录过的设备进来）不清，
// 否则主人每登录一次攻击者就又能猜一轮。
func ClearAccountLoginFailures(key string) {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	if a, ok := accountAttempts.Get(key); ok && a != nil && time.Now().Before(a.lockedUntil) {
		return
	}
	accountAttempts.Del(key)
}

// ErrAccountLoginLocked 账号被按账号锁定时的提示。
func ErrAccountLoginLocked(left time.Duration) error {
	minutes := int(math.Ceil(left.Minutes()))
	if minutes < 1 {
		minutes = 1
	}
	return response.BadRequest(fmt.Sprintf("这个账号最近登录失败次数过多，已暂时锁定，请 %d 分钟后再试；以前登录过的设备不受影响", minutes))
}

// IsLoginCredentialError 判断是否为凭据类失败（只有这类失败计入锁定）。
func IsLoginCredentialError(err error) bool {
	return err == ErrInvalidPassword || err == ErrAdminNotFound || err == ErrEmailCodeInvalid
}

func loginLockedError(left time.Duration) error {
	minutes := int(math.Ceil(left.Minutes()))
	if minutes < 1 {
		minutes = 1
	}
	return response.BadRequest(fmt.Sprintf("登录失败次数过多，请 %d 分钟后再试", minutes))
}
