package olxDataFetcher

import (
	"context"
	"fmt"
	"protobot/botManager"
	"protobot/common/models/botSendTask"
	"protobot/common/models/olxApiAdvFullResponse"
	"protobot/common/models/olxURLInfo"
	"protobot/common/safeQueue"
	"protobot/common/sliceFilter"
	"protobot/common/stringsStripper"
	"protobot/common/timeFormatter"
	"protobot/config/configHolder"
	"protobot/olx/advItemsOlxRequest"
	"protobot/usersManager"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	EXECUTOR_QUEUE_CAP = 1000
)

var (
	instance *OlxDataFetcher = nil
	once                     = &sync.Once{}
)

type OlxDataFetcherTask struct {
	UrlInfo                            olxURLInfo.OlxURLInfo
	UsersIdsSubscribedToURLInfoUpdates []int64
}

type OlxDataFetcher struct {
	context               context.Context
	cancelFunc            func()
	shutdownWG            sync.WaitGroup
	executorCount         int
	executorsQueuesHolder []*safeQueue.SafeQueue[OlxDataFetcherTask]
	executorSelector      int
}

func newOlxDataFetcher() *OlxDataFetcher {

	retVal := &OlxDataFetcher{
		shutdownWG: sync.WaitGroup{},
	}

	retVal.context, retVal.cancelFunc = context.WithCancel(context.Background())
	retVal.shutdownWG.Add(1)

	//executor count single writed after we can mark as thread safe
	retVal.executorCount = runtime.NumCPU()
	retVal.executorSelector = 0
	for i := 0; i < retVal.executorCount; i++ {

		queue := safeQueue.NewSafeQueue[OlxDataFetcherTask](EXECUTOR_QUEUE_CAP)
		retVal.shutdownWG.Add(1)

		go queueWorker(queue, &retVal.shutdownWG, retVal.context)
		retVal.executorsQueuesHolder = append(retVal.executorsQueuesHolder, queue)

	}

	go retVal.tickerLoop()

	return retVal
}

func interactReceiveUserRequestNewAdverts(adverts []olxApiAdvFullResponse.OlxAdvert, userId int64, urlInfo olxURLInfo.OlxURLInfo) {

	//Filter new
	//Check get last id
	var finalAdv []olxApiAdvFullResponse.OlxAdvert

	lastAdvId, err := usersManager.GetInstance().GetLastSendedId(urlInfo.OriginalURL, userId)
	if err != nil {
		//not found use timestamp filtering
		userLastActiveTimestamp, timestampErr := usersManager.GetInstance().GetUserLastServerSideSendedTime(userId)

		if timestampErr != nil {
			userLastActiveTimestamp = time.Now().Add(-1 * time.Hour)
		}

		finalAdv = sliceFilter.FilterInPlace(adverts, func(oa olxApiAdvFullResponse.OlxAdvert) bool {
			return oa.CreatedAtTime.After(userLastActiveTimestamp)
		})
	} else {

		finalAdv = sliceFilter.FilterInPlace(adverts, func(oa olxApiAdvFullResponse.OlxAdvert) bool {
			return oa.Id > lastAdvId
		})
	}

	if len(finalAdv) == 0 {
		//no new data
		return
	}

	//may be displayed index is 0 or not don't metter now (my `tooooomorrow problem`)
	displayedIndex := 0
	list := usersManager.GetInstance().ListLinksByUserId(userId)
	for i, v := range list {
		if v.OriginalURL == urlInfo.OriginalURL {
			displayedIndex = i + 1
			break
		}
	}

	//store last active timestamp and id
	usersManager.GetInstance().SetLastSendedId(urlInfo.OriginalURL, userId, finalAdv[0].Id, finalAdv[0].CreatedAtTime)

	//reverse sort for pretty view in telegram
	sort.Slice(finalAdv, func(i, j int) bool {
		return finalAdv[j].CreatedAtTime.After(finalAdv[i].CreatedAtTime)
	})

	//2 task per advert
	sendTasks := make(botSendTask.BotSendTaskItemGroup, 0, len(finalAdv)*2)
	//final build tasks and view
	for _, advert := range finalAdv {

		album := tele.Album{}
		for _, v := range advert.GetImagesURLS() {
			photo := &tele.Photo{
				File: tele.FromURL(v),
			}
			album = append(album, photo)
		}

		sendTasks = append(sendTasks,
			botSendTask.BotSendTaskItem{
				Action:       botSendTask.ActionSendAlbum,
				TargetUserId: userId,
				Album:        &album,
				Opts: &tele.SendOptions{
					DisableNotification: true,
				},
			},
		)

		message := fmt.Sprintf("📢 Ответ по запросу: %s (под номером %d в списке)\n\n", urlInfo.Title, displayedIndex)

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

		sendTasks = append(sendTasks,
			botSendTask.BotSendTaskItem{
				Action:       botSendTask.ActionSendMessageWithMarkup,
				TargetUserId: userId,
				Message:      &message,
				Opts: &tele.SendOptions{
					ParseMode: tele.ModeMarkdown,
				},
				Markup: markup,
			},
		)
	}
	botManager.GetInstance().EnqueueSendMessages(sendTasks)
}

