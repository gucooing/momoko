package data

import (
	"context"
	"encoding/json"
	"fmt"
	authpkg "momoko/pkg/auth"
	"momoko/pkg/secretbox"
	"strconv"
	"strings"
	"sync"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/emailtemplate"
	"momoko/internal/data/ent/gen/systemconfig"
	"momoko/pkg/common"
	"momoko/pkg/response"

	"google.golang.org/protobuf/encoding/protojson"
)

type ConfigRepo struct {
	data *Data

	sync  sync.RWMutex
	cache map[common.ConfigKey]string
}

func NewConfigRepo(data *Data) biz.ConfigRepo {
	return &ConfigRepo{
		data:  data,
		sync:  sync.RWMutex{},
		cache: make(map[common.ConfigKey]string, common.ConfigsLen()),
	}
}

func (c *ConfigRepo) cacheGet(key common.ConfigKey) (string, bool) {
	c.sync.RLock()
	defer c.sync.RUnlock()
	v, ok := c.cache[key]
	return v, ok
}

func (c *ConfigRepo) Get(ctx context.Context, key common.ConfigKey) (string, error) {
	if value, ok := c.cacheGet(key); ok {
		return value, nil
	}

	c.sync.Lock()
	defer c.sync.Unlock()
	value, err := c.data.db.SystemConfig.Query().
		Where(systemconfig.KeyEQ(key.String())).
		Select(systemconfig.FieldValue).
		String(ctx)
	if err == nil {
		c.cache[key] = value
		return value, nil
	}
	if !gen.IsNotFound(err) {
		return "", err
	}

	value, err = c.GetWithDefault(ctx, key)
	if err != nil {
		return "", err
	}
	c.cache[key] = value
	return value, nil
}

func (c *ConfigRepo) LoginConfig(ctx context.Context) (*v1.LoginConfig, error) {
	registerEnabled, err := c.getBoolConfig(ctx, common.ConfigLoginRegisterEnabled)
	if err != nil {
		return nil, err
	}
	usernameLoginEnabled, err := c.getBoolConfig(ctx, common.ConfigLoginUsernameLoginEnabled)
	if err != nil {
		return nil, err
	}
	emailLoginEnabled, err := c.getBoolConfig(ctx, common.ConfigLoginEmailLoginEnabled)
	if err != nil {
		return nil, err
	}
	registerEmailVerificationRequired, err := c.getBoolConfig(ctx, common.ConfigLoginRegisterEmailVerificationRequired)
	if err != nil {
		return nil, err
	}
	accessTTL, err := c.getInt32Config(ctx, common.ConfigLoginAccessTokenTTLMinutes)
	if err != nil {
		return nil, err
	}
	refreshTTL, err := c.getInt32Config(ctx, common.ConfigLoginRefreshTokenTTLDays)
	if err != nil {
		return nil, err
	}
	lockoutThreshold, err := c.getInt32Config(ctx, common.ConfigLoginLockoutThreshold)
	if err != nil {
		return nil, err
	}
	lockoutMinutes, err := c.getInt32Config(ctx, common.ConfigLoginLockoutMinutes)
	if err != nil {
		return nil, err
	}

	return &v1.LoginConfig{
		RegisterEnabled:                   registerEnabled,
		UsernameLoginEnabled:              usernameLoginEnabled,
		EmailLoginEnabled:                 emailLoginEnabled,
		RegisterEmailVerificationRequired: registerEmailVerificationRequired,
		AccessTokenTtlMinutes:             accessTTL,
		RefreshTokenTtlDays:               refreshTTL,
		LockoutThreshold:                  lockoutThreshold,
		LockoutMinutes:                    lockoutMinutes,
	}, nil
}

