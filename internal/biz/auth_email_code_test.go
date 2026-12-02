package biz

import (
	"testing"
	"time"
)

func issueTestCode(t *testing.T, a *AuthUsecase, email string) string {
	t.Helper()
	var sent string
	if err := a.IssueEmailCode(email, EmailCodeTypeLogin, func(code string) error {
		sent = code
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return sent
}

func wrongCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

func TestVerifyEmailCodeSpentAfterMaxAttempts(t *testing.T) {
	a := NewAuthUsecase(nil, nil)
	code := issueTestCode(t, a, "owner@example.com")
	for i := 0; i < EmailCodeMaxAttempts; i++ {
		if err := a.VerifyEmailCode("owner@example.com", wrongCode(code), EmailCodeTypeLogin); err != ErrEmailCodeInvalid {
			t.Fatalf("attempt %d: err = %v", i, err)
		}
	}
	// 错满次数后，正确的验证码也不能用了
	if err := a.VerifyEmailCode("owner@example.com", code, EmailCodeTypeLogin); err != ErrEmailCodeInvalid {
		t.Fatalf("code still usable after %d wrong attempts", EmailCodeMaxAttempts)
	}
}

func TestVerifyEmailCodeAcceptsBeforeLimitAndConsumes(t *testing.T) {
	a := NewAuthUsecase(nil, nil)
	code := issueTestCode(t, a, "Owner@Example.com")
	for i := 0; i < EmailCodeMaxAttempts-1; i++ {
		_ = a.VerifyEmailCode("owner@example.com", wrongCode(code), EmailCodeTypeLogin)
	}
	if err := a.VerifyEmailCode("owner@example.com", " "+code+" ", EmailCodeTypeLogin); err != nil {
		t.Fatalf("valid code rejected: %v", err)
	}
	if err := a.VerifyEmailCode("owner@example.com", code, EmailCodeTypeLogin); err != ErrEmailCodeInvalid {
		t.Fatal("code reusable after success")
	}
}

func TestVerifyEmailCodeExpiryNotExtendedByGuessing(t *testing.T) {
	a := NewAuthUsecase(nil, nil)
	code := issueTestCode(t, a, "owner@example.com")
	entry, ok := a.emailCodes.Get(emailCodeCacheKey(EmailCodeTypeLogin, "owner@example.com"))
	if !ok {
		t.Fatal("code not stored")
	}
	entry.expires = time.Now().Add(-time.Second)
	if err := a.VerifyEmailCode("owner@example.com", code, EmailCodeTypeLogin); err != ErrEmailCodeInvalid {
		t.Fatal("expired code accepted")
	}
}
