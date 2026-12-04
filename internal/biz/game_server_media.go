package biz

import (
	"context"
	"encoding/json"
	"path"
	"strings"
	"time"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/pkg/auth"
	"momoko/pkg/response"
	"momoko/pkg/secretbox"
)

// 服务器的应用图标与应用背景：管理员在服务器「接入设置」里上传，是服务器图标与背景唯一的来源——管理端、通行证与启动器
// 都只显示这两个链接（GameServerBrief.app_icon / app_background），没有上传时显示空白占位。文件由浏览器直传到储存
// （系统设置 · 储存选用的对象存储来源，放在 app/ 下），Momoko 只保存公开链接与对象 key，换文件或删除时删掉旧文件。

const (
	AppMediaIcon       = "icon"
	AppMediaBackground = "background"

	appMediaPresignTTL = 30 * time.Minute
)

var (
	ErrAppMediaStorage = response.BadRequest("还没有设置储存（系统设置 · 储存）")
	ErrAppMediaKind    = response.BadRequest("只能上传应用图标或应用背景")
	ErrAppMediaSize    = response.BadRequest("文件是空的")
	ErrAppMediaTicket  = response.BadRequest("上传凭证无效或已过期，请重新上传")
	ErrAppMediaMissing = response.BadRequest("文件还没有上传到储存，请重新上传")
)

// appMediaTicket 一次直传的上传凭证（加密后交给前端，完成上传时原样带回）。
type appMediaTicket struct {
	Server string `json:"sv"`
	Kind   string `json:"kd"`
	Key    string `json:"k"`
	Size   int64  `json:"s"`
	Exp    int64  `json:"e"`
}

func validAppMediaKind(kind string) bool { return kind == AppMediaIcon || kind == AppMediaBackground }

// appMediaExt 对象扩展名：原文件名的扩展名（只留小写字母和数字），没有时为 bin。
func appMediaExt(fileName string) string {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(strings.TrimSpace(fileName)), "."))
	if ext == "" || len(ext) > 16 {
		return "bin"
	}
	for _, c := range ext {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return "bin"
		}
	}
	return ext
}

// PresignAppMedia 签发一次图标 / 背景的直传地址与上传凭证。不限文件类型与大小；对象 key 为 app/<uuid>.<原扩展名>，
// Content-Type 用浏览器给出的类型（没有时为 application/octet-stream）。
func (uc *GameServerUsecase) PresignAppMedia(ctx context.Context, req *v1.PresignGameServerAppMediaRequest) (*v1.PresignGameServerAppMediaResponse, error) {
	if _, err := uc.Get(ctx, req.Id); err != nil {
		return nil, err
	}
	if !validAppMediaKind(req.Kind) {
		return nil, ErrAppMediaKind
	}
	if req.Size <= 0 {
		return nil, ErrAppMediaSize
	}
	contentType := strings.TrimSpace(req.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	store, err := uc.configUc.mediaStore(ctx)
	if err != nil {
		return nil, err
	}
	if store == nil {
		return nil, ErrAppMediaStorage
	}
	uploadURL, key, err := presignMedia(ctx, store, AppMediaDir, appMediaExt(req.FileName), contentType, req.Size, appMediaPresignTTL)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(appMediaTicket{Server: req.Id, Kind: req.Kind, Key: key, Size: req.Size, Exp: time.Now().Add(appMediaPresignTTL).Unix()})
	if err != nil {
		return nil, ErrSystem(err)
	}
	token, err := secretbox.New(auth.AuthSecretKey).Encrypt(string(raw))
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.PresignGameServerAppMediaResponse{UploadUrl: uploadURL, Token: token}, nil
}

// CompleteAppMedia 校验上传凭证（这台服务器、未过期）与文件（已上传、大小一致）后换上新文件。
func (uc *GameServerUsecase) CompleteAppMedia(ctx context.Context, id, token string) (*gen.GameServer, error) {
	plain, err := secretbox.New(auth.AuthSecretKey).Decrypt(strings.TrimSpace(token))
	if err != nil {
		return nil, ErrAppMediaTicket
	}
	var ticket appMediaTicket
	if err := json.Unmarshal([]byte(plain), &ticket); err != nil || ticket.Server != id || ticket.Key == "" || !validAppMediaKind(ticket.Kind) {
		return nil, ErrAppMediaTicket
	}
	// 直传地址过期后对象已无法再写入；多留一会儿给慢速上传收尾。
	if time.Now().Unix() > ticket.Exp+int64(appMediaPresignTTL/time.Second) {
		return nil, ErrAppMediaTicket
	}
	store, err := uc.configUc.mediaStore(ctx)
	if err != nil {
		return nil, err
	}
	if store == nil {
		return nil, ErrAppMediaStorage
	}
	if !uploaded(ctx, store, ticket.Key, ticket.Size) {
		return nil, ErrAppMediaMissing
	}
	s, err := uc.setAppMedia(ctx, id, ticket.Kind, store.PublicURL(ticket.Key), ticket.Key)
	if err != nil {
		uc.configUc.deleteMedia(ctx, ticket.Key)
		return nil, err
	}
	return s, nil
}

// DeleteAppMedia 清除图标或背景，并删掉储存里的文件。
func (uc *GameServerUsecase) DeleteAppMedia(ctx context.Context, id, kind string) (*gen.GameServer, error) {
	if !validAppMediaKind(kind) {
		return nil, ErrAppMediaKind
	}
	return uc.setAppMedia(ctx, id, kind, "", "")
}

// setAppMedia 换上（link 为空时清除）一台服务器的图标或背景，成功后删掉被替换的旧文件。
func (uc *GameServerUsecase) setAppMedia(ctx context.Context, id, kind, link, key string) (*gen.GameServer, error) {
	s, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	var old string
	if kind == AppMediaIcon {
		old = s.AppIconKey
		s.AppIcon, s.AppIconKey = link, key
	} else {
		old = s.AppBackgroundKey
		s.AppBackground, s.AppBackgroundKey = link, key
	}
	updated, err := uc.repo.Update(ctx, s)
	if err != nil {
		return nil, ErrSystem(err)
	}
	uc.forget(id)
	if old != "" && old != key {
		uc.configUc.deleteMedia(ctx, old)
	}
	return updated, nil
}
