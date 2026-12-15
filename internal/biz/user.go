package biz

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/user"
	"momoko/pkg/auth"
	"momoko/pkg/response"
)

type UserRepo interface {
	FindByName(ctx context.Context, name string) (*gen.User, error)
	FindByEmail(ctx context.Context, email string) (*gen.User, error)
	FindByID(ctx context.Context, id string) (*gen.User, error)
	// ListUsers 分页列出；counts 按关键字、角色统计（不受状态筛选影响）。
	ListUsers(ctx context.Context, page, pageSize int64, filter UserListFilter) ([]*gen.User, int64, *UserListCounts, error)
	// CreateUser / UpdateUser 的 roleIDs 为空时分配内置「无权限」角色。
	CreateUser(ctx context.Context, userInfo *gen.User, roleIDs []string) (*gen.User, error)
	UpdateUser(ctx context.Context, userInfo *gen.User, roleIDs []string) (*gen.User, error)
	DeleteUser(ctx context.Context, userIds []string) error
	UpdatePassword(ctx context.Context, userId string, passwordHash string) (*gen.User, error)
	UpdateMe(ctx context.Context, userId string, req *v1.UpdateMeRequest) (*gen.User, error)
	// SetAvatar 设置头像链接与对象 key（只由头像直传完成时调用）。
	SetAvatar(ctx context.Context, userId, avatar, avatarKey string) (*gen.User, error)
	TouchLastLogin(ctx context.Context, userId, ip, method string) error
	// SaveAppearance 保存个人外观偏好（JSON，见 user_appearance.go）。
	SaveAppearance(ctx context.Context, userId string, appearance string) error
	// BatchUpdateUsers 批量修改状态 / 角色集合（nil 表示不修改；角色集合为替换），返回实际修改的行数。
	BatchUpdateUsers(ctx context.Context, userIds []string, status *user.Status, roleIDs *[]string) (int64, error)
}

// BuiltinAdminUserID 初始化时创建的内置超级管理员账号 id（见 data/initialize.go）。
const BuiltinAdminUserID = "admin_1"

var (
	ErrBuiltinUserProtected = response.BadRequest("内置超级管理员不能删除、停用或修改角色")
	ErrUserIdsEmpty         = response.BadRequest("请选择用户")
	ErrBatchUpdateEmpty     = response.BadRequest("没有需要修改的内容")
)

// UserListFilter 用户列表筛选条件。
type UserListFilter struct {
	Status *user.Status
	// Keywords 匹配用户名 / 昵称 / 邮箱 / 最近登录 IP
	Keywords *string
	RoleID   *string
}

// UserListCounts 用户列表统计。
type UserListCounts struct {
	Active     int64
	Inactive   int64
	TodayLogin int64
}

type UserUsecase struct {
	user   UserRepo
	auth   AuthRepo
	config *ConfigUsecase // 头像储存
	theme  *ThemeUsecase
}

func NewUserUsecase(user UserRepo, auth AuthRepo, config *ConfigUsecase, theme *ThemeUsecase) *UserUsecase {
	return &UserUsecase{
		user:   user,
		auth:   auth,
		config: config,
		theme:  theme,
	}
}

func (u *UserUsecase) FindByEmail(ctx context.Context, email string) (*gen.User, error) {
	return u.user.FindByEmail(ctx, email)
}

func (u *UserUsecase) UserInfo(ctx context.Context, userId string) (*v1.UserInfo, error) {
	userDb, err := u.user.FindByID(ctx, userId)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, ErrAdminNotFound
		}
		return nil, ErrSystem(err)
	}
	return u.toUserInfo(userDb), nil
}

func (u *UserUsecase) UpdateMe(ctx context.Context, userId string, req *v1.UpdateMeRequest) (*v1.UserInfo, error) {
	info, err := u.user.UpdateMe(ctx, userId, req)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return u.toUserInfo(info), nil
}

// PresignMyAvatarUpload 签发头像直传与上传凭证：浏览器把图片直接 PUT 到对象存储，再凭凭证完成上传。
func (u *UserUsecase) PresignMyAvatarUpload(ctx context.Context, userId, contentType string, size int64) (*v1.PresignMyAvatarUploadResponse, error) {
	put, token, err := u.config.presignAvatar(ctx, userId, contentType, size)
	if err != nil {
		return nil, err
	}
	return &v1.PresignMyAvatarUploadResponse{UploadUrl: put.URL, UploadToken: token, UploadHeaders: put.Headers}, nil
}

// CompleteMyAvatarUpload 凭上传凭证把对象存储里新传的图片设为自己的头像，并删除之前的头像。
func (u *UserUsecase) CompleteMyAvatarUpload(ctx context.Context, userId, token string) (*v1.UserInfo, error) {
	current, err := u.user.FindByID(ctx, userId)
	if err != nil {
		return nil, ErrSystem(err)
	}
	link, key, err := u.config.completeAvatar(ctx, userId, token)
	if err != nil {
		return nil, err
	}
	info, err := u.user.SetAvatar(ctx, userId, link, key)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if current.AvatarKey != key {
		u.config.deleteMedia(ctx, current.AvatarKey)
	}
	return u.toUserInfo(info), nil
}

