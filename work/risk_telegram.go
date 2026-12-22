package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"time"
)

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
	if w.WriteField("chat_id", chat) != nil || w.WriteField(field, msg) != nil || w.Close() != nil {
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
