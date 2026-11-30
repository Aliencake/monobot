package telegram

import tele "gopkg.in/telebot.v3"

// authorize silently rejects every update whose sender, private chat, or
// callback message ownership cannot be tied to the configured user and bot.
func authorize(allowedUserID int64) tele.MiddlewareFunc {
	return func(next tele.HandlerFunc) tele.HandlerFunc {
		return func(c tele.Context) error {
			if !authorized(c, allowedUserID) {
				return nil
			}
			return next(c)
		}
	}
}

func authorized(c tele.Context, allowedUserID int64) bool {
	if c == nil || allowedUserID <= 0 {
		return false
	}

	update := c.Update()
	if update.Callback != nil {
		return authorizedCallback(c, update, allowedUserID)
	}
	return authorizedMessage(update.Message, allowedUserID)
}

func authorizedMessage(message *tele.Message, allowedUserID int64) bool {
	return message != nil &&
		message.Sender != nil && message.Sender.ID == allowedUserID &&
		message.SenderChat == nil &&
		authorizedPrivateChat(message.Chat, allowedUserID)
}

func authorizedCallback(c tele.Context, update tele.Update, allowedUserID int64) bool {
	// An update has one payload. Reject malformed mixed updates and inline
	// callbacks, which have no associated private message to validate.
	if update.Message != nil {
		return false
	}
	callback := update.Callback
	if callback.Sender == nil || callback.Sender.ID != allowedUserID ||
		callback.MessageID != "" || callback.Message == nil {
		return false
	}

	bot := c.Bot()
	return bot != nil && bot.Me != nil &&
		callback.Message.Sender != nil && callback.Message.Sender.ID == bot.Me.ID &&
		callback.Message.SenderChat == nil &&
		authorizedPrivateChat(callback.Message.Chat, allowedUserID)
}

func authorizedPrivateChat(chat *tele.Chat, allowedUserID int64) bool {
	return chat != nil && chat.Type == tele.ChatPrivate && chat.ID == allowedUserID
}
