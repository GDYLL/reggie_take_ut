package sms

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// 参数和期望签名来自阿里云短信文档的签名示例
func TestSign(t *testing.T) {
	v := url.Values{
		"AccessKeyId": {"testId"}, "Action": {"SendSms"}, "Format": {"XML"}, "OutId": {"123"},
		"PhoneNumbers": {"15300000001"}, "RegionId": {"cn-hangzhou"}, "SignName": {"阿里云短信测试专用"},
		"SignatureMethod": {"HMAC-SHA1"}, "SignatureNonce": {"45e25e9b-0a6f-4070-8c85-2956eda1b466"},
		"SignatureVersion": {"1.0"}, "TemplateCode": {"SMS_71390007"}, "TemplateParam": {`{"customer":"test"}`},
		"Timestamp": {"2017-07-12T02:42:19Z"}, "Version": {"2017-05-25"},
	}
	if got := sign("GET", v, "testSecret"); got != "zJDF+Lrzhj/ThnlvIToysFRq6t4=" {
		t.Errorf("签名 = %s", got)
	}
}

func TestSend(t *testing.T) {
	reply := `{"Code":"OK","Message":"OK"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("TemplateParam") != `{"code":"012345"}` || r.FormValue("Signature") == "" {
			t.Errorf("请求参数有误: %v", r.Form)
		}
		_, _ = io.WriteString(w, reply)
	}))
	defer srv.Close()
	a := Aliyun{AccessKeyID: "id", AccessKeySecret: "secret", Endpoint: srv.URL}
	if err := a.Send(context.Background(), "13800138000", "012345"); err != nil {
		t.Error(err)
	}
	reply = `{"Code":"isv.BUSINESS_LIMIT_CONTROL","Message":"触发流控"}`
	if err := a.Send(context.Background(), "13800138000", "012345"); err == nil || !strings.Contains(err.Error(), "触发流控") {
		t.Errorf("应返回业务错误，得到 %v", err)
	}
}
