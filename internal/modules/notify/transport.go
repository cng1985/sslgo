package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"sslplatform/internal/platform/netguard"
)

var errEndpoint = errors.New("通知地址不可用")

// 仅连接本次解析并校验过的公网地址，TLS 仍校验原域名。
func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || !netguard.ValidHost(host) || (port != "443" && port != "465" && port != "587") {
		return nil, errEndpoint
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host+".")
	if err != nil || len(ips) == 0 {
		return nil, errEndpoint
	}
	for _, ip := range ips {
		if !netguard.PublicIP(ip) {
			return nil, errEndpoint
		}
	}
	var d net.Dialer
	for _, ip := range ips {
		conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errEndpoint
}

func (e Event) text() string {
	label := map[string]string{"issue_failed": "申请失败", "renew_failed": "续期失败", "deploy_failed": "部署失败", "test": "测试通知", "healthy": "已恢复", "warning": "即将到期", "expired": "已过期", "error": "检查失败"}[e.Status]
	msg := "【证枢 SSL】" + label
	if e.Host != "" {
		msg += "\n目标：" + e.Host
	}
	if e.Message != "" {
		msg += "\n" + e.Message
	}
	if e.NotAfter != nil {
		msg += "\n到期时间：" + e.NotAfter.Format(time.RFC3339)
	}
	return msg + "\n检查时间：" + e.CheckedAt.Format(time.RFC3339)
}

func signDing(timestamp, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "\n" + secret))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func webhook(ctx context.Context, client *http.Client, c Channel, cred credentials, e Event) error {
	u, err := validateURL(c.Kind, cred.URL)
	if err != nil {
		return errEndpoint
	}
	var body any = e
	if c.Kind != "custom" {
		body = map[string]any{"msgtype": "text", "text": map[string]string{"content": e.text()}}
	}
	if c.Kind == "dingtalk" && cred.Secret != "" {
		ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
		query := u.Query()
		query.Set("timestamp", ts)
		query.Set("sign", signDing(ts, cred.Secret))
		u.RawQuery = query.Encode()
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return errEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(payload))
	if err != nil {
		return errEndpoint
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	res, err := client.Do(req)
	if err != nil {
		return errEndpoint
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Webhook 返回 HTTP %d", res.StatusCode)
	}
	if c.Kind != "custom" {
		var result struct {
			Code *int `json:"errcode"`
		}
		if json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&result) != nil || result.Code == nil {
			return errors.New("机器人响应格式异常")
		}
		if *result.Code != 0 {
			return fmt.Errorf("机器人拒绝消息，错误码 %d", *result.Code)
		}
	}
	return nil
}

func email(ctx context.Context, raw net.Conn, conf *tls.Config, c Channel, password string, e Event) error {
	defer raw.Close()
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	raw.SetDeadline(time.Now().Add(12 * time.Second))
	var conn net.Conn = raw
	if c.Port == 465 {
		conn = tls.Client(raw, conf)
	}
	client, err := smtp.NewClient(conn, c.SMTPHost)
	if err != nil {
		return err
	}
	defer client.Close()
	if c.Port == 587 {
		if err := client.StartTLS(conf); err != nil {
			return err
		}
	}
	if err := client.Auth(smtp.PlainAuth("", c.Username, password, c.SMTPHost)); err != nil {
		return err
	}
	if err := client.Mail(c.From); err != nil {
		return err
	}
	for _, addr := range strings.Split(c.To, ",") {
		if err := client.Rcpt(addr); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	msg := e.text()
	subject := strings.SplitN(msg, "\n", 2)[0] + " " + e.Host
	headers := []string{"From: " + c.From, "To: undisclosed-recipients:;", "Date: " + time.Now().Format(time.RFC1123Z), "Subject: " + mime.BEncoding.Encode("UTF-8", subject), "MIME-Version: 1.0", "Content-Type: text/plain; charset=UTF-8", "Content-Transfer-Encoding: base64", "", ""}
	if _, err = io.WriteString(writer, strings.Join(headers, "\r\n")); err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(msg))
	for len(encoded) > 0 {
		n := min(76, len(encoded))
		if _, err = io.WriteString(writer, encoded[:n]+"\r\n"); err != nil {
			return err
		}
		encoded = encoded[n:]
	}
	if err = writer.Close(); err != nil {
		return err
	}
	_ = client.Quit()
	return nil
}

func send(ctx context.Context, c Channel, cred credentials, e Event) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if c.Kind == "email" {
		raw, err := dialPublic(ctx, "tcp", net.JoinHostPort(c.SMTPHost, strconv.Itoa(c.Port)))
		if err != nil {
			return errEndpoint
		}
		conf := &tls.Config{ServerName: c.SMTPHost, MinVersion: tls.VersionTLS12}
		if email(ctx, raw, conf, c, cred.Password, e) != nil {
			return errors.New("SMTP 发送失败，请检查 TLS、账号、授权码及收件地址")
		}
		return nil
	}
	client := &http.Client{
		Transport:     &http.Transport{DialContext: dialPublic, DisableKeepAlives: true, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return webhook(ctx, client, c, cred, e)
}
