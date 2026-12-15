package emailcode

import (
	"testing"
	"time"
)

func testStore() *Store {
	return New(Policy{Length: 6, TTL: time.Minute, Resend: time.Minute, MaxFails: 3})
}

func TestIssueAndVerify(t *testing.T) {
	s := testStore()
	code, wait, err := s.Issue("k")
	if err != nil || wait != 0 || len(code) != 6 {
		t.Fatalf("Issue = %q, %v, %v", code, wait, err)
	}
	if !s.Verify("k", " "+code+" ") {
		t.Fatal("correct code rejected")
	}
	if s.Verify("k", code) {
		t.Fatal("code accepted twice")
	}
}

func TestResendInterval(t *testing.T) {
	s := testStore()
	if _, _, err := s.Issue("k"); err != nil {
		t.Fatal(err)
	}
	if _, wait, _ := s.Issue("k"); wait <= 0 {
		t.Fatal("second issue within resend interval was allowed")
	}
	s.Revoke("k")
	if _, wait, _ := s.Issue("k"); wait != 0 {
		t.Fatal("issue after revoke was throttled")
	}
}

func TestMaxFails(t *testing.T) {
	s := testStore()
	code, _, _ := s.Issue("k")
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for i := 0; i < 3; i++ {
		if s.Verify("k", wrong) {
			t.Fatal("wrong code accepted")
		}
	}
	if s.Verify("k", code) {
		t.Fatal("code still valid after MaxFails wrong attempts")
	}
}

func TestExpired(t *testing.T) {
	s := New(Policy{Length: 6, TTL: time.Millisecond, Resend: time.Minute, MaxFails: 3})
	code, _, _ := s.Issue("k")
	time.Sleep(5 * time.Millisecond)
	if s.Verify("k", code) {
		t.Fatal("expired code accepted")
	}
}

func TestKeysAreSeparate(t *testing.T) {
	s := testStore()
	a, _, _ := s.Issue("login:a@example.com")
	if s.Verify("reset:a@example.com", a) {
		t.Fatal("code accepted for another key")
	}
}
