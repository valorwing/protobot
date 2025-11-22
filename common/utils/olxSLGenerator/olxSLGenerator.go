package olxSlGenerator

import (
	"math/rand"
	"sync"
)

const (
	template string = "19*********x4**e****"
	alphabet string = "a9434c4d19b145425f118fb2886aa"
)

var (
	runeAlphabet     []rune = nil
	runeAlphabetOnce        = sync.Once{}
)

func GetSL() string {

	var retVal = make([]rune, 0, 21)

	for _, v := range template {
		if v == '*' {
			retVal = append(retVal, randRune())
		} else {
			retVal = append(retVal, v)
		}
	}
	return string(retVal)
}

func randRune() rune {
	runeAlphabetOnce.Do(func() {
		runeAlphabet = []rune(alphabet)
	})
	return runeAlphabet[rand.Intn(29)]
}
