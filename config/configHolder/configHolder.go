package configHolder

import (
	"io"
	"protobot/config"

	"os"
	"sync"

	"gopkg.in/yaml.v3"
)

var (
	once     = sync.Once{}
	instance *Holder
)

type Holder struct {
	config    *config.Config
	configMtx *sync.RWMutex
}

func newHolder() *Holder {
	return &Holder{
		config:    nil,
		configMtx: &sync.RWMutex{},
	}
}

func (h *Holder) LoadConfig(configPath string) error {
	file, err := os.Open(configPath)
	if err != nil {
		return err
	}
	defer file.Close()
	fileData, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	h.configMtx.Lock()
	newConfig := &config.Config{}
	err = yaml.Unmarshal(fileData, newConfig)
	if err == nil {
		h.config = newConfig
		h.config.SetLoaded()
	}
	h.configMtx.Unlock()

	return err
}

func (h *Holder) GetConfig() config.Config {
	retVal := config.Config{}
	h.configMtx.Lock()
	if h.config != nil {
		retVal = *h.config
	}
	h.configMtx.Unlock()
	return retVal
}

func GetInstance() *Holder {
	once.Do(func() {
		instance = newHolder()
	})
	return instance
}
