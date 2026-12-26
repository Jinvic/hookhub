package ech0next

func subjectFor(typ string) string {
	switch typ {
	case TypeEchoCreated:
		return "动态发布"
	case TypeEchoPublished:
		return "动态公开"
	case TypeEchoUpdated:
		return "动态编辑"
	case TypeEchoDeleted:
		return "动态删除"
	case TypeCommentCreated:
		return "评论创建"
	case TypeCommentStatusUpdated:
		return "评论状态变更"
	case TypeCommentDeleted:
		return "评论删除"
	case TypeWebhookTest:
		return "Webhook 测试"
	default:
		return typ
	}
}
