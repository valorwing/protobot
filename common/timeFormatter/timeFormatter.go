package timeFormatter

import (
	"fmt"
	"time"
)

// Месяцы для FormatRussian
var monthsRu = [...]string{
	"января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

func FormatRussian(t time.Time) string {
	return fmt.Sprintf("%d %s %d, %02d:%02d",
		t.Day(),
		monthsRu[t.Month()-1],
		t.Year(),
		t.Hour(),
		t.Minute(),
	)
}

// =====================
//   DURATION FORMATTER
// =====================

func plural(n int64, one, few, many string) string {
	n = n % 100
	if n >= 11 && n <= 14 {
		return many
	}
	switch n % 10 {
	case 1:
		return one
	case 2, 3, 4:
		return few
	default:
		return many
	}
}

func FormatRussianDuration(d time.Duration) string {
	if d < 0 {
		d = -d
	}

	seconds := int64(d.Seconds())
	if seconds == 0 {
		return "0 секунд"
	}

	days := seconds / 86400
	hours := (seconds % 86400) / 3600
	minutes := (seconds % 3600) / 60
	secs := seconds % 60

	result := ""

	if days > 0 {
		result += fmt.Sprintf("%d %s ", days,
			plural(days, "день", "дня", "дней"))
	}

	if hours > 0 {
		result += fmt.Sprintf("%d %s ", hours,
			plural(hours, "час", "часа", "часов"))
	}

	if minutes > 0 {
		result += fmt.Sprintf("%d %s ", minutes,
			plural(minutes, "минута", "минуты", "минут"))
	}

	if secs > 0 && days == 0 { // секунды добавляем, если нет дней
		result += fmt.Sprintf("%d %s", secs,
			plural(secs, "секунда", "секунды", "секунд"))
	}

	return result
}
