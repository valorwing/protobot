package usersManager

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"protobot/common/debounce"
	"protobot/common/models/olxURLInfo"
	"protobot/common/models/protobotUser"
	"protobot/common/sliceFilter"
	"protobot/config/configHolder"
	"protobot/olx/transformLinkRequest"
	"slices"
	"sync"
	"time"
)

var (
	instance *UsersManager = nil
	once                   = &sync.Once{}
)

type UserIdLinkTuple struct {
	UserId   int64
	LinkInfo []olxURLInfo.OlxURLInfo
}

type UsersManager struct {
	users                map[int64]protobotUser.ProtobotUser
	usersMtx             sync.RWMutex
	ctx                  context.Context
	cancelFunc           func()
	saveInstanceChan     chan []byte
	ctxFinishedWaitGroup sync.WaitGroup
}

func newUsersManager() *UsersManager {
	var retVal = &UsersManager{
		users:                map[int64]protobotUser.ProtobotUser{},
		usersMtx:             sync.RWMutex{},
		saveInstanceChan:     make(chan []byte, 1000),
		ctxFinishedWaitGroup: sync.WaitGroup{},
	}
	retVal.ctxFinishedWaitGroup.Add(1)
	retVal.ctx, retVal.cancelFunc = context.WithCancel(context.Background())

	go backgroundSaveStateWorker(retVal.ctx, &retVal.ctxFinishedWaitGroup, retVal.saveInstanceChan)
	return retVal
}

func GetInstance() *UsersManager {
	once.Do(func() {
		instance = newUsersManager()
	})
	return instance
}

func (u *UsersManager) AddLink(link string, userId int64) error {
	defer u.saveStateAsync()
	u.usersMtx.Lock()
	defer u.usersMtx.Unlock()
	user, ok := u.users[userId]

	if !ok {
		user = protobotUser.ProtobotUser{
			Id:                       userId,
			URLs:                     make([]olxURLInfo.OlxURLInfo, 0),
			LastServerSideSendedTime: time.Now().Add(-1 * time.Hour),
			LastSendedMap:            map[string]uint64{},
		}
		u.users[userId] = user
	}
	linkExist := slices.ContainsFunc(user.URLs, func(i olxURLInfo.OlxURLInfo) bool {
		return i.OriginalURL == link
	})

	if linkExist {
		return fmt.Errorf("non fatal: link exist")
	} else {

		addedInfo, err := transformLinkRequest.TransformLinkRequest(link)
		if err != nil {
			return fmt.Errorf("fatal ui: bad link. err: %s", err)
		} else {
			user.URLs = append(user.URLs, *addedInfo)
		}
	}
	u.users[userId] = user
	return nil
}

func (u *UsersManager) CleanUpUsers() {

	defer u.saveStateAsync()
	u.usersMtx.Lock()
	defer u.usersMtx.Unlock()

	newUsers := map[int64]protobotUser.ProtobotUser{}

	for k, v := range u.users {
		if slices.Contains(configHolder.GetInstance().GetConfig().UsersAllowedIds, k) {
			newUsers[k] = v
		}
	}
	u.users = newUsers
}

func (u *UsersManager) RemoveLink(link string, userId int64) error {
	defer u.saveStateAsync()
	u.usersMtx.Lock()
	defer u.usersMtx.Unlock()
	user, ok := u.users[userId]
	if !ok {
		user = protobotUser.ProtobotUser{
			Id:                       userId,
			URLs:                     make([]olxURLInfo.OlxURLInfo, 0),
			LastServerSideSendedTime: time.Now().Add(-1 * time.Hour),
			LastSendedMap:            map[string]uint64{},
		}
	}
	linkExist := slices.ContainsFunc(user.URLs, func(i olxURLInfo.OlxURLInfo) bool {
		return i.OriginalURL == link
	})
	if !linkExist {
		return fmt.Errorf("non fatal: removed link not exist")
	}
	delete(user.LastSendedMap, link)
	user.URLs = sliceFilter.FilterInPlace(user.URLs, func(ou olxURLInfo.OlxURLInfo) bool {
		return ou.OriginalURL != link
	})
	u.users[userId] = user
	return nil
}

func (u *UsersManager) RemoveLinkByPosition(position int, userId int64) error {
	defer u.saveStateAsync()
	u.usersMtx.Lock()
	defer u.usersMtx.Unlock()
	user, ok := u.users[userId]
	if !ok {
		user = protobotUser.ProtobotUser{
			Id:                       userId,
			URLs:                     make([]olxURLInfo.OlxURLInfo, 0),
			LastServerSideSendedTime: time.Now().Add(-1 * time.Hour),
			LastSendedMap:            map[string]uint64{},
		}
	}
	linkExist := position >= 0 && position < len(user.URLs)
	if !linkExist {
		return fmt.Errorf("non fatal: removed link invalid index")
	}
	link := user.URLs[position].OriginalURL
	delete(user.LastSendedMap, link)
	user.URLs = sliceFilter.FilterInPlace(user.URLs, func(ou olxURLInfo.OlxURLInfo) bool {
		return ou.OriginalURL != link
	})
	u.users[userId] = user
	return nil
}

func (u *UsersManager) ListLinksByUserId(userId int64) []olxURLInfo.OlxURLInfo {

	u.usersMtx.RLock()
	defer u.usersMtx.RUnlock()
	user, ok := u.users[userId]
	if !ok {
		return nil
	}
	var retVal = make([]olxURLInfo.OlxURLInfo, len(user.URLs))
	copy(retVal, user.URLs)
	return retVal
}

