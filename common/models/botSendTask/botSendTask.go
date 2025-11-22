package botSendTask

import (
	tele "gopkg.in/telebot.v4"
)

type BotSendTaskAction uint8

const (
	ActionSendMessage BotSendTaskAction = iota
	ActionSendMessageWithMarkup
	ActionSendAlbum
)

type BotSendTaskItem struct {
	Action       BotSendTaskAction
	TargetUserId int64
	Album        *tele.Album
	Opts         *tele.SendOptions
	Message      *string
	Markup       *tele.ReplyMarkup
}

type BotSendTaskItemGroup []BotSendTaskItem