// AvatarUploadEnabled 是否允许更换头像（系统设置 · 储存选好了来源）。
func (u *UserUsecase) AvatarUploadEnabled(ctx context.Context) bool {
	return u.config.AvatarUploadEnabled(ctx)
}

func (u *UserUsecase) ListUsers(ctx context.Context, req *v1.ListUserRequest) ([]*v1.UserInfo, int64, *UserListCounts, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 10
	}
	if req.PageSize > 500 {
		req.PageSize = 500
	}

	var status *user.Status
	if req.Status != nil {
		status = new(u.toEntUserStatus(*req.Status))
	}

	userInfos, total, counts, err := u.user.ListUsers(ctx, req.Page, req.PageSize, UserListFilter{
		Status:   status,
		Keywords: req.Username,
		RoleID:   req.RoleId,
	})
	if err != nil {
		return nil, 0, nil, ErrSystem(err)
	}

	users := make([]*v1.UserInfo, 0, len(userInfos))
	for _, userInfo := range userInfos {
		users = append(users, u.toUserInfo(userInfo))
	}

	return users, total, counts, nil
}

func (u *UserUsecase) AddUser(ctx context.Context, req *v1.AddUserRequest) (*v1.UserInfo, error) {
	passwordHash, err := auth.HashPassword(req.Password)
	if err != nil {
		return nil, ErrSystem(err)
	}
	userInfo, err := u.user.CreateUser(ctx, &gen.User{
		ID:       fmt.Sprintf("user_z:%06d_%s", time.Now().Unix()%1000000, uuid.NewString()[:8]),
		Username: req.Username,
		Password: passwordHash,
		Email:    req.Email,
		Status:   u.toEntUserStatus(req.Status),
		Bio:      req.Bio,
		Name:     req.Name,
		Tags:     req.Tags,
	}, req.RoleIds)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return u.toUserInfo(userInfo), nil
}

func (u *UserUsecase) EditUser(ctx context.Context, req *v1.EditUserRequest) (*v1.UserInfo, error) {
	if req.UserId == BuiltinAdminUserID {
		current, err := u.user.FindByID(ctx, req.UserId)
		if err != nil {
			return nil, ErrSystem(err)
		}
		currentRoles := roleIDsOf(current)
		if req.Status != v1.UserStatus_Active || (len(req.RoleIds) > 0 && !sameRoleSet(req.RoleIds, currentRoles)) {
			return nil, ErrBuiltinUserProtected
		}
		req.RoleIds = currentRoles
	}
	status := u.toEntUserStatus(req.Status)
	userInfo, err := u.user.UpdateUser(ctx, &gen.User{
		ID:     req.UserId,
		Email:  req.Email,
		Status: status,
		Bio:    req.Bio,
		Name:   req.Name,
		Tags:   req.Tags,
	}, req.RoleIds)
	if err != nil {
		return nil, ErrSystem(err)
	}
	// 停用即下线：吊销全部会话，已签发的访问令牌随之失效
	if status != user.StatusActive {
		if err := u.auth.DeleteAuth(ctx, req.UserId, nil); err != nil {
			return nil, ErrSystem(err)
		}
	}
	return u.toUserInfo(userInfo), nil
}

func (u *UserUsecase) DeleteUser(ctx context.Context, userIds []string) error {
	for _, id := range userIds {
		if id == BuiltinAdminUserID {
			return ErrBuiltinUserProtected
		}
	}
	// 先记下头像对象 key，删号后按 key 尽力删掉对象存储里的头像。
	avatarKeys := make([]string, 0, len(userIds))
	for _, id := range userIds {
		if info, err := u.user.FindByID(ctx, id); err == nil && info.AvatarKey != "" {
			avatarKeys = append(avatarKeys, info.AvatarKey)
		}
	}
	if err := u.user.DeleteUser(ctx, userIds); err != nil {
		return ErrSystem(err)
	}
	for _, key := range avatarKeys {
		u.config.deleteMedia(ctx, key)
	}
	return nil
}

func (u *UserUsecase) UpdatePassword(ctx context.Context, userId, oldPassword, newPassword string) (*v1.UserInfo, error) {
	userDb, err := u.user.FindByID(ctx, userId)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, ErrAdminNotFound
		}
		return nil, ErrSystem(err)
	}
	if !auth.VerifyPassword(oldPassword, userDb.Password) {
		return nil, ErrInvalidPassword
	}
	if err = u.auth.DeleteAuth(ctx, userId, nil); err != nil {
		return nil, ErrSystem(err)
	}
	newHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return nil, ErrSystem(err)
	}
	info, err := u.user.UpdatePassword(ctx, userId, newHash)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return u.toUserInfo(info), nil
}

