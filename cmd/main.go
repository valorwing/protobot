package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"protobot/botManager"
	"protobot/common/idWaiter"
	"protobot/config/configHolder"
	"protobot/olxDataFetcher"
	"protobot/usersManager"
	"protobot/versionHolder"
	"syscall"
)

//фото

//ответ на фото
//Название лота
//Цена
//ссылка запроса
//Схопывающееся описание

//-кнопка получить локацию--кнопка открыть на olx--

func main() {

	help := flag.Bool("help", false, "Показать справку")
	configPath := flag.String("config", "", "Путь к файлу конфигурации")
	showVersion := flag.Bool("version", false, "Показать версию программы")
	idWaiter.Get()
	flag.Parse()
	if *help {
		flag.Usage()
		os.Exit(0)
	}

	if *showVersion {
		log.Println("Версия: ", versionHolder.APP_VERSION)
		os.Exit(0)
	}

	finalCfgPath := "/etc/protobot/config.yaml"
	if *configPath != "" {
		finalCfgPath = *configPath

	}
	log.Println("Используется конфигурационный файл:", finalCfgPath)

	err := configHolder.GetInstance().LoadConfig(finalCfgPath)

	if err != nil {
		log.Println("Config loading error: ", err)
		return
	} else {
		log.Println("Config loading success...")
	}

	// Канал, куда будут прилетать сигналы от ОС
	sigChan := make(chan os.Signal, 1)

	// Подписываемся на SIGTERM и SIGINT
	signal.Notify(sigChan, syscall.SIGTERM, syscall.SIGINT)

	log.Println("Hello Protobot v2")

	// Async workers

	err = usersManager.GetInstance().LoadInstanceFromDisk()

	if err != nil {
		log.Println("Critical error usersManager.LoadInstanceFromDisk() err: ", err, "Exit From App")
		return
	} else {
		log.Println("User manager load instance...OK")
	}
	usersManager.GetInstance().CleanUpUsers()

	err = botManager.GetInstance().Setup()

	if err != nil {
		log.Println("Critical error botManager..Setup() err: ", err, "Exit From App")
		return
	} else {
		log.Println("Bot manager load instance...OK")
	}

	//last pre init fetcher auto start (last started first disabled)
	_ = olxDataFetcher.GetInstance()

	// Блокируемся здесь пока не прилетит сигнал
	sig := <-sigChan

	log.Printf("SYSTEMD.Received signal: %s\n", sig)

	// Здесь вызываешь Shutdown() у менеджеров, закрываешь ресурсы, делай flush
	log.Println("Graceful shutdown...")
	olxDataFetcher.GetInstance().GracefulShutdown()

	err = usersManager.GetInstance().Shutdown()
	if err != nil {
		log.Println("UsersManager Graceful shutdown error: ", err)
	} else {
		log.Println("UsersManager Graceful shutdown...OK")
	}
	botManager.GetInstance().Stop()
	log.Println("Bot Manager Graceful shutdown...OK")
	// ... завершение

}
