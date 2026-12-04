package biz

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/passportinvite"
)

// 游戏邀请（见 design/game/PASSPORT.md 第 2 节）：一个邀请只对应一台服务器，接受后得到这台服务器的使用权限。
// open 多人邀请拿到就能用（次数上限 0 不限）；personal 指定人邀请只给一个人用一次（指定已有用户，或邮箱相同的通行证）。

const (
	// inviteCodeAlphabet / inviteCodeLen 生成的邀请码：10 位，去掉容易看错的字符。
	inviteCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ23456789"
	inviteCodeLen      = 10
	// inviteRateLimit / inviteRateWindow 邀请页按邀请码查询的限流（按 IP）。
	inviteRateLimit  = 60
	inviteRateWindow = 10 * time.Minute
)

// 邀请的状态。
const (
	inviteActive  = "active"
	inviteUsedUp  = "used_up"
	inviteExpired = "expired"
	inviteRevoked = "revoked"
)

// 邀请页上「我的情况」。
const (
	inviteCanAccept = "can_accept"
	inviteHasAccess = "has_access"
	inviteNotForYou = "not_for_you"
	inviteInvalid   = "invalid"
)

// normalizeInviteCode 邀请码比较时不区分大小写，保存与查询都用大写。
func normalizeInviteCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// newInviteCode 生成一个邀请码（均匀分布）。
func newInviteCode() (string, error) {
	var b strings.Builder
	n := big.NewInt(int64(len(inviteCodeAlphabet)))
	for i := 0; i < inviteCodeLen; i++ {
		k, err := rand.Int(rand.Reader, n)
		if err != nil {
			return "", err
		}
		b.WriteByte(inviteCodeAlphabet[k.Int64()])
	}
	return b.String(), nil
}

// inviteState 邀请现在的状态。
func inviteState(i *gen.PassportInvite, now time.Time) string {
	switch {
	case i.Revoked:
		return inviteRevoked
	case i.ExpiresAt != nil && !now.Before(*i.ExpiresAt):
		return inviteExpired
	case i.MaxUses > 0 && i.Used >= i.MaxUses:
		return inviteUsedUp
	default:
		return inviteActive
	}
}

// inviteFor 邀请是不是给这个用户的：多人邀请谁都行；指定人邀请只给指定的用户，或邮箱相同（不区分大小写）的通行证。
func inviteFor(i *gen.PassportInvite, u *gen.PassportUser) bool {
	if i.Kind == passportinvite.KindOpen {
		return true
	}
	if i.UserID != "" {
		return i.UserID == u.ID
	}
	return i.Email != "" && strings.EqualFold(i.Email, u.Email)
}

// inviteByCode 按邀请码找邀请与它的服务器（不存在、服务器已删除时为 ErrPassportInviteInvalid）。
func (uc *PassportUsecase) inviteByCode(ctx context.Context, code string) (*gen.PassportInvite, *gen.GameServer, error) {
	code = normalizeInviteCode(code)
	if code == "" || len(code) > 64 {
		return nil, nil, ErrPassportInviteInvalid
	}
	inv, err := uc.repo.GetInviteByCode(ctx, code)
	if gen.IsNotFound(err) {
		return nil, nil, ErrPassportInviteInvalid
	}
	if err != nil {
		return nil, nil, ErrSystem(err)
	}
	s, err := uc.servers.Get(ctx, inv.ServerID)
	if errors.Is(err, ErrGameServerNotFound) {
		return nil, nil, ErrPassportInviteInvalid
	}
	if err != nil {
		return nil, nil, err
	}
	return inv, s, nil
}

func (uc *PassportUsecase) inviteInfo(ctx context.Context, inv *gen.PassportInvite, s *gen.GameServer) *v1.PassportInviteInfo {
	return &v1.PassportInviteInfo{
		Code:      inv.Code,
		Server:    uc.servers.Brief(ctx, s),
		Kind:      string(inv.Kind),
		State:     inviteState(inv, time.Now()),
		ExpiresAt: tsOrNil(inv.ExpiresAt),
		Email:     inv.Email,
	}
}

