package handler

import (
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestBuildEmailContentDaily(t *testing.T) {
	cfg := PushConfig{Channel: "email"}
	shots := []dashboardShot{
		{Caption: "图一：大盘速览", CID: "shot-overview"},
		{Caption: "图二：成交分析", CID: "shot-amount"},
		{Caption: "图三：热力板块/概念", CID: "shot-heat"},
	}
	subject, plain, html := buildEmailContent(cfg, "A股行情已于当日15:00收盘，以下为看板快照。", false, shots)

	wantSubject := fmt.Sprintf("【QuantMind】%s 收盘看板", time.Now().Format("2006-01-02"))
	if subject != wantSubject {
		t.Fatalf("subject = %q, want %q", subject, wantSubject)
	}
	for _, want := range []string{"收盘看板", "A股行情已于当日15:00收盘", "图一：大盘速览", "图二：成交分析", "图三：热力板块/概念"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("纯文本缺少 %q:\n%s", want, plain)
		}
	}
	for _, want := range []string{"<h2", "cid:shot-overview", "cid:shot-amount", "cid:shot-heat"} {
		if !strings.Contains(html, want) {
			t.Fatalf("HTML 缺少 %q", want)
		}
	}
}

func TestBuildEmailContentTestMail(t *testing.T) {
	cfg := PushConfig{Channel: "email"}
	subject, plain, html := buildEmailContent(cfg, "ignored", true, nil)

	if subject != "【QuantMind】邮件推送测试" {
		t.Fatalf("subject = %q", subject)
	}
	if !strings.Contains(plain, "测试邮件") {
		t.Fatalf("测试邮件正文异常: %q", plain)
	}
	if !strings.Contains(html, "<h2") {
		t.Fatalf("默认模板 html 缺少标题: %s", html)
	}
}

func TestBuildEmailMessageMultipartRelated(t *testing.T) {
	cfg := PushConfig{
		Channel:    "email",
		WebhookURL: "a@example.com, b@example.com ; A@example.com",
		Extra:      `{"smtp_host":"smtp.qq.com","smtp_port":"465","email_from":"from@qq.com","email_pass":"secret"}`,
	}
	shots := []dashboardShot{
		{Caption: "图一：大盘速览", CID: "shot-overview", Filename: "overview.png", Data: []byte("\x89PNG-fake-1")},
		{Caption: "图二：成交分析", CID: "shot-amount", Filename: "amount.png", Data: []byte("\x89PNG-fake-2")},
		{Caption: "图三：热力板块/概念", CID: "shot-heat", Filename: "heat.png", Data: []byte("\x89PNG-fake-3")},
	}

	env, err := buildEmailMessage(cfg, "A股行情已于当日15:00收盘，以下为看板快照。", false, shots)
	if err != nil {
		t.Fatalf("buildEmailMessage: %v", err)
	}
	if env.From != "from@qq.com" || env.Host != "smtp.qq.com" || env.Port != "465" {
		t.Fatalf("envelope 异常: %+v", env)
	}
	if got := strings.Join(env.Recipients, "|"); got != "a@example.com|b@example.com" {
		t.Fatalf("多收件人去重异常: %s", got)
	}
	for _, line := range strings.Split(env.Raw, "\r\n") {
		if len(line) > 998 {
			t.Fatalf("存在超过 998 octets 的行（%d 字节），会被 SMTP 拒收", len(line))
		}
	}

	msg, err := mail.ReadMessage(strings.NewReader(env.Raw))
	if err != nil {
		t.Fatalf("解析邮件头失败: %v", err)
	}
	mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/related" {
		t.Fatalf("Content-Type = %q, err=%v", msg.Header.Get("Content-Type"), err)
	}

	mr := multipart.NewReader(msg.Body, params["boundary"])
	part, err := mr.NextPart()
	if err != nil {
		t.Fatalf("读取 related part 失败: %v", err)
	}
	if !strings.HasPrefix(part.Header.Get("Content-Type"), "multipart/alternative") {
		t.Fatalf("首个 part 类型异常: %q", part.Header.Get("Content-Type"))
	}
	altParams := map[string]string{}
	if _, p, err := mime.ParseMediaType(part.Header.Get("Content-Type")); err == nil {
		altParams = p
	}
	ar := multipart.NewReader(part, altParams["boundary"])
	var htmlBody string
	for {
		p, err := ar.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("读取 alternative part 失败: %v", err)
		}
		if p.Header.Get("Content-Type") == "text/html; charset=UTF-8" {
			b, _ := io.ReadAll(p)
			if strings.EqualFold(p.Header.Get("Content-Transfer-Encoding"), "base64") {
				if decoded, err := base64.StdEncoding.DecodeString(string(b)); err == nil {
					b = decoded
				}
			}
			htmlBody = string(b)
		}
	}
	if !strings.Contains(htmlBody, "cid:shot-overview") || !strings.Contains(htmlBody, "cid:shot-heat") {
		t.Fatalf("HTML 未引用 cid 图片: %s", htmlBody[:min(300, len(htmlBody))])
	}

	ids := map[string]bool{}
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("读取图片 part 失败: %v", err)
		}
		if strings.HasPrefix(p.Header.Get("Content-Type"), "image/png") {
			ids[strings.Trim(p.Header.Get("Content-ID"), "<>")] = true
		}
	}
	for _, cid := range []string{"shot-overview", "shot-amount", "shot-heat"} {
		if !ids[cid] {
			t.Fatalf("缺少图片 part: %s (got %v)", cid, ids)
		}
	}
}
