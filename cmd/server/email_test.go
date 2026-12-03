package main

import (
	"strings"
	"testing"
)

func TestNewAuthTokenIsRandomAndDigestMatches(t *testing.T) {
	raw, hash, err := newAuthToken()
	if err != nil { t.Fatal(err) }
	if len(raw) != 64 || len(hash) != 64 { t.Fatalf("unexpected token lengths: raw=%d hash=%d",len(raw),len(hash)) }
	digest, ok := tokenDigest(raw)
	if !ok || digest != hash { t.Fatal("token digest did not match stored hash") }
	other, _, err := newAuthToken()
	if err != nil { t.Fatal(err) }
	if raw == other { t.Fatal("generated duplicate auth tokens") }
}

func TestTokenDigestRejectsInvalidTokens(t *testing.T) {
	for _, value := range []string{"", "not-a-token", strings.Repeat("z",64), strings.Repeat("a",63)} {
		if _, ok := tokenDigest(value); ok { t.Errorf("accepted invalid token %q",value) }
	}
}

func TestValidEmailAddress(t *testing.T) {
	for _, value := range []string{"person@example.com","name@example.co.ke"} {
		if !validEmailAddress(value) { t.Errorf("expected valid email %q",value) }
	}
	for _, value := range []string{"", "not-an-email", "Name <person@example.com>"} {
		if validEmailAddress(value) { t.Errorf("accepted invalid email %q",value) }
	}
}

func TestHTMLEscape(t *testing.T) {
	got := htmlEscape(`<script>alert("x")</script>`)
	if strings.Contains(got,"<script>") || !strings.Contains(got,"&lt;script&gt;") { t.Fatalf("HTML was not escaped: %s",got) }
}
