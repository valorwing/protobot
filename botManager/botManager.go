package botManager

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"protobot/common/idWaiter"
	"protobot/common/models/botSendTask"
	"protobot/common/models/olxApiAdvFullResponse"
	"protobot/common/safeQueue"
	"protobot/common/sliceFilter"
	"protobot/common/stringsStripper"
	"protobot/common/timeFormatter"
	"protobot/config/configHolder"
	"protobot/olx/advItemsOlxRequest"
	"protobot/usersManager"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	tele "gopkg.in/telebot.v4"
)

const QUEUE_CAP = 2000

var (
	instance *BotManager = nil
	once                 = &sync.Once{}
)

type BotManager struct {
	internalBot                           *tele.Bot
	internalBotMtx                        sync.Mutex
	internalSendQueue                     *safeQueue.SafeQueue[botSendTask.BotSendTaskItemGroup]
	runContext                            context.Context
	contextCancelFunc                     func()
	internalSendQueueStoppedReadWaitGroup sync.WaitGroup
}

func newBotManager() *BotManager {
	var retVal = &BotManager{
		internalBotMtx:                        sync.Mutex{},
		internalSendQueue:                     safeQueue.NewSafeQueue[botSendTask.BotSendTaskItemGroup](QUEUE_CAP),
		internalSendQueueStoppedReadWaitGroup: sync.WaitGroup{},
	}

	retVal.runContext, retVal.contextCancelFunc = context.WithCancel(context.Background())
	retVal.internalSendQueueStoppedReadWaitGroup.Add(1)
	go retVal.dequeueLoop()

	return retVal
}

func (bm *BotManager) EnqueueSendMessages(group botSendTask.BotSendTaskItemGroup) {
	bm.internalSendQueue.Enqueue(group)
}

func (bm *BotManager) dequeueLoop() {
	defer bm.internalSendQueueStoppedReadWaitGroup.Done()

	send := func(group botSendTask.BotSendTaskItemGroup) {

		sendMap := map[int64]botSendTask.BotSendTaskItemGroup{}

		for _, v := range group {
			setted, ok := sendMap[v.TargetUserId]
			if !ok {
				setted = make(botSendTask.BotSendTaskItemGroup, 0)
			}
			setted = append(setted, v)
			sendMap[v.TargetUserId] = setted
		}

		//Now is gropped send it!

		for userId, sendTasks := range sendMap {

			idWaiter.Get().Wait(userId)
			idWaiter.Get().Add(userId)

			for _, task := range sendTasks {

				switch task.Action {
				case botSendTask.ActionSendMessage:
					bm.ForceSendMessageWithUserId(userId, *task.Message, task.Opts)
				case botSendTask.ActionSendMessageWithMarkup:
					bm.ForceSendMessageWithUserIdMarkup(userId, *task.Message, task.Opts, task.Markup)
				case botSendTask.ActionSendAlbum:
					bm.ForceSendAlbumWithUserId(userId, *task.Album, task.Opts)
				}

			}
			idWaiter.Get().Remove(userId)

		}
	}

	for {

		select {

		case <-bm.runContext.Done():

			sendable := make(botSendTask.BotSendTaskItemGroup, 0)

			for {
				items, ok := bm.internalSendQueue.Dequeue()
				sendable = append(sendable, items...)
				if !ok {
					break
				}
			}

			send(sendable)
			return
		default:
			items, ok := bm.internalSendQueue.TryWaitDequeue(500 * time.Millisecond)
			if !ok {
				continue
			}
			send(items)
		}

	}
}

func GetInstance() *BotManager {

	once.Do(func() {
		instance = newBotManager()
	})

	return instance
}

func (bm *BotManager) Stop() {
	bm.contextCancelFunc()
	bm.internalSendQueueStoppedReadWaitGroup.Wait()
	bm.internalSendQueue.Close()
	bm.internalBotMtx.Lock()
	bm.internalBot.Stop()
	bm.internalBotMtx.Unlock()
}