func (c *ConfigRepo) UpdateLoginConfig(ctx context.Context, req *v1.UpdateLoginConfigRequest) (*v1.LoginConfig, error) {
	configs := map[common.ConfigKey]string{
		common.ConfigLoginRegisterEnabled:                   strconv.FormatBool(req.RegisterEnabled),
		common.ConfigLoginUsernameLoginEnabled:              strconv.FormatBool(req.UsernameLoginEnabled),
		common.ConfigLoginEmailLoginEnabled:                 strconv.FormatBool(req.EmailLoginEnabled),
		common.ConfigLoginRegisterEmailVerificationRequired: strconv.FormatBool(req.RegisterEmailVerificationRequired),
		common.ConfigLoginAccessTokenTTLMinutes:             strconv.FormatInt(int64(req.AccessTokenTtlMinutes), 10),
		common.ConfigLoginRefreshTokenTTLDays:               strconv.FormatInt(int64(req.RefreshTokenTtlDays), 10),
		common.ConfigLoginLockoutThreshold:                  strconv.FormatInt(int64(req.LockoutThreshold), 10),
		common.ConfigLoginLockoutMinutes:                    strconv.FormatInt(int64(req.LockoutMinutes), 10),
	}
	if err := c.BatchUpdate(ctx, configs); err != nil {
		return nil, err
	}
	return c.LoginConfig(ctx)
}

func (c *ConfigRepo) EmailConfig(ctx context.Context) (*v1.EmailConfig, error) {
	enabled, err := c.getBoolConfig(ctx, common.ConfigEmailEnabled)
	if err != nil {
		return nil, err
	}
	host, err := c.getStringConfig(ctx, common.ConfigEmailHost)
	if err != nil {
		return nil, err
	}
	port, err := c.getInt32Config(ctx, common.ConfigEmailPort)
	if err != nil {
		return nil, err
	}
	username, err := c.getStringConfig(ctx, common.ConfigEmailUsername)
	if err != nil {
		return nil, err
	}
	storedPassword, err := c.getStringConfig(ctx, common.ConfigEmailPassword)
	if err != nil {
		return nil, err
	}
	// 发信密码加密落库；解不开（不是加密保存的、或 auth.secret 换过）按没填处理，要在设置里重新填
	password, err := secretbox.New(authpkg.AuthSecretKey).Decrypt(storedPassword)
	if err != nil {
		password = ""
	}
	from, err := c.getStringConfig(ctx, common.ConfigEmailFrom)
	if err != nil {
		return nil, err
	}
	fromName, err := c.getStringConfig(ctx, common.ConfigEmailFromName)
	if err != nil {
		return nil, err
	}
	encryptionRaw, err := c.getStringConfig(ctx, common.ConfigEmailEncryption)
	if err != nil {
		return nil, err
	}
	encryption := v1.EmailEncryption(v1.EmailEncryption_value[encryptionRaw])
	lastTestRaw, err := c.getStringConfig(ctx, common.ConfigEmailLastTest)
	if err != nil {
		return nil, err
	}
	var lastTest *v1.EmailTestResult
	if strings.TrimSpace(lastTestRaw) != "" {
		lastTest = new(v1.EmailTestResult)
		if err := protojson.Unmarshal([]byte(lastTestRaw), lastTest); err != nil {
			lastTest = nil
		}
	}
	timeoutSeconds, err := c.getInt32Config(ctx, common.ConfigEmailTimeoutSeconds)
	if err != nil {
		return nil, err
	}
	ccsN, err := c.getInt32Config(ctx, common.ConfigEmailCcsN)
	if err != nil {
		return nil, err
	}

	return &v1.EmailConfig{
		Enabled:        enabled,
		Host:           host,
		Port:           port,
		Username:       username,
		Password:       password,
		From:           from,
		FromName:       fromName,
		Encryption:     encryption,
		TimeoutSeconds: timeoutSeconds,
		CcsN:           ccsN,
		LastTest:       lastTest,
	}, nil
}

