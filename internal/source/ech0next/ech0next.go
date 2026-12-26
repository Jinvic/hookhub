package ech0next

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Jinvic/hookhub/internal/model"
)

// DriverEch0Next is the plugin id used in config `driver:` and Driver().
const DriverEch0Next = "ech0-next"

const (
	headerID        = "webhook-id"
	headerTimestamp = "webhook-timestamp"
	headerSignature = "webhook-signature"
	sigVersion      = "v1"
)

type Ech0Next struct {
	Config *Config
	now    func() time.Time
}

func New(config *Config) *Ech0Next {
	return &Ech0Next{Config: config}
}

func (e *Ech0Next) Driver() string {
	return DriverEch0Next
}

func (e *Ech0Next) Verify(req *http.Request, body []byte) error {
	if e.Config.AuthType == AuthNone {
		return nil
	}

	if err := e.verifyTimestamp(req); err != nil {
		return err
	}

	eventID := req.Header.Get(headerID)
	if eventID == "" {
		return fmt.Errorf("missing %s", headerID)
	}
	timestamp := req.Header.Get(headerTimestamp)
	if timestamp == "" {
		return fmt.Errorf("missing %s", headerTimestamp)
	}

	key, err := decodeSecret(e.Config.SecretKey)
	if err != nil {
		return err
	}
	expected := sign(key, eventID, timestamp, body)
	if !matchSignature(req.Header.Get(headerSignature), expected) {
		return fmt.Errorf("invalid signature")
	}
	return nil
}

func (e *Ech0Next) verifyTimestamp(req *http.Request) error {
	skew := e.Config.skewSeconds()
	if skew < 0 {
		return nil
	}

	raw := req.Header.Get(headerTimestamp)
	if raw == "" {
		return fmt.Errorf("missing %s", headerTimestamp)
	}
	sec, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", headerTimestamp, err)
	}

	ts := time.Unix(sec, 0).UTC()
	now := e.clock()
	diff := now.Sub(ts)
	if diff < 0 {
		diff = -diff
	}
	if diff > time.Duration(skew)*time.Second {
		return fmt.Errorf("timestamp outside allowed skew (%ds)", skew)
	}
	return nil
}

func (e *Ech0Next) Parse(req *http.Request, body []byte) (*model.Event, error) {
	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, fmt.Errorf("unmarshal body: %w", err)
	}
	if data == nil {
		return nil, fmt.Errorf("empty body")
	}

	typ, err := envelopeType(data)
	if err != nil {
		return nil, err
	}

	id, _ := data["id"].(string)
	if req != nil {
		if hdr := req.Header.Get(headerID); hdr != "" {
			if id == "" {
				id = hdr
			} else if id != hdr {
				return nil, fmt.Errorf("id mismatch: body %q vs header %q", id, hdr)
			}
		}
	}
	if id == "" {
		sum := sha256.Sum256(body)
		id = fmt.Sprintf("%s:%s:%x", DriverEch0Next, typ, sum[:8])
	}

	var t time.Time
	if raw, _ := data["occurredTime"].(string); raw != "" {
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return nil, fmt.Errorf("invalid occurredTime: %w", err)
		}
		t = parsed.UTC()
	}

	return &model.Event{
		ID:      id,
		Type:    typ,
		Time:    t,
		Subject: subjectFor(typ),
		Data:    data,
		Raw:     body,
	}, nil
}

func (e *Ech0Next) clock() time.Time {
	if e.now != nil {
		return e.now().UTC()
	}
	return time.Now().UTC()
}

// sign is Standard Webhooks v1: HMAC-SHA256 over id.timestamp.body, base64.
func sign(key []byte, eventID, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(eventID))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func matchSignature(header, expected string) bool {
	want, err := base64.StdEncoding.DecodeString(expected)
	if err != nil {
		return false
	}
	for _, part := range strings.Fields(header) {
		ver, sig, ok := strings.Cut(part, ",")
		if !ok || ver != sigVersion {
			continue
		}
		got, err := base64.StdEncoding.DecodeString(sig)
		if err != nil {
			continue
		}
		if hmac.Equal(got, want) {
			return true
		}
	}
	return false
}
