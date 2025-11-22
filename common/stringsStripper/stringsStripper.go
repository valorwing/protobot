package stringsStripper

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

func StripHTML(htmlStr string) string {
	doc, err := html.Parse(strings.NewReader(htmlStr))
	if err != nil {
		return htmlStr
	}
	var b strings.Builder
	var f func(*html.Node)
	f = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}
	f(doc)
	return CleanAllSpecial(TrimOuterSpacesLines(strings.TrimSpace(b.String())))
}

func CleanAllSpecial(s string) string {
	result := make([]rune, 0, len(s))

	allowed := func(r rune) bool {
		// Оставляем буквы (все Unicode)
		if unicode.IsLetter(r) {
			return true
		}
		// Оставляем цифры
		if unicode.IsDigit(r) {
			return true
		}
		// Пробелы
		if unicode.IsSpace(r) {
			return true
		}
		// Знаки препинания
		switch r {
		case '.', ',', '!', '?', ';', ':', '-', '—', '(', ')', '[', ']', '{', '}', '\'', '"':
			return true
		}

		return false
	}

	for _, r := range s {
		if allowed(r) {
			result = append(result, r)
		}
	}

	return string(result)
}

func TrimOuterSpacesLines(s string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = TrimOuterSpaces(lines[i])
	}
	return strings.Join(lines, "\n")
}

func TrimOuterSpaces(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		// Убираем только пробелы и табы
		return r == ' ' || r == '\t'
	})
}