func (c *ConfigRepo) UpdateEmailConfig(ctx context.Context, req *v1.UpdateEmailConfigRequest) (*v1.EmailConfig, error) {
	// 发信密码（SMTP 授权码）加密落库
	password, err := secretbox.New(authpkg.AuthSecretKey).Encrypt(req.Password)
	if err != nil {
		return nil, err
	}
	configs := map[common.ConfigKey]string{
		common.ConfigEmailEnabled:        strconv.FormatBool(req.Enabled),
		common.ConfigEmailHost:           req.Host,
		common.ConfigEmailPort:           strconv.FormatInt(int64(req.Port), 10),
		common.ConfigEmailUsername:       req.Username,
		common.ConfigEmailPassword:       password,
		common.ConfigEmailFrom:           req.From,
		common.ConfigEmailFromName:       req.FromName,
		common.ConfigEmailEncryption:     req.Encryption.String(),
		common.ConfigEmailTimeoutSeconds: strconv.FormatInt(int64(req.TimeoutSeconds), 10),
		common.ConfigEmailCcsN:           strconv.FormatInt(int64(req.CcsN), 10),
	}
	if err := c.BatchUpdate(ctx, configs); err != nil {
		return nil, err
	}
	return c.EmailConfig(ctx)
}

func (c *ConfigRepo) UpdateEmailTemplate(ctx context.Context, req *v1.UpdateEmailTemplateRequest) (*gen.EmailTemplate, error) {
	templateType := req.Type.String()

	err := c.data.db.EmailTemplate.Create().
		SetType(templateType).
		SetSubject(req.Subject).
		SetTemplate(req.Template).
		OnConflictColumns(emailtemplate.FieldType).
		UpdateNewValues().
		Exec(ctx)
	if err != nil {
		return nil, err
	}

	return c.data.db.EmailTemplate.Query().
		Where(emailtemplate.TypeEQ(templateType)).
		Only(ctx)
}

// SaveEmailTestResult 记录最近一次测试发送结果（只用于展示）。
func (c *ConfigRepo) SaveEmailTestResult(ctx context.Context, result *v1.EmailTestResult) error {
	raw, err := protojson.Marshal(result)
	if err != nil {
		return err
	}
	return c.BatchUpdate(ctx, map[common.ConfigKey]string{common.ConfigEmailLastTest: string(raw)})
}

// ListEmailTemplates 返回已保存（自定义过）的全部邮件模板。
func (c *ConfigRepo) ListEmailTemplates(ctx context.Context) ([]*gen.EmailTemplate, error) {
	return c.data.db.EmailTemplate.Query().All(ctx)
}

// DeleteEmailTemplate 删掉自定义模板（回到内置默认模板）。
func (c *ConfigRepo) DeleteEmailTemplate(ctx context.Context, templateType v1.EmailTemplateType) error {
	_, err := c.data.db.EmailTemplate.Delete().
		Where(emailtemplate.TypeEQ(templateType.String())).
		Exec(ctx)
	return err
}

func (c *ConfigRepo) EmailTemplate(ctx context.Context, templateType v1.EmailTemplateType) (*gen.EmailTemplate, error) {
	return c.data.db.EmailTemplate.Query().
		Where(emailtemplate.TypeEQ(templateType.String())).
		Only(ctx)
}