func (bm *BotManager) Setup() error {
	pref := tele.Settings{
		Token:  configHolder.GetInstance().GetConfig().BotToken,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}
	internalBot, err := tele.NewBot(pref)
	if err != nil {
		return fmt.Errorf("Setup Bot Error tele.NewBot err: %s", err.Error())
	}
	defer bm.internalBotMtx.Unlock()
	bm.internalBotMtx.Lock()
	bm.internalBot = internalBot

	err = bm.internalBot.SetCommands([]tele.Command{
		{Text: "me", Description: "ℹ️ Проверить доступ к системе. Получить информацию для получения доступа"},
		{Text: "list", Description: "📋 Получить пронумерованый список отслеживаемых OLX ссылок"},
		{Text: "addurl", Description: "👀 Добавить OLX ссылку для отслеживания"},
		{Text: "removeurl", Description: "🗑 Удалить OLX ccылку"},
		{Text: "removeindex", Description: "🗑️ Удалить OLX ссылку по номеру в списке"},
		{Text: "clearall", Description: "🗑 Удалить все отслеживаемые ссылки"},
		{Text: "getlast10", Description: "📥 Немедленно получить 10 самых новых обьявлений по номеру в списке"},
		{Text: "help", Description: "🛠 Помощь по protobot"},
	})

	if err != nil {
		return err
	}

	bm.internalBot.Handle("/stat", func(ctx tele.Context) error {
		log.Println("Receive ip")
		inputMsg := ctx.Message()
		userId := inputMsg.Sender.ID
		idWaiter.Get().Wait(userId)
		idWaiter.Get().Add(userId)
		defer idWaiter.Get().Remove(userId)

		if inputMsg.Sender.ID != configHolder.GetInstance().GetConfig().SuperUserId {
			ForceSendContext(ctx, "*❌ У вас нет доступа*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return fmt.Errorf("access denied")
		}

		ForceSendContext(ctx, "⌛ Определение IP пожалуйста подождите", &tele.SendOptions{
			ParseMode: tele.ModeDefault,
		})

		resp, err := http.Get("https://api.ipify.org?format=json")

		if err != nil {
			ForceSendContext(ctx, fmt.Sprint("❌ Ошибка запроса. Данные :", err), &tele.SendOptions{
				ParseMode: tele.ModeDefault,
			})

			return nil
		}

		dataResp, err := io.ReadAll(resp.Body)
		if err != nil {
			ForceSendContext(ctx, fmt.Sprint("❌ Ошибка запроса (боди). Данные :", err), &tele.SendOptions{
				ParseMode: tele.ModeDefault,
			})

			return nil
		}

		resp.Body.Close()
		mapResp := map[string]interface{}{}
		err = json.Unmarshal(dataResp, &mapResp)
		if err != nil {
			ForceSendContext(ctx, fmt.Sprint("❌ Ошибка запроса (json). Данные :", err), &tele.SendOptions{
				ParseMode: tele.ModeDefault,
			})

			return nil
		}

		ip, ok := mapResp["ip"].(string)
		if !ok {
			ForceSendContext(ctx, "❌ Ошибка запроса не удалось получить поле ip.", &tele.SendOptions{
				ParseMode: tele.ModeDefault,
			})

			return nil
		}

		ForceSendContext(ctx, fmt.Sprint("✅ IP: ", ip), &tele.SendOptions{
			ParseMode: tele.ModeDefault,
		})
		return nil

	})

	bm.internalBot.Handle("/start", func(ctx tele.Context) error {

		inputMsg := ctx.Message()
		userId := inputMsg.Sender.ID
		idWaiter.Get().Wait(userId)
		idWaiter.Get().Add(userId)
		defer idWaiter.Get().Remove(userId)

		helloMessage := "**👋 Добро пожаловать** \n\n"

		helpMessage := `# 🛠 Помощь по **protobot**

**protobot** — это бот, который отслеживает поисковые запросы на платформе **OLX**.  

## 🔹 Как это работает
1. Заходите на **OLX** и выбираете интересующую вас категорию.  
2. Настраиваете фильтры: валюту, регион и другие параметры.  
3. Берёте ссылку из браузера и вставляете её в **protobot**.  
4. Как только появятся новые объявления по вашей ссылке, бот пришлёт их вам сюда.  

> ⚠️ Обратите внимание:
> - Отслеживаются **неплатные** объявления (не пропиаренные OLX).  
> - Время реакции: **1-15 минут**.  
> - После добавления ссылки первая пачка сообщений может содержать объявления **3–5 часов давности**.  

## 📋 Основные возможности
- **Список отслеживаемых ссылок**: /list  
  - Через позицию в списке будут привязываться уведомления.  
- **Немедленное получение последних 10 сообщений**.  
- **Количество одновременно отслеживаемых ссылок не ограничено**.  

## 💡 Дополнительно
- Все команды с автодополнением и помощью вы можете увидеть в меню — кнопка слева от строки ввода текста.  
- Исследуйте функционал и пользуйтесь ботом для удобного отслеживания объявлений!  

`
		ForceSendContext(ctx, helloMessage+helpMessage, &tele.SendOptions{
			ParseMode: tele.ModeMarkdown,
		})
		return nil

	})

	bm.internalBot.Handle("/help", func(ctx tele.Context) error {
		inputMsg := ctx.Message()
		userId := inputMsg.Sender.ID
		idWaiter.Get().Wait(userId)
		idWaiter.Get().Add(userId)
		defer idWaiter.Get().Remove(userId)
		if !slices.Contains(configHolder.GetInstance().GetConfig().UsersAllowedIds, inputMsg.Sender.ID) {
			ForceSendContext(ctx, "*❌ У вас нет доступа*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return fmt.Errorf("access denied")
		}
		helpMessage := `# 🛠 Помощь по **protobot**

**protobot** — это бот, который отслеживает поисковые запросы на платформе **OLX**.  

## 🔹 Как это работает
1. Заходите на **OLX** и выбираете интересующую вас категорию.  
2. Настраиваете фильтры: валюту, регион и другие параметры.  
3. Берёте ссылку из браузера и вставляете её в **protobot**.  
4. Как только появятся новые объявления по вашей ссылке, бот пришлёт их вам сюда.  

> ⚠️ Обратите внимание:
> - Отслеживаются **неплатные** объявления (не пропиаренные OLX).  
> - Время реакции: **1-15 минут**.  
> - После добавления ссылки первая пачка сообщений может содержать объявления **3–5 часов давности**.  

## 📋 Основные возможности
- **Список отслеживаемых ссылок**: /list  
  - Через позицию в списке будут привязываться уведомления.  
- **Немедленное получение последних 10 сообщений**.  
- **Количество одновременно отслеживаемых ссылок не ограничено**.  

## 💡 Дополнительно
- Все команды с автодополнением и помощью вы можете увидеть в меню — кнопка слева от строки ввода текста.  
- Исследуйте функционал и пользуйтесь ботом для удобного отслеживания объявлений!  

`

		ForceSendContext(ctx, helpMessage, &tele.SendOptions{
			ParseMode: tele.ModeMarkdown,
		})
		return nil
	})

	bm.internalBot.Handle("/me", func(ctx tele.Context) error {
		inputMsg := ctx.Message()
		userId := inputMsg.Sender.ID
		idWaiter.Get().Wait(userId)
		idWaiter.Get().Add(userId)
		defer idWaiter.Get().Remove(userId)
		respMessage := fmt.Sprintf("*Ваш ID:* `%d` \n\n", userId)
		if !slices.Contains(configHolder.GetInstance().GetConfig().UsersAllowedIds, inputMsg.Sender.ID) {
			respMessage = respMessage + "*❌ У вас нет доступа*\n\n"
		} else {
			respMessage = respMessage + "*✅ У вас есть доступ*\n\n"
		}
		ForceSendContext(ctx, respMessage, &tele.SendOptions{
			ParseMode: tele.ModeMarkdown,
		})
		return nil
	})

	bm.internalBot.Handle("/addurl", func(ctx tele.Context) error {
		inputMsg := ctx.Message()
		userId := inputMsg.Sender.ID
		idWaiter.Get().Wait(userId)
		idWaiter.Get().Add(userId)
		defer idWaiter.Get().Remove(userId)
		if !slices.Contains(configHolder.GetInstance().GetConfig().UsersAllowedIds, inputMsg.Sender.ID) {
			ForceSendContext(ctx, "*❌ У вас нет доступа*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return fmt.Errorf("access denied")
		}
		data := ""
		if len(ctx.Args()) == 1 {
			data = ctx.Args()[0]
		} else {
			ForceSendContext(ctx, "*❌ Ошибка формата используйте* `/addurl` *https://www.olx.ua/uk/...* `где` *https://www.olx.ua/uk/...* `ваша ссылка без пробелов`", &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
			return nil
		}
		err := usersManager.GetInstance().AddLink(data, userId)
		if err != nil {
			if err.Error() == "non fatal: link exist" {
				ForceSendContext(ctx, fmt.Sprintf("*❌ Ошибка.* `Ссылка:` *%s* `уже добавлена`", data), &tele.SendOptions{
					ParseMode:             tele.ModeMarkdown,
					DisableWebPagePreview: true,
				})
				return err
			} else if strings.HasPrefix(err.Error(), "fatal ui: bad link. err:") {
				ForceSendContext(ctx, fmt.Sprintf("*❌ Ошибка.* `Ссылка:` *%s* `не прошла валидацию. Служебная информация %s`", data, err.Error()), &tele.SendOptions{
					ParseMode:             tele.ModeMarkdown,
					DisableWebPagePreview: true,
				})
				return err
			} else {
				ForceSendContext(ctx, fmt.Sprintf("*❌ Неизвестная ошибка.* `Служебная информация: %s`", err.Error()), &tele.SendOptions{
					ParseMode:             tele.ModeMarkdown,
					DisableWebPagePreview: true,
				})
				return err
			}
		}

		ForceSendContext(ctx, fmt.Sprintf("*✅ Операция выполнена успешно.* `Ссылка: `*%s*` остлеживается`", data), &tele.SendOptions{
			ParseMode:             tele.ModeMarkdown,
			DisableWebPagePreview: true,
		})
		return nil
	})

	bm.internalBot.Handle("/removeurl", func(ctx tele.Context) error {
		inputMsg := ctx.Message()
		userId := inputMsg.Sender.ID
		idWaiter.Get().Wait(userId)
		idWaiter.Get().Add(userId)
		defer idWaiter.Get().Remove(userId)
		if !slices.Contains(configHolder.GetInstance().GetConfig().UsersAllowedIds, inputMsg.Sender.ID) {
			ForceSendContext(ctx, "*❌ У вас нет доступа*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return fmt.Errorf("access denied")
		}

		data := ""
		if len(ctx.Args()) == 1 {
			data = ctx.Args()[0]
		} else {
			ForceSendContext(ctx, "*❌ Ошибка формата* используйте `/removeurl` *https://www.olx.ua/uk/...* `где` *https://www.olx.ua/uk/...* `ваша ссылка без пробелов`", &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
			return nil
		}

		err = usersManager.GetInstance().RemoveLink(data, userId)
		if err != nil {
			if err.Error() == "non fatal: removed link not exist" {
				ForceSendContext(ctx, "*❌ Ошибка* `Ccылка:` *%s* `не была добавлена. Нечего удалять`", &tele.SendOptions{
					ParseMode:             tele.ModeMarkdown,
					DisableWebPagePreview: true,
				})
			} else {
				ForceSendContext(ctx, fmt.Sprintf("*❌ Неизвестная ошибка.* `Служебная информация: %s`", err.Error()), &tele.SendOptions{
					ParseMode:             tele.ModeMarkdown,
					DisableWebPagePreview: true,
				})
			}
			return err
		} else {

			ForceSendContext(ctx, fmt.Sprintf("*✅ Операция выполнена успешно.* `Ссылка: `*%s*` удалена`", data), &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
		}
		return nil
	})

	bm.internalBot.Handle("/removeindex", func(ctx tele.Context) error {
		inputMsg := ctx.Message()
		userId := inputMsg.Sender.ID
		idWaiter.Get().Wait(userId)
		idWaiter.Get().Add(userId)
		defer idWaiter.Get().Remove(userId)
		if !slices.Contains(configHolder.GetInstance().GetConfig().UsersAllowedIds, userId) {
			ForceSendContext(ctx, "*❌ У вас нет доступа*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return fmt.Errorf("access denied")
		}

		data := ""
		if len(ctx.Args()) == 1 {
			data = ctx.Args()[0]
		} else {
			ForceSendContext(ctx, "*❌ Ошибка формата* используйте `/removeindex` *1* `где` *1* `ваша ссылка которую вы хотите удалить пронумерованый список ссылок в след сообщении`", &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
			urls := usersManager.GetInstance().ListLinksByUserId(userId)
			if len(urls) == 0 {
				ForceSendContext(ctx, "*😢 У вас нет добавленных ссылок*", &tele.SendOptions{
					ParseMode: tele.ModeMarkdown,
				})
				return nil
			}

			replyMessage := "*ℹ️ Ваши добавленные ссылки:*\n\n"
			template := "**%d.** *%s* \n\n *📍 Область поиска: %s* \n\n 🌐Ссылка на поиск: `%s`\n\n"

			for i, v := range urls {
				replyMessage = replyMessage + fmt.Sprintf(template, i+1, v.Title, v.Location, v.OriginalURL)
			}

			ForceSendContext(ctx, replyMessage, &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})

			return nil
		}
		index, err := strconv.Atoi(data)
		if err != nil {
			ForceSendContext(ctx, fmt.Sprintf("*❌ Ошибка формата %s не число* используйте `/removeindex` *1* `где` *1* `ваша ссылка которую вы хотите удалить пронумерованый список ссылок в след сообщении`", data), &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
			urls := usersManager.GetInstance().ListLinksByUserId(userId)
			if len(urls) == 0 {
				ForceSendContext(ctx, "*😢 У вас нет добавленных ссылок*", &tele.SendOptions{
					ParseMode: tele.ModeMarkdown,
				})
				return nil
			}

			replyMessage := "*ℹ️ Ваши добавленные ссылки:*\n\n"
			template := "**%d.** *%s* \n\n *📍 Область поиска: %s* \n\n 🌐Ссылка на поиск: `%s`\n\n"

			for i, v := range urls {
				replyMessage = replyMessage + fmt.Sprintf(template, i+1, v.Title, v.Location, v.OriginalURL)
			}

			ForceSendContext(ctx, replyMessage, &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
			return nil
		}
		err = usersManager.GetInstance().RemoveLinkByPosition(index-1, userId)
		if err != nil {
			if err.Error() == "non fatal: removed link invalid index" {
				ForceSendContext(ctx, fmt.Sprintf("*❌ Ошибка ccылки по номером %d не cуществует* используйте `/removeindex` *1* `где` *1* `ваша ссылка которую вы хотите удалить пронумерованый список ссылок в след сообщении`", index), &tele.SendOptions{
					ParseMode:             tele.ModeMarkdown,
					DisableWebPagePreview: true,
				})
				urls := usersManager.GetInstance().ListLinksByUserId(userId)
				if len(urls) == 0 {
					ForceSendContext(ctx, "*😢 У вас нет добавленных ссылок*", &tele.SendOptions{
						ParseMode: tele.ModeMarkdown,
					})
					return nil
				}

				replyMessage := "*ℹ️ Ваши добавленные ссылки:*\n\n"
				template := "**%d.** *%s* \n\n *📍 Область поиска: %s* \n\n 🌐Ссылка на поиск: `%s`\n\n"

				for i, v := range urls {
					replyMessage = replyMessage + fmt.Sprintf(template, i+1, v.Title, v.Location, v.OriginalURL)
				}

				ForceSendContext(ctx, replyMessage, &tele.SendOptions{
					ParseMode:             tele.ModeMarkdown,
					DisableWebPagePreview: true,
				})
				return nil
			} else {
				ForceSendContext(ctx, fmt.Sprintf("*❌ Неизвестная ошибка.* `Служебная информация: %s`", err.Error()), &tele.SendOptions{
					ParseMode:             tele.ModeMarkdown,
					DisableWebPagePreview: true,
				})
				return nil
			}
		}
		ForceSendContext(ctx, fmt.Sprintf("*✅ Операция выполнена успешно.* `Ссылка под номером %d удалена успешно след сообщение - это обновленный список ссылок`", index), &tele.SendOptions{
			ParseMode:             tele.ModeMarkdown,
			DisableWebPagePreview: true,
		})
		replyMessage := "*ℹ️ Ваши добавленные ссылки:*\n\n"
		template := "**%d.** *%s* \n\n *📍 Область поиска: %s* \n\n 🌐Ссылка на поиск: `%s`\n\n"

		urls := usersManager.GetInstance().ListLinksByUserId(userId)
		if len(urls) == 0 {
			ForceSendContext(ctx, "*😢 У вас нет добавленных ссылок*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return nil
		}

		for i, v := range urls {
			replyMessage = replyMessage + fmt.Sprintf(template, i+1, v.Title, v.Location, v.OriginalURL)
		}

		ForceSendContext(ctx, replyMessage, &tele.SendOptions{
			ParseMode:             tele.ModeMarkdown,
			DisableWebPagePreview: true,
		})
		return nil
	})

	bm.internalBot.Handle("/clearall", func(ctx tele.Context) error {
		inputMsg := ctx.Message()
		userId := inputMsg.Sender.ID
		idWaiter.Get().Wait(userId)
		idWaiter.Get().Add(userId)
		defer idWaiter.Get().Remove(userId)
		if !slices.Contains(configHolder.GetInstance().GetConfig().UsersAllowedIds, userId) {
			ForceSendContext(ctx, "*❌ У вас нет доступа*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return fmt.Errorf("access denied")
		}

		urls := usersManager.GetInstance().ListLinksByUserId(userId)
		if len(urls) == 0 {
			ForceSendContext(ctx, "*❌ Список ссылок и так пуст нечего удалять*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return nil
		}
		var err error
		for _, v := range urls {
			err = usersManager.GetInstance().RemoveLink(v.OriginalURL, userId)
			if err != nil {
				break
			}
		}
		if err != nil {
			ForceSendContext(ctx, fmt.Sprintf("*❌ Неизвестная ошибка. Служебная информация: *, `%s`", err), &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return nil
		}

		ForceSendContext(ctx, "*✅ Операция выполнена успешно. Список ссылок очищен*", &tele.SendOptions{
			ParseMode: tele.ModeMarkdown,
		})
		return nil
	})

	bm.internalBot.Handle("/getlast10", func(ctx tele.Context) error {
		inputMsg := ctx.Message()
		userId := inputMsg.Sender.ID
		idWaiter.Get().Wait(userId)
		idWaiter.Get().Add(userId)
		defer idWaiter.Get().Remove(userId)
		if !slices.Contains(configHolder.GetInstance().GetConfig().UsersAllowedIds, userId) {
			ForceSendContext(ctx, "*❌ У вас нет доступа*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return fmt.Errorf("access denied")
		}

		data := ""
		if len(ctx.Args()) == 1 {
			data = ctx.Args()[0]
		} else {
			ForceSendContext(ctx, "*❌ Ошибка формата* используйте `/getlast10` *1* `где` *1* `ваша ссылка по которой вы хотите получить последних 10 обьявлений, пронумерованый список ссылок в след сообщении`", &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
			urls := usersManager.GetInstance().ListLinksByUserId(userId)
			if len(urls) == 0 {
				ForceSendContext(ctx, "*😢 У вас нет добавленных ссылок.Добавьте хотя бы одну*", &tele.SendOptions{
					ParseMode: tele.ModeMarkdown,
				})
				return nil
			}

			replyMessage := "*ℹ️ Ваши добавленные ссылки:*\n\n"
			template := "**%d.** *%s* \n\n *📍 Область поиска: %s* \n\n 🌐Ссылка на поиск: `%s`\n\n"

			for i, v := range urls {
				replyMessage = replyMessage + fmt.Sprintf(template, i+1, v.Title, v.Location, v.OriginalURL)
			}

			ForceSendContext(ctx, replyMessage, &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})

			return nil
		}
		index, err := strconv.Atoi(data)
		if err != nil {
			ForceSendContext(ctx, fmt.Sprintf("*❌ Ошибка формата %s не число* используйте `/getlast10` *1* `где` *1* `ваша ссылка по которой вы хотите получить последних 10 обьявлений, пронумерованый список ссылок в след сообщении`", data), &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
			urls := usersManager.GetInstance().ListLinksByUserId(userId)
			if len(urls) == 0 {
				ForceSendContext(ctx, "*😢 У вас нет добавленных ссылок. Добавьте хотя бы одну*", &tele.SendOptions{
					ParseMode: tele.ModeMarkdown,
				})
				return nil
			}

			replyMessage := "*ℹ️ Ваши добавленные ссылки:*\n\n"
			template := "**%d.** *%s* \n\n *📍 Область поиска: %s* \n\n 🌐Ссылка на поиск: `%s`\n\n"

			for i, v := range urls {
				replyMessage = replyMessage + fmt.Sprintf(template, i+1, v.Title, v.Location, v.OriginalURL)
			}

			ForceSendContext(ctx, replyMessage, &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
			return nil
		}

		urls := usersManager.GetInstance().ListLinksByUserId(userId)
		if len(urls) == 0 {
			ForceSendContext(ctx, "*😢 У вас нет добавленных ссылок. Добавьте хотя бы одну*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return nil
		}

		finalIndex := index - 1

		indexIsCorrect := finalIndex >= 0 && finalIndex < len(urls)

		if !indexIsCorrect {
			ForceSendContext(ctx, fmt.Sprintf("*❌ Ошибка ccылки по номером %d не cуществует* используйте `/getlast10` *1* `где` *1* `ваша ссылка по которой вы хотите получить последних 10 обьявлений, пронумерованый список ссылок в след сообщении`", index), &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
			urls := usersManager.GetInstance().ListLinksByUserId(userId)
			if len(urls) == 0 {
				ForceSendContext(ctx, "*😢 У вас нет добавленных ссылок*", &tele.SendOptions{
					ParseMode: tele.ModeMarkdown,
				})
				return nil
			}

			replyMessage := "*ℹ️ Ваши добавленные ссылки:*\n\n"
			template := "**%d.** *%s* \n\n *📍 Область поиска: %s* \n\n 🌐Ссылка на поиск: `%s`\n\n"

			for i, v := range urls {
				replyMessage = replyMessage + fmt.Sprintf(template, i+1, v.Title, v.Location, v.OriginalURL)
			}

			ForceSendContext(ctx, replyMessage, &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			})
			return nil
		}

		ForceSendContext(ctx, "*⏳ Пожалуйста подождите, ваш запрос обрабатывается...*", &tele.SendOptions{
			ParseMode: tele.ModeMarkdown,
		})
		targetURLInfo := urls[finalIndex]

		advResp, err := advItemsOlxRequest.GetNewest40Adv(&targetURLInfo)
		if err != nil {
			ForceSendContext(ctx, fmt.Sprintf("*❌ Неизвестная ошибка. Служебная информация: *, `GetNewest40Adv err: %s`", err), &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return nil
		}

		//filter only not promouted adv
		advertsOrganic := make([]olxApiAdvFullResponse.OlxAdvert, 0, 40)
		for i := range advResp.Data.ClientCompatibleListings.Adverts {
			if !slices.Contains(advResp.Data.ClientCompatibleListings.Metadata.Promoted, i) {
				advertsOrganic = append(advertsOrganic, advResp.Data.ClientCompatibleListings.Adverts[i])
			}
		}

		log.Println("advertsOrganic len: ", len(advertsOrganic))

		advertsOrganic = sliceFilter.FilterInPlace(advertsOrganic, func(oa olxApiAdvFullResponse.OlxAdvert) bool {
			return oa.Status == "active"
		})

		//sort
		sort.Slice(advertsOrganic, func(i, j int) bool {
			return advertsOrganic[i].CreatedAtTime.After(advertsOrganic[j].CreatedAtTime)
		})

		//truncate 10
		if len(advertsOrganic) > 10 {
			advertsOrganic = advertsOrganic[:10]
		}

		usersManager.GetInstance().SetLastSendedId(targetURLInfo.OriginalURL, userId, advertsOrganic[0].Id, advertsOrganic[0].CreatedAtTime)

		//reverse sort for send
		sort.Slice(advertsOrganic, func(i, j int) bool {
			return advertsOrganic[j].CreatedAtTime.After(advertsOrganic[i].CreatedAtTime)
		})

		for _, advert := range advertsOrganic {

			album := tele.Album{}
			for _, v := range advert.GetImagesURLS() {
				photo := &tele.Photo{
					File: tele.FromURL(v),
				}
				album = append(album, photo)
			}

			ForceSendAlbum(ctx, album, &tele.SendOptions{
				DisableNotification: true,
			})

			message := fmt.Sprintf("📢 Ответ по запросу: %s (под номером %d в списке)\n\n", targetURLInfo.Title, index)

			message = message + fmt.Sprintf("📰 *%s*\n\n", stringsStripper.StripHTML(advert.Title))
			description := stringsStripper.StripHTML(advert.Description)
			if len(description) > 400 {
				description = description[:400] + "..."
			}
			message = message + fmt.Sprintf("%s\n\n", description)

			priceStringComponent := "*💵 Цена:* "

			var priceOptionData map[string]any = nil
			var priceOptionDataOk = false
			for _, v := range advert.ExtaData {
				if k, kErr := v.GetParamKey(); kErr == nil && k == "price" {
					priceOptionData, priceOptionDataOk = v["value"].(map[string]any)
					break
				}
			}
			if priceOptionDataOk {
				price, ok := priceOptionData["label"].(string)
				if ok {
					priceStringComponent = priceStringComponent + price
				} else {
					priceStringComponent = priceStringComponent + "не удалось определить"
				}
			} else {
				priceStringComponent = priceStringComponent + "не удалось определить"
			}
			message = message + priceStringComponent + "\n\n"

			filteredOptions := sliceFilter.FilterInPlace(advert.ExtaData, func(p olxApiAdvFullResponse.KeyedParamItem) bool {
				key, kErr := p.GetParamKey()

				return kErr == nil && key != "price"
			})

			extraOptionsComponent := "ℹ️ Дополнительная информация: \n\n "
			//▸

			for _, option := range filteredOptions {
				if len(extraOptionsComponent) >= 1500 {
					break
				}
				valueLabel := ""
				valueLabelOk := false
				label, labelOk := option["name"].(string)
				if labelOk {
					value, ok := option["value"].(map[string]any)
					if ok {
						valueLabel, valueLabelOk = value["label"].(string)
					}
				}

				fixedLabel := strings.ReplaceAll(stringsStripper.StripHTML(label), "\n", "")
				fixedValue := strings.ReplaceAll(stringsStripper.StripHTML(valueLabel), "\n", "")
				if valueLabelOk && labelOk && len(fixedValue) > 0 && len(fixedLabel) > 4 {
					extraOptionsComponent = extraOptionsComponent + "\t▸ " + fixedLabel + " : " + fixedValue + "\n"
				}

			}
			extraOptionsComponent = extraOptionsComponent + "\n"
			message = message + extraOptionsComponent

			city := ""
			if advert.Location != nil && advert.Location.City != nil {
				city = advert.Location.City.Name
			}
			distr := ""
			if advert.Location != nil && advert.Location.District != nil {
				distr = advert.Location.District.Name
			}
			region := ""
			if advert.Location != nil && advert.Location.Region != nil {
				region = advert.Location.Region.Name
			}
			city = strings.ReplaceAll(city, " ", "")
			distr = strings.ReplaceAll(distr, " ", "")
			city = strings.ReplaceAll(city, "\t", "")
			city = strings.ReplaceAll(city, "\n", "")
			distr = strings.ReplaceAll(distr, "\t", "")
			distr = strings.ReplaceAll(distr, "\n", "")
			loc := "📍 Расположение: " + city
			if distr != "" {
				if city != "" {
					loc = loc + "/"
				}
				loc = loc + distr
			}
			if region != "" {
				if distr != "" || city != "" && (distr != " ") {
					loc = loc + ", "
				}
				loc = loc + region
			}

			message = message + loc + "\n\n"
			createdAtTextComponent := "*🕰️ Обьявление опубликовано на OLX:* " + timeFormatter.FormatRussian(advert.CreatedAtTime) + "\n"

			message = message + createdAtTextComponent

			sendLagTextComponent := fmt.Sprintf("*⏱️ Вы получили обьявление на %s позднее*", timeFormatter.FormatRussianDuration(time.Since(advert.CreatedAtTime)))

			message = message + sendLagTextComponent

			markup := &tele.ReplyMarkup{}
			markup.Inline(
				markup.Row(tele.Btn{
					Text: "Открыть на OLX",
					URL:  advert.Url,
				}))

			ForceSendContextMarkup(ctx, message, &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			}, markup)

			//send images and map
			//send title, desciption, price, options
			//and add for last

		}
		ForceSendContext(ctx, "*✅ Операция выполнена успешно. Вы получили последних 10 обьявлений по вашему запросу*", &tele.SendOptions{
			ParseMode: tele.ModeMarkdown,
		})
		return nil
	})

	bm.internalBot.Handle("/list", func(ctx tele.Context) error {

		inputMsg := ctx.Message()
		userId := inputMsg.Sender.ID
		idWaiter.Get().Wait(userId)
		idWaiter.Get().Add(userId)
		defer idWaiter.Get().Remove(userId)
		if !slices.Contains(configHolder.GetInstance().GetConfig().UsersAllowedIds, userId) {
			ForceSendContext(ctx, "*❌ У вас нет доступа*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return fmt.Errorf("access denied")
		}

		urls := usersManager.GetInstance().ListLinksByUserId(userId)
		if len(urls) == 0 {
			ForceSendContext(ctx, "*😢 У вас нет добавленных ссылок*", &tele.SendOptions{
				ParseMode: tele.ModeMarkdown,
			})
			return nil
		}

		replyMessage := "*ℹ️ Ваши добавленные ссылки:*\n\n"
		template := "**%d.** *%s* \n\n *📍 Область поиска: %s* \n\n 🌐Ссылка на поиск: `%s`\n\n"

		for i, v := range urls {
			replyMessage = replyMessage + fmt.Sprintf(template, i+1, v.Title, v.Location, v.OriginalURL)
		}

		ForceSendContext(ctx, replyMessage, &tele.SendOptions{
			ParseMode:             tele.ModeMarkdown,
			DisableWebPagePreview: true,
		})

		return nil
	})

	go bm.internalBot.Start()
	log.Println("Bot online")

	uTuple := usersManager.GetInstance().GetAllUsersAllLinks()

	messagesHello := make(botSendTask.BotSendTaskItemGroup, 0, len(uTuple))
	for _, v := range uTuple {
		msg := "💻 protobot перезапустился. Ваши пропущенные обьявления будут вам отосланы в ближайшее время."
		messagesHello = append(messagesHello, botSendTask.BotSendTaskItem{
			Action:       botSendTask.ActionSendMessage,
			Message:      &msg,
			TargetUserId: v.UserId,
			Opts: &tele.SendOptions{
				ParseMode:             tele.ModeMarkdown,
				DisableWebPagePreview: true,
			},
		})
	}
	bm.EnqueueSendMessages(messagesHello)

	return nil
}

func (bm *BotManager) ForceSendMessageWithUserId(userId int64, what string, opts *tele.SendOptions) {
	maxTry := 5
	messageSended := false
	for {
		if maxTry == 0 {
			break
		}
		bm.internalBotMtx.Lock()
		_, err := bm.internalBot.Send(tele.ChatID(userId), what, opts)
		bm.internalBotMtx.Unlock()
		if err != nil {
			log.Println("ForceSendMessageWithUserId warn fail send err: ", err)
			maxTry -= 1
			time.Sleep(15 * time.Second)
		} else {
			messageSended = true
			break
		}
	}
	if !messageSended {
		panic("message not sended is critical issue")
	}

}

func ForceSendContext(ctx tele.Context, what string, opts *tele.SendOptions) {
	maxTry := 5
	messageSended := false
	for {
		if maxTry == 0 {
			break
		}
		err := ctx.Send(what, opts)
		if err != nil {
			log.Println("ForceSendContext warn fail send err: ", err)
			maxTry -= 1
			time.Sleep(15 * time.Second)
		} else {
			messageSended = true
			break
		}
	}
	if !messageSended {
		panic("message not sended is critical issue")
	}
}

func (bm *BotManager) ForceSendMessageWithUserIdMarkup(userId int64, what string, opts *tele.SendOptions, markup *tele.ReplyMarkup) {
	maxTry := 5
	messageSended := false
	for {
		if maxTry == 0 {
			break
		}
		bm.internalBotMtx.Lock()
		_, err := bm.internalBot.Send(tele.ChatID(userId), what, opts, markup)
		bm.internalBotMtx.Unlock()
		if err != nil {
			log.Println("ForceSendMessageWithUserIdMarkup warn fail send err: ", err)
			maxTry -= 1
			time.Sleep(15 * time.Second)
		} else {
			messageSended = true
			break
		}
	}
	if !messageSended {
		panic("message not sended is critical issue")
	}

}

func ForceSendContextMarkup(ctx tele.Context, what string, opts *tele.SendOptions, markup *tele.ReplyMarkup) {
	maxTry := 5
	messageSended := false
	for {
		if maxTry == 0 {
			break
		}
		err := ctx.Send(what, opts, markup)
		if err != nil {
			log.Println("ForceSendContextMarkup warn fail send err: ", err)
			maxTry -= 1
			time.Sleep(15 * time.Second)
		} else {
			messageSended = true
			break
		}
	}
	if !messageSended {
		panic("message not sended is critical issue")
	}
}

func (bm *BotManager) ForceSendAlbumWithUserId(userId int64, a tele.Album, opts *tele.SendOptions) {
	maxTry := 5
	messageSended := false
	for {
		if maxTry == 0 {
			break
		}
		bm.internalBotMtx.Lock()
		_, err := bm.internalBot.SendAlbum(tele.ChatID(userId), a, opts)
		bm.internalBotMtx.Unlock()
		if err != nil {
			log.Println("ForceSendMessageWithUserId warn fail send err: ", err)
			maxTry -= 1
			time.Sleep(15 * time.Second)
		} else {
			messageSended = true
			break
		}
	}
	if !messageSended {
		panic("message not sended is critical issue")
	}

}

func ForceSendAlbum(ctx tele.Context, a tele.Album, opts *tele.SendOptions) {
	maxTry := 5
	messageSended := false
	for {
		if maxTry == 0 {
			break
		}
		err := ctx.SendAlbum(a, opts)
		if err != nil {
			log.Println("ForceSendAlbum warn fail send err: ", err)
			maxTry -= 1
			time.Sleep(15 * time.Second)
		} else {
			messageSended = true
			break
		}
	}
	if !messageSended {
		panic("album message not sended is critical issue")
	}
}
