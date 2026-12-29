// Package sms 通过阿里云短信服务发送验证码。
package sms

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Aliyun struct {
	AccessKeyID     string
	AccessKeySecret string
	SignName        string // 短信签名
	TemplateCode    string // 模板编号，模板变量名须为 code
	Endpoint        string // 留空使用正式地址
}

var client = &http.Client{Timeout: 8 * time.Second}

// Send 发送验证码；接口返回的业务错误也会作为 error 返回
func (a Aliyun) Send(ctx context.Context, phone, code string) error {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	param, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		return err
	}
	v := url.Values{
		"AccessKeyId":      {a.AccessKeyID},
		"Action":           {"SendSms"},
		"Format":           {"JSON"},
		"PhoneNumbers":     {phone},
		"RegionId":         {"cn-hangzhou"},
		"SignName":         {a.SignName},
		"SignatureMethod":  {"HMAC-SHA1"},
		"SignatureNonce":   {hex.EncodeToString(nonce)},
		"SignatureVersion": {"1.0"},
		"TemplateCode":     {a.TemplateCode},
		"TemplateParam":    {string(param)},
		"Timestamp":        {time.Now().UTC().Format("2006-01-02T15:04:05Z")},
		"Version":          {"2017-05-25"},
	}
	v.Set("Signature", sign(http.MethodPost, v, a.AccessKeySecret))

	endpoint := a.Endpoint
	if endpoint == "" {
		endpoint = "https://dysmsapi.aliyuncs.com/"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(v.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var out struct{ Code, Message string }
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return fmt.Errorf("阿里云短信返回异常: HTTP %d: %w", res.StatusCode, err)
	}
	if out.Code != "OK" {
		return fmt.Errorf("阿里云短信发送失败: %s %s", out.Code, out.Message)
	}
	return nil
}

// sign 按阿里云 RPC 签名规则计算签名
func sign(method string, v url.Values, secret string) string {
	mac := hmac.New(sha1.New, []byte(secret+"&"))
	// Encode 已按键名排序，只需修正与 RFC 3986 不同的空格编码
	query := strings.ReplaceAll(v.Encode(), "+", "%20")
	mac.Write([]byte(method + "&%2F&" + url.QueryEscape(query)))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