func (c *ConfigRepo) DockerConfig(ctx context.Context) (*v1.DockerConfigInfo, error) {
	enabled, err := c.getBoolConfig(ctx, common.ConfigDockerEnabled)
	if err != nil {
		return nil, err
	}
	tlsEnabled, err := c.getBoolConfig(ctx, common.ConfigDockerTLSEnabled)
	if err != nil {
		return nil, err
	}
	requestTimeout, err := c.getInt32Config(ctx, common.ConfigDockerRequestTimeoutSeconds)
	if err != nil {
		return nil, err
	}
	taskTimeout, err := c.getInt32Config(ctx, common.ConfigDockerTaskTimeoutSeconds)
	if err != nil {
		return nil, err
	}
	host, err := c.getStringConfig(ctx, common.ConfigDockerHost)
	if err != nil {
		return nil, err
	}
	tlsCA, err := c.getStringConfig(ctx, common.ConfigDockerTLSCA)
	if err != nil {
		return nil, err
	}
	tlsCert, err := c.getStringConfig(ctx, common.ConfigDockerTLSCert)
	if err != nil {
		return nil, err
	}
	tlsKey, err := c.getStringConfig(ctx, common.ConfigDockerTLSKey)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(tlsKey, "v1:") {
		if tlsKey, err = secretbox.New(authpkg.AuthSecretKey).Decrypt(tlsKey); err != nil {
			return nil, err
		}
	}
	tlsSkipVerify, err := c.getBoolConfig(ctx, common.ConfigDockerTLSSkipVerify)
	if err != nil {
		return nil, err
	}
	apiVersion, err := c.getStringConfig(ctx, common.ConfigDockerAPIVersion)
	if err != nil {
		return nil, err
	}
	defaultPlatform, err := c.getStringConfig(ctx, common.ConfigDockerDefaultPlatform)
	if err != nil {
		return nil, err
	}
	authsRaw, err := c.getRegistryAuth(ctx, common.ConfigDockerRegistryAuths)
	if err != nil {
		return nil, err
	}

	return &v1.DockerConfigInfo{
		Enabled:               enabled,
		Host:                  host,
		TlsEnabled:            tlsEnabled,
		TlsCa:                 tlsCA,
		TlsCert:               tlsCert,
		TlsKey:                tlsKey,
		TlsSkipVerify:         tlsSkipVerify,
		ApiVersion:            apiVersion,
		RequestTimeoutSeconds: requestTimeout,
		DefaultPlatform:       defaultPlatform,
		TaskTimeoutSeconds:    taskTimeout,
		RegistryAuths:         authsRaw,
	}, nil
}

func (c *ConfigRepo) UpdateDockerConfig(ctx context.Context, req *v1.DockerConfigInfo) (*v1.DockerConfigInfo, error) {
	authsRaw, err := c.saveRegistryAuth(req.RegistryAuths)
	if err != nil {
		return nil, err
	}
	tlsKey := req.TlsKey
	if tlsKey != "" {
		// 私钥加密落库
		if tlsKey, err = secretbox.New(authpkg.AuthSecretKey).Encrypt(tlsKey); err != nil {
			return nil, err
		}
	}

	configs := map[common.ConfigKey]string{
		common.ConfigDockerEnabled:               strconv.FormatBool(req.Enabled),
		common.ConfigDockerTLSEnabled:            strconv.FormatBool(req.TlsEnabled),
		common.ConfigDockerRequestTimeoutSeconds: strconv.FormatInt(int64(req.RequestTimeoutSeconds), 10),
		common.ConfigDockerTaskTimeoutSeconds:    strconv.FormatInt(int64(req.TaskTimeoutSeconds), 10),
		common.ConfigDockerHost:                  req.Host,
		common.ConfigDockerTLSCA:                 req.TlsCa,
		common.ConfigDockerTLSCert:               req.TlsCert,
		common.ConfigDockerTLSKey:                tlsKey,
		common.ConfigDockerTLSSkipVerify:         strconv.FormatBool(req.TlsSkipVerify),
		common.ConfigDockerAPIVersion:            req.ApiVersion,
		common.ConfigDockerDefaultPlatform:       req.DefaultPlatform,
		common.ConfigDockerRegistryAuths:         authsRaw,
	}
	if err = c.BatchUpdate(ctx, configs); err != nil {
		return nil, err
	}
	return c.DockerConfig(ctx)
}

