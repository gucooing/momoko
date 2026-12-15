package sshcore

import (
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	AuthPassword       = "password"
	AuthKey            = "key"
	defaultDialTimeout = 10 * time.Second
	defaultCols        = 120
	defaultRows        = 32
)

type Config struct {
	Host        string
	Port        int
	Username    string
	AuthType    string
	Credential  string
	Passphrase  string
	Fingerprint string
	Timeout     time.Duration
}

type TestResult struct {
	Fingerprint string
}

// KeyType 解析私钥并返回简短的算法描述（ed25519、rsa-4096、ecdsa-256 …）；解析失败返回空串。
func KeyType(privateKey, passphrase string) string {
	if strings.TrimSpace(privateKey) == "" {
		return ""
	}
	var (
		raw any
		err error
	)
	if passphrase == "" {
		raw, err = ssh.ParseRawPrivateKey([]byte(privateKey))
	} else {
		raw, err = ssh.ParseRawPrivateKeyWithPassphrase([]byte(privateKey), []byte(passphrase))
	}
	if err != nil {
		return ""
	}
	switch k := raw.(type) {
	case *rsa.PrivateKey:
		return fmt.Sprintf("rsa-%d", k.N.BitLen())
	case *ecdsa.PrivateKey:
		return fmt.Sprintf("ecdsa-%d", k.Curve.Params().BitSize)
	}
	signer, err := ssh.NewSignerFromKey(raw)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(signer.PublicKey().Type(), "ssh-")
}

func Test(ctx context.Context, cfg Config) (*TestResult, error) {
	var fingerprint string
	client, err := dial(ctx, cfg, func(value string) {
		fingerprint = value
	})
	if err != nil {
		return nil, err
	}
	_ = client.Close()
	return &TestResult{Fingerprint: fingerprint}, nil
}

// Shell 远端主机上一个交互式 shell。
type Shell struct {
	client  *ssh.Client
	session *ssh.Session
	stdin   io.WriteCloser
	output  io.Reader
	done    chan struct{}
	close   sync.Once
}

// Open 连接主机并在伪终端里启动登录 shell。
func Open(ctx context.Context, cfg Config) (*Shell, error) {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultDialTimeout
	}
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, err := dial(dialCtx, cfg, nil)
	if err != nil {
		return nil, fmt.Errorf("SSH 连接失败: %w", err)
	}
	session, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("SSH 会话创建失败: %w", err)
	}
	sh, err := startShell(client, session)
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, err
	}
	return sh, nil
}

func startShell(client *ssh.Client, session *ssh.Session) (*Shell, error) {
	stdin, err := session.StdinPipe()
	if err != nil {
		return nil, err
	}
	// 标准输出和标准错误合成一路，按到达的顺序交给终端
	reader, writer := io.Pipe()
	session.Stdout = writer
	session.Stderr = writer
	if err := session.RequestPty("xterm-256color", defaultRows, defaultCols, ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}); err != nil {
		return nil, err
	}
	if err := session.Shell(); err != nil {
		return nil, err
	}
	sh := &Shell{client: client, session: session, stdin: stdin, output: reader, done: make(chan struct{})}
	go func() {
		err := session.Wait()
		if err != nil {
			_, _ = fmt.Fprintf(writer, "\r\n[SSH] 会话已结束: %v\r\n", err)
		}
		_ = writer.Close()
		close(sh.done)
		sh.Close()
	}()
	return sh, nil
}

func (s *Shell) Read(p []byte) (int, error)  { return s.output.Read(p) }
func (s *Shell) Write(p []byte) (int, error) { return s.stdin.Write(p) }
func (s *Shell) Resize(cols, rows int) error { return s.session.WindowChange(rows, cols) }
func (s *Shell) Done() <-chan struct{}       { return s.done }

// Close 断开会话和连接。
func (s *Shell) Close() {
	s.close.Do(func() {
		_ = s.session.Close()
		_ = s.client.Close()
	})
}

func dial(ctx context.Context, cfg Config, captureFingerprint func(string)) (*ssh.Client, error) {
	auth, err := authMethod(cfg)
	if err != nil {
		return nil, err
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultDialTimeout
	}
	clientConfig := &ssh.ClientConfig{
		User:            cfg.Username,
		Auth:            []ssh.AuthMethod{auth},
		HostKeyCallback: hostKeyCallback(cfg.Fingerprint, captureFingerprint),
		Timeout:         timeout,
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(conn, addr, clientConfig)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return ssh.NewClient(sshConn, chans, reqs), nil
}

func authMethod(cfg Config) (ssh.AuthMethod, error) {
	switch cfg.AuthType {
	case AuthPassword:
		if cfg.Credential == "" {
			return nil, errors.New("password is empty")
		}
		return ssh.Password(cfg.Credential), nil
	case AuthKey:
		if cfg.Credential == "" {
			return nil, errors.New("private key is empty")
		}
		var (
			signer ssh.Signer
			err    error
		)
		if cfg.Passphrase == "" {
			signer, err = ssh.ParsePrivateKey([]byte(cfg.Credential))
		} else {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cfg.Credential), []byte(cfg.Passphrase))
		}
		if err != nil {
			return nil, err
		}
		return ssh.PublicKeys(signer), nil
	default:
		return nil, errors.New("unsupported ssh auth type")
	}
}

func hostKeyCallback(expected string, capture func(string)) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		fingerprint := ssh.FingerprintSHA256(key)
		if capture != nil {
			capture(fingerprint)
		}
		expected = strings.TrimSpace(expected)
		if expected == "" || fingerprint == expected {
			return nil
		}
		return fmt.Errorf("ssh host fingerprint mismatch")
	}
}