// BatchUpdateUsers 批量启用 / 停用 / 分配角色；内置超级管理员自动跳过。停用后立即踢下线。
func (u *UserUsecase) BatchUpdateUsers(ctx context.Context, req *v1.BatchUpdateUserRequest) (int64, int64, error) {
	if req.Status == nil && req.Roles == nil {
		return 0, 0, ErrBatchUpdateEmpty
	}
	ids := make([]string, 0, len(req.UserIds))
	seen := make(map[string]struct{}, len(req.UserIds))
	var skipped int64
	for _, id := range req.UserIds {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if id == BuiltinAdminUserID {
			skipped++
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		if skipped > 0 {
			return 0, skipped, ErrBuiltinUserProtected
		}
		return 0, 0, ErrUserIdsEmpty
	}
	var status *user.Status
	if req.Status != nil {
		status = new(u.toEntUserStatus(*req.Status))
	}
	var roleIDs *[]string
	if req.Roles != nil {
		roleIDs = &req.Roles.Ids
	}
	updated, err := u.user.BatchUpdateUsers(ctx, ids, status, roleIDs)
	if err != nil {
		return 0, skipped, ErrSystem(err)
	}
	if status != nil && *status != user.StatusActive {
		for _, id := range ids {
			_ = u.auth.DeleteAuth(ctx, id, nil)
		}
	}
	return updated, skipped, nil
}

// ResetPassword 管理员直接为用户设置新密码，并让该用户所有会话下线。
func (u *UserUsecase) ResetPassword(ctx context.Context, userId, password string) error {
	if password == "" {
		return ErrPasswordEmpty
	}
	if _, err := u.user.FindByID(ctx, userId); err != nil {
		if gen.IsNotFound(err) {
			return ErrAdminNotFound
		}
		return ErrSystem(err)
	}
	newHash, err := auth.HashPassword(password)
	if err != nil {
		return ErrSystem(err)
	}
	if _, err := u.user.UpdatePassword(ctx, userId, newHash); err != nil {
		return ErrSystem(err)
	}
	if authCtx, ok := auth.FromContext(ctx); !ok || authCtx.UserID != userId {
		_ = u.auth.DeleteAuth(ctx, userId, nil)
	}
	return nil
}

func (u *UserUsecase) toUserInfo(user *gen.User) *v1.UserInfo {
	info := &v1.UserInfo{
		UserId:     user.ID,
		Bio:        user.Bio,
		CreateTime: timestamppb.New(user.CreateTime),
		Email:      user.Email,
		Avatar:     user.Avatar,
		Name:       user.Name,
		Status:     u.toUserStatus(user.Status),
		Tags:       user.Tags,
		UpdateTime: timestamppb.New(user.UpdateTime),
		Username:   user.Username,
		Roles:      make([]*v1.UserRole, 0, len(user.Edges.Roles)),
	}
	for _, r := range user.Edges.Roles {
		info.Roles = append(info.Roles, &v1.UserRole{RoleId: r.ID, Name: r.Name, IsBuiltin: r.IsBuiltin})
	}
	info.Phone = user.Phone
	if user.LastLoginAt != nil {
		info.LastLoginTime = timestamppb.New(*user.LastLoginAt)
	}
	info.LastLoginIp = user.LastLoginIP
	info.LastLoginMethod = user.LastLoginMethod
	info.IsBuiltin = user.ID == BuiltinAdminUserID
	if user.PasswordUpdatedAt != nil {
		info.PasswordUpdateTime = timestamppb.New(*user.PasswordUpdatedAt)
	}

	return info
}

// roleIDsOf 返回用户已加载的角色 id。
func roleIDsOf(u *gen.User) []string {
	ids := make([]string, 0, len(u.Edges.Roles))
	for _, r := range u.Edges.Roles {
		ids = append(ids, r.ID)
	}
	return ids
}

// sameRoleSet 判断两个角色 id 集合是否相同（忽略顺序与重复）。
func sameRoleSet(a, b []string) bool {
	set := func(list []string) map[string]struct{} {
		m := make(map[string]struct{}, len(list))
		for _, id := range list {
			if id != "" {
				m[id] = struct{}{}
			}
		}
		return m
	}
	sa, sb := set(a), set(b)
	if len(sa) != len(sb) {
		return false
	}
	for id := range sa {
		if _, ok := sb[id]; !ok {
			return false
		}
	}
	return true
}

func (u *UserUsecase) toUserStatus(e user.Status) v1.UserStatus {
	switch e {
	case user.StatusActive:
		return v1.UserStatus_Active
	case user.StatusInactive:
		return v1.UserStatus_InActive
	default:
		return v1.UserStatus_InActive
	}
}

func (u *UserUsecase) toEntUserStatus(e v1.UserStatus) user.Status {
	switch e {
	case v1.UserStatus_Active:
		return user.StatusActive
	case v1.UserStatus_InActive:
		return user.StatusInactive
	default:
		return user.StatusInactive
	}
}
