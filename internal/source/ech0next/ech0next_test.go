package ech0next

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestParseEchoCreated(t *testing.T) {
	body := []byte(`{
		"id": "evt_123",
		"type": "echo.created",
		"version": 1,
		"occurredTime": "2024-03-09T16:00:00Z",
		"echoCreated": {"echo": {"id": "echo_1", "content": "hello"}}
	}`)

	req, _ := http.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set(headerID, "evt_123")

	ev, err := (&Ech0Next{}).Parse(req, body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Type != "echo.created" {
		t.Fatalf("Type = %q", ev.Type)
	}
	if ev.ID != "evt_123" {
		t.Fatalf("ID = %q", ev.ID)
	}
	if ev.Subject != "动态发布" {
		t.Fatalf("Subject = %q", ev.Subject)
	}
	want := time.Date(2024, 3, 9, 16, 0, 0, 0, time.UTC)
	if !ev.Time.Equal(want) {
		t.Fatalf("Time = %v", ev.Time)
	}
	created, ok := ev.Data["echoCreated"].(map[string]any)
	if !ok {
		t.Fatalf("echoCreated type %T", ev.Data["echoCreated"])
	}
	echo, ok := created["echo"].(map[string]any)
	if !ok {
		t.Fatalf("echo type %T", created["echo"])
	}
	if echo["content"] != "hello" {
		t.Fatalf("content = %v", echo["content"])
	}
}

func TestParseWebhookTest(t *testing.T) {
	body := []byte(`{
		"id": "evt_test",
		"type": "webhook.test",
		"version": 1,
		"occurredTime": "2024-03-09T16:00:00Z",
		"webhookTest": {"webhookId": "webhooks/1", "message": "Ech0 webhook test"}
	}`)
	ev, err := (&Ech0Next{}).Parse(nil, body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Subject != "Webhook 测试" {
		t.Fatalf("Subject = %q", ev.Subject)
	}
	if ev.ID != "evt_test" {
		t.Fatalf("ID = %q", ev.ID)
	}
}

func TestParseUnknownType(t *testing.T) {
	body := []byte(`{"id":"evt_1","type":"foo.bar"}`)
	_, err := (&Ech0Next{}).Parse(nil, body)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseIDMismatch(t *testing.T) {
	body := []byte(`{"id":"evt_1","type":"echo.created"}`)
	req, _ := http.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set(headerID, "evt_2")
	_, err := (&Ech0Next{}).Parse(req, body)
	if err == nil {
		t.Fatal("expected mismatch error")
	}
}

func TestVerifyHMAC(t *testing.T) {
	// Known vector from Ech0-Next webhook.Sign.
	key := []byte("0123456789abcdef0123456789abcdef")
	body := []byte(`{"id":"evt_test"}`)
	const (
		eventID   = "evt_test"
		timestamp = "1700000000"
		wantSig   = "XLxUv5muczfkw0krSrjHeUt5Ozu5zI4qXe+G0q73AZA="
	)
	if got := sign(key, eventID, timestamp, body); got != wantSig {
		t.Fatalf("sign = %q, want %q", got, wantSig)
	}

	fixed := time.Unix(1700000000, 0).UTC()
	e := New(&Config{AuthType: AuthHMAC, SecretKey: testSecret()})
	e.now = func() time.Time { return fixed }

	req, _ := http.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set(headerID, eventID)
	req.Header.Set(headerTimestamp, timestamp)
	req.Header.Set(headerSignature, "v1,"+wantSig)

	if err := e.Verify(req, body); err != nil {
		t.Fatal(err)
	}

	req.Header.Set(headerSignature, "v1,AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	if err := e.Verify(req, body); err == nil {
		t.Fatal("expected invalid signature")
	}
}

func TestVerifyAcceptsRotatedSignatures(t *testing.T) {
	body := []byte(`{"id":"evt_test"}`)
	fixed := time.Unix(1700000000, 0).UTC()
	e := New(&Config{AuthType: AuthHMAC, SecretKey: testSecret()})
	e.now = func() time.Time { return fixed }

	good := sign([]byte("0123456789abcdef0123456789abcdef"), "evt_test", "1700000000", body)
	req, _ := http.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set(headerID, "evt_test")
	req.Header.Set(headerTimestamp, "1700000000")
	req.Header.Set(headerSignature, "v1,AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= v1,"+good)

	if err := e.Verify(req, body); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyTimestampSkew(t *testing.T) {
	body := []byte(`{"id":"evt_test"}`)
	fixed := time.Unix(1700000000, 0).UTC()
	e := New(&Config{AuthType: AuthHMAC, SecretKey: testSecret(), MaxSkew: 60})
	e.now = func() time.Time { return fixed }

	ts := fmt.Sprintf("%d", fixed.Unix()-120)
	sig := sign([]byte("0123456789abcdef0123456789abcdef"), "evt_test", ts, body)
	req, _ := http.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set(headerID, "evt_test")
	req.Header.Set(headerTimestamp, ts)
	req.Header.Set(headerSignature, "v1,"+sig)

	if err := e.Verify(req, body); err == nil {
		t.Fatal("expected skew error")
	}
}

func TestVerifyNoneSkipsChecks(t *testing.T) {
	e := New(&Config{AuthType: AuthNone})
	req, _ := http.NewRequest(http.MethodPost, "/", nil)
	if err := e.Verify(req, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
}
