// Package mcpprobe 解析 MCP 客户端通用的 mcpServers 配置（粘贴导入用）。
//
// 以前这里还有「测试连接」：由面板自己启动配置里的命令或连一次地址。那等于让能用 Agent 的人
// 在面板所在机器上跑任意命令，已经去掉了。
package mcpprobe

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// Server 一个 MCP 服务器的连接配置。
type Server struct {
	Transport string            // stdio | http
	Command   string            // stdio：命令
	Args      []string          // stdio：参数
	Env       map[string]string // stdio：额外环境变量（在当前进程环境之上）
	URL       string            // http：地址
	Headers   map[string]string // http：请求头
}

// ParseConfig 解析 MCP 客户端通用的配置写法 {"mcpServers": {"名称": {command, args, env} 或 {url, headers}}}。
// 名称按字母序返回；既没有命令也没有地址的条目跳过。
func ParseConfig(raw string) ([]string, map[string]Server, error) {
	var doc struct {
		McpServers map[string]struct {
			Command string            `json:"command"`
			Args    []string          `json:"args"`
			Env     map[string]string `json:"env"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil || len(doc.McpServers) == 0 {
		return nil, nil, errors.New("没看懂这段 JSON：要的是 {\"mcpServers\": {...}} 的写法")
	}
	servers := map[string]Server{}
	for name, cfg := range doc.McpServers {
		switch {
		case strings.TrimSpace(cfg.URL) != "":
			servers[name] = Server{Transport: "http", URL: strings.TrimSpace(cfg.URL), Headers: cfg.Headers}
		case strings.TrimSpace(cfg.Command) != "":
			servers[name] = Server{Transport: "stdio", Command: strings.TrimSpace(cfg.Command), Args: cfg.Args, Env: cfg.Env}
		}
	}
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, servers, nil
}