func (c *ConfigRepo) FrpsConfig(ctx context.Context) (*v1.FrpsConfig, error) {
	enabled, err := c.getBoolConfig(ctx, common.ConfigFrpsEnabled)
	if err != nil {
		return nil, err
	}
	bindAddr, err := c.getStringConfig(ctx, common.ConfigFrpsBindAddr)
	if err != nil {
		return nil, err
	}
	bindPort, err := c.getInt32Config(ctx, common.ConfigFrpsBindPort)
	if err != nil {
		return nil, err
	}
	vhostHTTPPort, err := c.getInt32Config(ctx, common.ConfigFrpsVhostHTTPPort)
	if err != nil {
		return nil, err
	}
	vhostHTTPSPort, err := c.getInt32Config(ctx, common.ConfigFrpsVhostHTTPSPort)
	if err != nil {
		return nil, err
	}
	kcpBindPort, err := c.getInt32Config(ctx, common.ConfigFrpsKCPBindPort)
	if err != nil {
		return nil, err
	}
	quicBindPort, err := c.getInt32Config(ctx, common.ConfigFrpsQUICBindPort)
	if err != nil {
		return nil, err
	}
	subdomainHost, err := c.getStringConfig(ctx, common.ConfigFrpsSubdomainHost)
	if err != nil {
		return nil, err
	}
	statSampleInterval, err := c.getInt32Config(ctx, common.ConfigFrpsStatSampleInterval)
	if err != nil {
		return nil, err
	}
	serverAddr, err := c.getStringConfig(ctx, common.ConfigFrpsServerAddr)
	if err != nil {
		return nil, err
	}
	tlsForce, err := c.getBoolConfig(ctx, common.ConfigFrpsTLSForce)
	if err != nil {
		return nil, err
	}
	return &v1.FrpsConfig{
		IsEnable:           enabled,
		BindAddr:           bindAddr,
		BindPort:           bindPort,
		VhostHttpPort:      vhostHTTPPort,
		VhostHttpsPort:     vhostHTTPSPort,
		KcpBindPort:        kcpBindPort,
		QuicBindPort:       quicBindPort,
		SubdomainHost:      subdomainHost,
		StatSampleInterval: statSampleInterval,
		ServerAddr:         serverAddr,
		TlsForce:           tlsForce,
	}, nil
}

func (c *ConfigRepo) UpdateFrpsConfig(ctx context.Context, req *v1.FrpsConfig) (*v1.FrpsConfig, error) {
	configs := map[common.ConfigKey]string{
		common.ConfigFrpsEnabled:            strconv.FormatBool(req.IsEnable),
		common.ConfigFrpsBindAddr:           req.BindAddr,
		common.ConfigFrpsBindPort:           strconv.FormatInt(int64(req.BindPort), 10),
		common.ConfigFrpsVhostHTTPPort:      strconv.FormatInt(int64(req.VhostHttpPort), 10),
		common.ConfigFrpsVhostHTTPSPort:     strconv.FormatInt(int64(req.VhostHttpsPort), 10),
		common.ConfigFrpsKCPBindPort:        strconv.FormatInt(int64(req.KcpBindPort), 10),
		common.ConfigFrpsQUICBindPort:       strconv.FormatInt(int64(req.QuicBindPort), 10),
		common.ConfigFrpsSubdomainHost:      req.SubdomainHost,
		common.ConfigFrpsStatSampleInterval: strconv.FormatInt(int64(req.StatSampleInterval), 10),
		common.ConfigFrpsServerAddr:         req.ServerAddr,
		common.ConfigFrpsTLSForce:           strconv.FormatBool(req.TlsForce),
	}
	if err := c.BatchUpdate(ctx, configs); err != nil {
		return nil, err
	}
	return c.FrpsConfig(ctx)
}

func (c *ConfigRepo) getBoolConfig(ctx context.Context, key common.ConfigKey) (bool, error) {
	value, err := c.Get(ctx, key)
	if err != nil {
		return false, err
	}
	enabled, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("invalid bool config %s=%q: %w", key, value, err)
	}
	return enabled, nil
}

func (c *ConfigRepo) getInt32Config(ctx context.Context, key common.ConfigKey) (int32, error) {
	value, err := c.Get(ctx, key)
	if err != nil {
		return 0, err
	}
	number, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid int config %s=%q: %w", key, value, err)
	}
	return int32(number), nil
}

