package config

type Config struct {
	configLoaded          bool
	SuperUserId           int64   `yaml:"super_user_id"`
	BotToken              string  `yaml:"bot_token"`
	OlxTickerPauseSeconds uint64  `yaml:"olx_ticker_pause_seconds"`
	InstanceFileLocation  string  `yaml:"instance_file_location"`
	UsersAllowedIds       []int64 `yaml:"users_allowed_ids"`
}

func (c Config) IsLoaded() bool {
	return c.configLoaded
}

func (c *Config) SetLoaded() {
	c.configLoaded = true
}