func (u *UsersManager) GetAllUsersAllLinks() []UserIdLinkTuple {
	u.usersMtx.RLock()
	defer u.usersMtx.RUnlock()
	var retVal = make([]UserIdLinkTuple, 0, 40)
	for k, v := range u.users {
		linkInfo := make([]olxURLInfo.OlxURLInfo, len(v.URLs))
		copy(linkInfo, v.URLs)
		retVal = append(retVal, UserIdLinkTuple{
			UserId:   k,
			LinkInfo: linkInfo,
		})
	}
	return retVal
}

func (u *UsersManager) GetLastSendedId(link string, userId int64) (uint64, error) {

	u.usersMtx.RLock()
	defer u.usersMtx.RUnlock()
	user, ok := u.users[userId]
	if !ok {
		return 0, fmt.Errorf("not fatal: user not found")
	}
	retVal, ok := user.LastSendedMap[link]
	if !ok {
		return 0, fmt.Errorf("not fatal: link no stored in last sended map")
	}
	return retVal, nil
}

func (u *UsersManager) SetLastSendedId(link string, userId int64, messageId uint64, timestamp time.Time) error {
	defer u.saveStateAsync()
	u.usersMtx.Lock()
	defer u.usersMtx.Unlock()
	user, ok := u.users[userId]
	if !ok {
		return fmt.Errorf("not fatal: user not found")
	}
	user.LastSendedMap[link] = messageId
	user.LastServerSideSendedTime = timestamp
	u.users[userId] = user

	return nil
}

func (u *UsersManager) GetUserLastServerSideSendedTime(userId int64) (time.Time, error) {
	u.usersMtx.RLock()
	defer u.usersMtx.RUnlock()
	user, ok := u.users[userId]
	if !ok {
		return time.Time{}, fmt.Errorf("not fatal: user not found")
	}
	retVal := user.LastServerSideSendedTime
	return retVal, nil
}

func (u *UsersManager) LoadInstanceFromDisk() error {

	data, err := os.ReadFile(configHolder.GetInstance().GetConfig().InstanceFileLocation)
	if err != nil {
		return fmt.Errorf("LoadInstanceFromDisk() file read err: %s", err.Error())
	}

	var tUsers map[int64]protobotUser.ProtobotUser
	err = json.Unmarshal(data, &tUsers)
	if err == nil {
		u.usersMtx.Lock()
		u.users = tUsers
		u.usersMtx.Unlock()
		return nil
	} else {
		return fmt.Errorf("LoadInstanceFromDisk() unmarshal instance failed. maybe file is corrupt? err: %s", err.Error())
	}
}

func (u *UsersManager) saveStateAsync() error {
	u.usersMtx.RLock()
	defer u.usersMtx.RUnlock()
	b, err := json.MarshalIndent(u.users, "", "	")
	if err != nil {
		return err
	}
	select {
	case <-u.ctx.Done():
		return fmt.Errorf("manager can't enqueue save. shutdown process active")
	case u.saveInstanceChan <- b:
		return nil
	default:
		return fmt.Errorf("save queue is full")
	}
}

func (u *UsersManager) Shutdown() error {
	if err := u.saveStateAsync(); err != nil {
		log.Println("User manager. fail save state at Shutdown. Reseve logic. Err:", err)
		u.usersMtx.RLock()
		b, mErr := json.MarshalIndent(u.users, "", " ")
		u.usersMtx.RUnlock()
		if mErr == nil {
			f, err := os.Create(configHolder.GetInstance().GetConfig().InstanceFileLocation)
			if err != nil {
				return err
			}
			defer f.Close()
			n, err := f.Write(b)
			if err != nil {
				return err
			}
			if n != len(b) {
				return fmt.Errorf("partial write")
			}

			log.Println("User manager. Success save state at Shutdown. Reserve logic.")
		}
	} else {
		log.Println("User manager. Success save state at Shutdown. Normal logic.")
	}

	u.cancelFunc()

	u.ctxFinishedWaitGroup.Wait()
	close(u.saveInstanceChan)
	return nil
}
func backgroundSaveStateWorker(ctx context.Context, wg *sync.WaitGroup, queue chan []byte) {
	defer wg.Done()

	save := func(data []byte) error {
		f, err := os.Create(configHolder.GetInstance().GetConfig().InstanceFileLocation)
		if err != nil {
			return err
		}
		defer f.Close()

		n, err := f.Write(data)
		if err != nil {
			return err
		}
		if n != len(data) {
			return fmt.Errorf("partial write")
		}

		log.Println("User manager. Success save state")
		return nil
	}

	debounced, flush := debounce.NewWithFlushFunction(5 * time.Second)

	var latest []byte
	mu := sync.Mutex{}

	for {
		select {
		case <-ctx.Done():
			flush()
			GetInstance().usersMtx.Lock()
			b, err := json.MarshalIndent(GetInstance().users, "", "	")
			GetInstance().usersMtx.Unlock()
			if err != nil {
				log.Println("Ctx done error marshal state err:", err)
				return
			}
			err = save(b)
			if err != nil {
				log.Println("Ctx done error save err:", err)
				return
			}
			log.Println("Ctx done success save")
			return

		case task, ok := <-queue:
			if !ok {
				flush()
				return
			}

			mu.Lock()
			latest = task
			mu.Unlock()

			debounced(func() {
				mu.Lock()
				snapshot := latest
				mu.Unlock()

				if snapshot != nil {
					err := save(snapshot)
					if err != nil {
						log.Println("Save instance error:", err)
					}
				}
			})
		}
	}
}