func (c *ConfigRepo) getStringConfig(ctx context.Context, key common.ConfigKey) (string, error) {
	return c.Get(ctx, key)
}

func (c *ConfigRepo) getRegistryAuth(ctx context.Context, key common.ConfigKey) ([]*v1.DockerRegistryAuth, error) {
	value, err := c.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	var auths []*v1.DockerRegistryAuth
	err = json.Unmarshal([]byte(value), &auths)
	if err != nil {
		return nil, err
	}
	box := secretbox.New(authpkg.AuthSecretKey)
	for i := range auths {
		if strings.HasPrefix(auths[i].Password, "v1:") {
			password, err := box.Decrypt(auths[i].Password)
			if err != nil {
				return nil, err
			}
			auths[i].Password = password
		}
		if strings.HasPrefix(auths[i].Token, "v1:") {
			token, err := box.Decrypt(auths[i].Token)
			if err != nil {
				return nil, err
			}
			auths[i].Token = token
		}
	}
	return auths, nil
}

func (c *ConfigRepo) saveRegistryAuth(auths []*v1.DockerRegistryAuth) (string, error) {
	box := secretbox.New(authpkg.AuthSecretKey)
	for i := range auths {
		password, err := box.Encrypt(auths[i].Password)
		if err != nil {
			return "", err
		}
		token, err := box.Encrypt(auths[i].Token)
		if err != nil {
			return "", err
		}
		auths[i].Password = password
		auths[i].Token = token
	}

	authsRaw, err := json.Marshal(auths)
	if err != nil {
		return "", err
	}
	return string(authsRaw), nil
}

func (c *ConfigRepo) GetWithDefault(ctx context.Context, key common.ConfigKey) (string, error) {
	defaultValue, ok := common.ConfigDefault(key)
	if !ok {
		return "", response.BadRequest("配置不存在")
	}

	err := c.data.db.SystemConfig.Create().
		SetKey(key.String()).
		SetValue(defaultValue).
		OnConflictColumns(systemconfig.FieldKey).
		UpdateNewValues().
		Exec(ctx)
	if err != nil {
		return "", err
	}
	return defaultValue, nil
}

func (c *ConfigRepo) Update(ctx context.Context, key common.ConfigKey, value string) error {
	c.sync.Lock()
	defer c.sync.Unlock()

	n, err := c.data.db.SystemConfig.Update().
		Where(systemconfig.KeyEQ(key.String())).
		SetValue(value).
		Save(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return response.BadRequest("更新配置失败")
	}
	c.cache[key] = value

	return nil
}

func (c *ConfigRepo) BatchUpdate(ctx context.Context, configs map[common.ConfigKey]string) error {
	if len(configs) == 0 {
		return nil
	}

	c.sync.Lock()
	defer c.sync.Unlock()

	builders := make([]*gen.SystemConfigCreate, 0, len(configs))
	for key, value := range configs {
		builders = append(builders,
			c.data.db.SystemConfig.
				Create().
				SetKey(key.String()).
				SetValue(value),
		)
	}

	err := c.data.db.SystemConfig.
		CreateBulk(builders...).
		OnConflictColumns(systemconfig.FieldKey).
		UpdateNewValues().
		Exec(ctx)
	if err != nil {
		return err
	}

	for key, value := range configs {
		c.cache[key] = value
	}

	return nil
}

func (c *ConfigRepo) Delete(ctx context.Context, key common.ConfigKey) error {
	c.sync.Lock()
	defer c.sync.Unlock()

	_, err := c.data.db.SystemConfig.Delete().
		Where(systemconfig.KeyEQ(key.String())).
		Exec(ctx)
	if err != nil {
		return err
	}
	if _, ok := c.cache[key]; ok {
		delete(c.cache, key)
	}

	return nil
}
