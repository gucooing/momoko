package data

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"momoko/internal/data/ent/gen"
	entuser "momoko/internal/data/ent/gen/user"
	authpkg "momoko/pkg/auth"
	"momoko/pkg/nodeauth"
)

func newAPIKeyTestClient(t *testing.T) *gen.Client {
	t.Helper()
	prev := authpkg.AuthSecretKey
	authpkg.AuthSecretKey = "test-secret-for-api-key-encryption-0123456789"
	t.Cleanup(func() { authpkg.AuthSecretKey = prev })
	db, err := gen.Open("sqlite3", "file:"+uuid.NewString()+"?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Schema.Create(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.User.Create().
		SetID("u1").
		SetUsername("owner").
		SetPassword("x").
		SetEmail("owner@example.com").
		SetName("owner").
		SetStatus(entuser.StatusActive).
		Save(context.Background()); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestAPIKeyStoredEncrypted(t *testing.T) {
	db := newAPIKeyTestClient(t)
	repo := &UserAPIKeyRepo{data: &Data{db: db}}
	ctx := context.Background()
	const plain = "mk-abcdefghijklmnopqrstuvwxyz012345"

	created, err := repo.CreateUserAPIKey(ctx, "u1", "k", "", plain, nil, []string{"agent:manage"})
	if err != nil {
		t.Fatal(err)
	}
	if created.APIKey != plain {
		t.Fatalf("returned key = %q", created.APIKey)
	}
	raw, err := db.UserAPIKey.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw.APIKey, "v1:") || strings.Contains(raw.APIKey, plain) {
		t.Fatalf("stored in plaintext: %q", raw.APIKey)
	}
	byKeyID, err := repo.GetAPIKeyByKeyID(ctx, nodeauth.KeyID(plain))
	if err != nil || byKeyID.APIKey != plain {
		t.Fatalf("lookup by key id: %v %q", err, byKeyID.APIKey)
	}

	// 主密钥换了：解不开时是空串，不能再用来鉴权
	authpkg.AuthSecretKey = "another-secret-another-secret-another-secret"
	again, err := repo.GetAPIKeyByKeyID(ctx, nodeauth.KeyID(plain))
	if err != nil || again.APIKey != "" {
		t.Fatalf("wrong master key should give empty key, got %q", again.APIKey)
	}
}

func TestEncryptLegacyAPIKeys(t *testing.T) {
	db := newAPIKeyTestClient(t)
	ctx := context.Background()
	const plain = "mk-legacylegacylegacylegacylegacy1"
	item, err := db.UserAPIKey.Create().
		SetID(uuid.NewString()).
		SetUserID("u1").
		SetName("old").
		SetAPIKey(plain).
		SetKeyID(nodeauth.KeyID(plain)).
		SetPermissions([]string{}).
		Save(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := encryptLegacyAPIKeys(ctx, db); err != nil {
		t.Fatal(err)
	}
	raw, err := db.UserAPIKey.Get(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw.APIKey, "v1:") {
		t.Fatalf("legacy key not encrypted: %q", raw.APIKey)
	}
	if !raw.UpdateTime.Equal(item.UpdateTime) {
		t.Fatal("update_time changed")
	}
	if got := openAPIKey(raw).APIKey; got != plain {
		t.Fatalf("decrypted = %q", got)
	}
	// 再跑一次不会重复加密
	if err := encryptLegacyAPIKeys(ctx, db); err != nil {
		t.Fatal(err)
	}
	raw2, _ := db.UserAPIKey.Get(ctx, item.ID)
	if openAPIKey(raw2).APIKey != plain {
		t.Fatal("double encrypted")
	}
}
