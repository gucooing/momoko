package biz

import (
	"testing"

	v1 "momoko/api/gen/v1"
)

func TestAccountLockoutIgnoresIP(t *testing.T) {
	cfg := &v1.LoginConfig{LockoutThreshold: 5, LockoutMinutes: 15}
	key := LoginAccountKey(&v1.LoginRequest{Identity: &v1.LoginRequest_Username{Username: " Admin-Lock-Test "}})
	if key != "admin-lock-test" {
		t.Fatalf("key = %q", key)
	}
	threshold, _ := accountLockout(cfg)
	if threshold != 20 {
		t.Fatalf("threshold = %d", threshold)
	}
	for i := int32(0); i < threshold-1; i++ {
		RecordAccountLoginFailure(key, cfg)
	}
	if _, locked := AccountLoginLocked(key); locked {
		t.Fatal("locked before threshold")
	}
	RecordAccountLoginFailure(key, cfg)
	left, locked := AccountLoginLocked(key)
	if !locked || left <= 0 {
		t.Fatal("not locked at threshold")
	}
	// 锁定期间从登录过的设备成功登录，不能把计数清掉
	ClearAccountLoginFailures(key)
	if _, locked := AccountLoginLocked(key); !locked {
		t.Fatal("success during lock cleared the lock")
	}
}

func TestAccountLockoutAppliesWhenIPLockoutDisabled(t *testing.T) {
	cfg := &v1.LoginConfig{}
	threshold, lockFor := accountLockout(cfg)
	if threshold != accountLockoutMin || lockFor <= 0 {
		t.Fatalf("threshold=%d lockFor=%v", threshold, lockFor)
	}
	key := "disabled-ip-lockout-test"
	for i := int32(0); i < threshold; i++ {
		RecordAccountLoginFailure(key, cfg)
	}
	if _, locked := AccountLoginLocked(key); !locked {
		t.Fatal("not locked")
	}
}

func TestClearAccountLoginFailuresBeforeLock(t *testing.T) {
	cfg := &v1.LoginConfig{LockoutThreshold: 5, LockoutMinutes: 15}
	key := "clear-before-lock-test"
	for i := 0; i < 10; i++ {
		RecordAccountLoginFailure(key, cfg)
	}
	ClearAccountLoginFailures(key)
	threshold, _ := accountLockout(cfg)
	for i := int32(0); i < threshold-1; i++ {
		RecordAccountLoginFailure(key, cfg)
	}
	if _, locked := AccountLoginLocked(key); locked {
		t.Fatal("count was not cleared by success")
	}
}
