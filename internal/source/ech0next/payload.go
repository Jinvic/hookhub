package ech0next

import "fmt"

// Event types from Ech0-Next webhook catalog, plus the unsigned-catalog probe.
const (
	TypeEchoCreated          = "echo.created"
	TypeEchoPublished        = "echo.published"
	TypeEchoUpdated          = "echo.updated"
	TypeEchoDeleted          = "echo.deleted"
	TypeCommentCreated       = "comment.created"
	TypeCommentStatusUpdated = "comment.status.updated"
	TypeCommentDeleted       = "comment.deleted"
	TypeWebhookTest          = "webhook.test"
)

var knownTypes = map[string]struct{}{
	TypeEchoCreated:          {},
	TypeEchoPublished:        {},
	TypeEchoUpdated:          {},
	TypeEchoDeleted:          {},
	TypeCommentCreated:       {},
	TypeCommentStatusUpdated: {},
	TypeCommentDeleted:       {},
	TypeWebhookTest:          {},
}

func envelopeType(data map[string]any) (string, error) {
	typ, _ := data["type"].(string)
	if typ == "" {
		return "", fmt.Errorf("missing type")
	}
	if _, ok := knownTypes[typ]; !ok {
		return "", fmt.Errorf("unknown type: %q", typ)
	}
	return typ, nil
}
