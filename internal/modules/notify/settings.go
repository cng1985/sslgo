package notify

import (
	"net/mail"
	"net/url"
	"strings"
	"unicode/utf8"

	"sslplatform/internal/platform/errors"
	"sslplatform/internal/platform/netguard"
)

func validateURL(kind, raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 4096 || u.Scheme != "https" || u.User != nil || u.Fragment != "" || !netguard.ValidHost(u.Hostname()) || (u.Port() != "" && u.Port() != "443") {
		return nil, apperror.New(400, "请输入公网 HTTPS 地址，仅支持 443 端口")
	}
	switch kind {
	case "wecom":
		if u.Hostname() != "qyapi.weixin.qq.com" || u.Path != "/cgi-bin/webhook/send" || u.Query().Get("key") == "" {
			return nil, apperror.New(400, "企业微信机器人地址无效")
		}
	case "dingtalk":
		if u.Hostname() != "oapi.dingtalk.com" || u.Path != "/robot/send" || u.Query().Get("access_token") == "" {
			return nil, apperror.New(400, "钉钉机器人地址无效")
		}
	case "custom":
	default:
		return nil, apperror.New(400, "不支持的通知类型")
	}
	return u, nil
}

func mailbox(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && !strings.ContainsAny(s, "\r\n") && len(s) <= 254
}

func configure(c *Channel, in *Request, cred *credentials) error {
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return apperror.New(400, "请填写 1–64 字的渠道名称")
	}
	if c.ID != 0 && c.Kind != in.Kind {
		return apperror.New(400, "不支持更换渠道类型")
	}
	c.Name, c.Kind, c.Enabled = name, in.Kind, in.Enabled
	if c.Kind == "email" {
		host := strings.ToLower(strings.TrimSpace(in.SMTPHost))
		username := strings.TrimSpace(in.Username)
		if !netguard.ValidHost(host) || (in.Port != 465 && in.Port != 587) || username == "" || len(username) > 254 || len(in.Password) > 1024 {
			return apperror.New(400, "请检查 SMTP 域名、端口和账号")
		}
		if in.Password != "" {
			cred.Password = in.Password
		} else if cred.Password == "" || host != c.SMTPHost || in.Port != c.Port || username != c.Username {
			return apperror.New(400, "新建或更改 SMTP 连接时请填写密码或授权码")
		}
		c.From = strings.TrimSpace(in.From)
		addresses := strings.Split(in.To, ",")
		if !mailbox(c.From) || len(addresses) > 20 {
			return apperror.New(400, "请检查发件地址和收件人数（最多 20 个）")
		}
		for i, addr := range addresses {
			addresses[i] = strings.TrimSpace(addr)
			if !mailbox(addresses[i]) {
				return apperror.New(400, "收件地址无效，请使用英文逗号分隔")
			}
		}
		c.SMTPHost, c.Username, c.Port = host, username, in.Port
		c.To = strings.Join(addresses, ",")
		c.Target = c.To
		return nil
	}
	if raw := strings.TrimSpace(in.URL); raw != "" {
		cred.URL = raw
	}
	u, err := validateURL(c.Kind, cred.URL)
	if err != nil {
		return err
	}
	if c.Kind == "dingtalk" {
		if in.ClearSecret {
			cred.Secret = ""
		} else if in.Secret != "" {
			cred.Secret = strings.TrimSpace(in.Secret)
		}
		if len(cred.Secret) > 512 {
			return apperror.New(400, "签名密钥过长")
		}
		c.Signed = cred.Secret != ""
	}
	c.Target = u.Hostname()
	return nil
}
