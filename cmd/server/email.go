package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"time"
)

type resendMessage struct {
	From string `json:"from"`
	To []string `json:"to"`
	Subject string `json:"subject"`
	HTML string `json:"html"`
}

func newAuthToken() (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil { return "", "", err }
	raw = hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	return raw, hex.EncodeToString(sum[:]), nil
}

func validEmailAddress(value string) bool {
	parsed, err := mail.ParseAddress(value)
	return err == nil && parsed.Address == value
}

func (s *server) sendEmail(ctx context.Context, to, subject, html string) error {
	key := strings.TrimSpace(os.Getenv("RESEND_API_KEY"))
	from := strings.TrimSpace(os.Getenv("EMAIL_FROM"))
	if key == "" || from == "" { return errors.New("email service is not configured") }
	if !validEmailAddress(to) { return errors.New("invalid recipient email address") }
	body, err := json.Marshal(resendMessage{From: from, To: []string{to}, Subject: subject, HTML: html})
	if err != nil { return err }
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(body))
	if err != nil { return err }
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	res, err := client.Do(req)
	if err != nil { return err }
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("email provider returned HTTP %d", res.StatusCode)
	}
	return nil
}

func (s *server) issueAuthEmail(ctx context.Context, u User, purpose string) error {
	raw, hash, err := newAuthToken()
	if err != nil { return err }
	expires := time.Now().UTC().Add(30 * time.Minute)
	if purpose == "verify" { expires = time.Now().UTC().Add(24 * time.Hour) }
	if err := s.store.saveAuthToken(ctx, u.ID, hash, purpose, expires); err != nil { return err }
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_BASE_URL")), "/")
	if base == "" { base = "https://cloud-messaging-app-i4z1.onrender.com" }
	var subject, heading, description, link string
	if purpose == "verify" {
		subject, heading, description = "Verify your Cloud Messaging email", "Verify your email address", "Confirm your email address to secure your Cloud Messaging account."
		link = base + "/verify.html?token=" + raw
	} else {
		subject, heading, description = "Reset your Cloud Messaging password", "Reset your password", "Use the link below to choose a new password. This link expires in 30 minutes."
		link = base + "/reset-password.html?token=" + raw
	}
	html := fmt.Sprintf("<div style=\"font-family:Arial,sans-serif;max-width:560px;margin:auto;color:#172033\"><h2>%s</h2><p>Hello %s,</p><p>%s</p><p><a href=\"%s\" style=\"display:inline-block;padding:12px 18px;background:#146b58;color:white;text-decoration:none;border-radius:8px\">Continue</a></p><p>If you did not request this, you can ignore this email.</p><p>Cloud Messaging</p></div>", heading, htmlEscape(u.Name), description, link)
	return s.sendEmail(ctx, u.Email, subject, html)
}

func htmlEscape(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#39;")
	return replacer.Replace(value)
}