// inviteStatus 用户能不能接受这个邀请（g 为他在这台服务器上的使用权限，没有为 nil）。
func inviteStatus(inv *gen.PassportInvite, u *gen.PassportUser, g *gen.PassportGrant, now time.Time) string {
	switch {
	case g != nil:
		return inviteHasAccess
	case inviteState(inv, now) != inviteActive:
		return inviteInvalid
	case !inviteFor(inv, u):
		return inviteNotForYou
	default:
		return inviteCanAccept
	}
}

// Invite 邀请页（不用登录）：邀请的服务器与状态。按 IP 限流，防止穷举邀请码。
func (uc *PassportUsecase) Invite(ctx context.Context, code string) (*v1.PassportInviteInfo, error) {
	if !uc.inviteRate.allow(PassportClientOf(ctx).IP, time.Now()) {
		return nil, ErrPassportTooManyRequests
	}
	inv, s, err := uc.inviteByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return uc.inviteInfo(ctx, inv, s), nil
}

// CheckInvite 邀请页（已登录）：同上，并带上我能不能接受。
func (uc *PassportUsecase) CheckInvite(ctx context.Context, userID, code string) (*v1.PassportInviteInfo, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !uc.inviteRate.allow(PassportClientOf(ctx).IP, time.Now()) {
		return nil, ErrPassportTooManyRequests
	}
	inv, s, err := uc.inviteByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	g, err := grantOf(ctx, uc.repo, u.ID, s.ID)
	if err != nil {
		return nil, err
	}
	out := uc.inviteInfo(ctx, inv, s)
	out.Status = inviteStatus(inv, u, g, time.Now())
	return out, nil
}

// AcceptInvite 接受邀请：占用一次并写入使用权限。已经有使用权限时直接成功、不占次数；
// 邀请不可用时 ErrPassportInviteInvalid；不是给我的 ErrPassportInviteNotForYou。
func (uc *PassportUsecase) AcceptInvite(ctx context.Context, userID, code string) (*v1.PassportInviteInfo, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	inv, s, err := uc.inviteByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	g, err := grantOf(ctx, uc.repo, u.ID, s.ID)
	if err != nil {
		return nil, err
	}
	switch inviteStatus(inv, u, g, now) {
	case inviteInvalid:
		return nil, ErrPassportInviteInvalid
	case inviteNotForYou:
		return nil, ErrPassportInviteNotForYou
	case inviteCanAccept:
		ok, err := uc.repo.AcceptInvite(ctx, inv, newInviteGrant(u.ID, inv), now)
		switch {
		case err != nil && gen.IsConstraintError(err):
			// 同时接受了两次：另一次已经写进去了
		case err != nil:
			return nil, ErrSystem(err)
		case !ok:
			return nil, ErrPassportInviteInvalid
		}
		if inv, err = uc.repo.GetInvite(ctx, inv.ID); err != nil {
			return nil, ErrSystem(err)
		}
	}
	out := uc.inviteInfo(ctx, inv, s)
	out.Status = inviteHasAccess
	return out, nil
}

// newInviteGrant 接受邀请得到的使用权限。
func newInviteGrant(userID string, inv *gen.PassportInvite) *gen.PassportGrant {
	return &gen.PassportGrant{
		ID:       uuid.NewString(),
		UserID:   userID,
		ServerID: inv.ServerID,
		InviteID: inv.ID,
	}
}

// registerInvite 注册时用的邀请：要可用；指定已有用户的邀请不能用来注册，指定邮箱的要用那个邮箱注册。
func (uc *PassportUsecase) registerInvite(ctx context.Context, code, email string) (*gen.PassportInvite, error) {
	inv, _, err := uc.inviteByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if inviteState(inv, time.Now()) != inviteActive {
		return nil, ErrPassportInviteInvalid
	}
	if inv.Kind == passportinvite.KindPersonal && (inv.UserID != "" || !strings.EqualFold(inv.Email, strings.TrimSpace(email))) {
		return nil, ErrPassportInviteNotForYou
	}
	return inv, nil
}
