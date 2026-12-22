package main

import (
	"bytes"
	"encoding/json"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var targetEmoji = [maxTargets]string{"1️⃣", "2️⃣", "3️⃣", "4️⃣", "5️⃣", "6️⃣", "7️⃣", "8️⃣", "9️⃣", "🔟", "1️⃣1️⃣", "1️⃣2️⃣"}

const (
	signalCTA     = "برای معامله با من همین الآن کلیک کنید"
	signalGuide   = "راهنمای استفاده از سیگنال ها"
	signalWarning = `" هشدار ها "`
	signalFooter  = `📣توجه توجه :

زمان رسیدن به تارگت  1 یا زمانی که پوزیشن رو باز میکنین :

🔸  اسکلپرها روی تارگت 1 پوزیشن رو کامل ببندن
🔸   بقیه دوستان نصف پوزیشن رو ببندن

💸` + signalCTA + `💸

` + signalGuide + "❕\n" + signalWarning
)

// Only the fixed footer supplies links. Escape all chart-derived text.
func signalHTML(msg string) string {
	body, ok := strings.CutSuffix(msg, signalFooter)
	if !ok {
		return html.EscapeString(msg)
	}
	first, rest, _ := strings.Cut(body, "\n")
	footer := html.EscapeString(signalFooter)
	footer = strings.NewReplacer(
		"توجه توجه :", "<b>توجه توجه :</b>",
		signalCTA, `<a href="https://lbank.com/ref/5JU1Z">`+signalCTA+"</a>",
		signalGuide, `<a href="https://t.me/nekoumoku_crypto/2287">`+signalGuide+"</a>",
		html.EscapeString(signalWarning), `<blockquote><a href="https://t.me/nekoumoku_crypto/1385">`+html.EscapeString(signalWarning)+"</a></blockquote>",
	).Replace(footer)
	return "<blockquote>" + html.EscapeString(first) + "</blockquote>\n" + html.EscapeString(rest) + footer
}

var botToken = regexp.MustCompile("^[0-9]+:[A-Za-z0-9_-]+$")
var botChat = regexp.MustCompile("^(-?[1-9][0-9]*|@[A-Za-z][A-Za-z0-9_]{3,31})$")

func validDestination(token, chat string) bool {
	return botToken.MatchString(token) && botChat.MatchString(chat)
}

func telegramClient() *http.Client {
	return &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Never return transport errors: request URLs contain the bot credential.
func sendRisk(client *http.Client, token, chat, msg string, img []byte) bool {
	if !validDestination(token, chat) || msg == "" {
		return false
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	method, field := "sendMessage", "text"
	if len(img) > 0 {
		method, field = "sendPhoto", "caption"
		file, err := w.CreateFormFile("photo", "OpenBar.png")
		if err != nil {
			return false
		}
		if _, err = file.Write(img); err != nil {
			return false
		}
	}
	if len(img) == 0 && w.WriteField("link_preview_options", `{"is_disabled":true}`) != nil {
		return false
	}
	if w.WriteField("parse_mode", "HTML") != nil || w.WriteField("chat_id", chat) != nil || w.WriteField(field, signalHTML(msg)) != nil || w.Close() != nil {
		return false
	}
	resp, err := client.Post("https://api.telegram.org/bot"+token+"/"+method, w.FormDataContentType(), &buf)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var reply struct {
		OK bool `json:"ok"`
	}
	return resp.StatusCode == 200 && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&reply) == nil && reply.OK
}
