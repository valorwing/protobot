package urlDecoder

import "net/url"

func DecodeURLParams(queryString string) (map[string][]string, error) {
	// Парсим query часть из строки URL
	params := make(map[string][]string)

	// Разбираем query параметры
	values, err := url.ParseQuery(queryString)
	if err != nil {
		return nil, err
	}

	// Декодируем параметры из %xx формат в нормальный
	for key, value := range values {
		decodedKey, err := url.QueryUnescape(key)
		if err != nil {
			return nil, err
		}

		decodedValues := make([]string, 0, len(value))
		for _, subValue := range value {
			decodedValue, err := url.QueryUnescape(subValue)
			if err != nil {
				return nil, err
			}
			decodedValues = append(decodedValues, decodedValue)
		}

		params[decodedKey] = decodedValues

	}

	return params, nil
}