func queueWorker(queue *safeQueue.SafeQueue[OlxDataFetcherTask], shutdownWG *sync.WaitGroup, ctx context.Context) {
	defer shutdownWG.Done()
	defer queue.Close()
	doAction := func(item OlxDataFetcherTask) {
		//BL LOGIC DO EXECUTE

		info, err := advItemsOlxRequest.GetNewest40Adv(&item.UrlInfo)
		if err != nil {
			//Uff bad notify superuser
			errMsg := fmt.Sprintf("🚨 🚨 🚨 Error: advItemsOlxRequest.GetNewest40Adv input %+v error %s", info, err)
			botManager.GetInstance().EnqueueSendMessages(
				[]botSendTask.BotSendTaskItem{
					{
						Action:       botSendTask.ActionSendMessage,
						TargetUserId: configHolder.GetInstance().GetConfig().SuperUserId,
						Message:      &errMsg,
						Opts: &tele.SendOptions{
							ParseMode: tele.ModeDefault,
						},
					},
				},
			)
			return
		}

		//REMOVE promoted

		advertsOrganic := make([]olxApiAdvFullResponse.OlxAdvert, 0, 40)
		for i := range info.Data.ClientCompatibleListings.Adverts {
			if !slices.Contains(info.Data.ClientCompatibleListings.Metadata.Promoted, i) {
				advertsOrganic = append(advertsOrganic, info.Data.ClientCompatibleListings.Adverts[i])
			}
		}

		//REMOVE unactive

		advertsOrganic = sliceFilter.FilterInPlace(advertsOrganic, func(oa olxApiAdvFullResponse.OlxAdvert) bool {
			return oa.Status == "active"
		})

		//SORT

		sort.Slice(advertsOrganic, func(i, j int) bool {
			return advertsOrganic[i].CreatedAtTime.After(advertsOrganic[j].CreatedAtTime)
		})

		for _, userId := range item.UsersIdsSubscribedToURLInfoUpdates {

			advertsCopy := make([]olxApiAdvFullResponse.OlxAdvert, len(advertsOrganic))
			copy(advertsCopy, advertsOrganic)
			interactReceiveUserRequestNewAdverts(advertsCopy, userId, item.UrlInfo)
		}

	}

	for {
		select {
		case <-ctx.Done():

			for {
				val, ok := queue.Dequeue()
				if !ok {
					return
				}
				doAction(val)
			}

		default:
			val, ok := queue.TryWaitDequeue(200 * time.Millisecond)
			if !ok {
				continue
			}
			doAction(val)
		}

	}
}

func (df *OlxDataFetcher) tickerLoop() {
	defer df.shutdownWG.Done()

	pause := time.Duration(configHolder.GetInstance().GetConfig().OlxTickerPauseSeconds) * time.Second
	ticker := time.NewTicker(pause)
	defer ticker.Stop()

	for {
		select {
		case <-df.context.Done():
			return

		case <-ticker.C:
			df.internalTick()
		}
	}

}

func (df *OlxDataFetcher) internalTick() {

	data := usersManager.GetInstance().GetAllUsersAllLinks()

	dataMap := map[string]OlxDataFetcherTask{}

	for _, userTuple := range data {
		for _, linkInfo := range userTuple.LinkInfo {
			taskItem, ok := dataMap[linkInfo.OriginalURL]
			if !ok {
				taskItem = OlxDataFetcherTask{
					UrlInfo:                            linkInfo,
					UsersIdsSubscribedToURLInfoUpdates: make([]int64, 0),
				}
			}
			taskItem.UsersIdsSubscribedToURLInfoUpdates = append(taskItem.UsersIdsSubscribedToURLInfoUpdates, userTuple.UserId)
			dataMap[linkInfo.OriginalURL] = taskItem
		}

	}

	//Now Grouped Do Execute

	for _, v := range dataMap {

		df.executorsQueuesHolder[df.executorSelector].Enqueue(v)
		df.executorSelector = (df.executorSelector + 1) % df.executorCount
	}
}

func GetInstance() *OlxDataFetcher {

	once.Do(func() {
		instance = newOlxDataFetcher()
	})

	return instance
}

// WARN ONLY FOR FINAL CLOSE ALL. SINGLE CALL AT APP LIFE
func (df *OlxDataFetcher) GracefulShutdown() {
	df.cancelFunc()
	df.shutdownWG.Wait()
}
