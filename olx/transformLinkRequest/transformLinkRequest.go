package transformLinkRequest

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"protobot/common/models/olxURLInfo"
	"protobot/common/utils/olxURLReferFixer"
	"protobot/common/utils/pathSplitter"
	"protobot/common/utils/urlDecoder"
	"strings"
	"time"

	"github.com/valyala/fasthttp"
	"golang.org/x/net/http2"
)

func TransformLinkRequest(originalLinkURL string) (*olxURLInfo.OlxURLInfo, error) {

	//first step remove url and language
	parsedOriginal, err := url.Parse(originalLinkURL)
	if err != nil {

		return nil, err
	}

	parsedOriginalComponents := pathSplitter.SplitPath(parsedOriginal.Path)
	if parsedOriginalComponents[0] != "uk" {
		return nil, errors.New("url parsed components error: /uk/ aka ukraine only")
	}
	//remove uk
	parsedOriginalComponents = parsedOriginalComponents[1:]
	//clean last empty
	for {
		if len(parsedOriginalComponents[len(parsedOriginalComponents)-1]) == 0 {
			parsedOriginalComponents = parsedOriginalComponents[:len(parsedOriginalComponents)-1]
		} else {
			break
		}
	}

	newLastPathComponent := strings.Join(parsedOriginalComponents, ",")
	host := "https://www.olx.ua/"
	newRequestURI := "api/v1/friendly-links/query-params/" + newLastPathComponent + "/"

	newRequestURI = host + newRequestURI

	paramsOriginal, err := urlDecoder.DecodeURLParams(parsedOriginal.RawQuery)
	if err != nil {
		return nil, err
	}

	paramsNew := make(map[string][]string)
	for k, v := range paramsOriginal {
		if k == "page" {
			//page ignored
		} else if k == "search[order]" {
			//now ignore hardcoded later
		} else {
			newVals := make([]string, 0, len(v))
			for _, vals := range v {
				newVals = append(newVals, vals)
			}
			paramsNew[k] = newVals
		}
	}
	//hardcode search order
	paramsNew["search[order]"] = []string{"created_at:desc"}

	finalRequestURL, err := url.Parse(newRequestURI)
	if err != nil {

		return nil, err
	}
	urlVals := url.Values{}

	for k, v := range paramsNew {
		for _, v1 := range v {
			urlVals.Add(k, v1)
		}
	}
	finalRequestURL.RawQuery = urlVals.Encode()

	http2Transport := &http2.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // Использовать для тестов, уберите в продакшн
		},
	}

	// Настраиваем fasthttp.Client для использования HTTP/2
	client := &fasthttp.Client{

		TLSConfig:                http2Transport.TLSClientConfig,
		MaxIdleConnDuration:      40 * time.Second, // Keep-alive для соединений // 40 30 + 10
		ReadTimeout:              15 * time.Second, // Таймаут чтения
		WriteTimeout:             15 * time.Second, // Таймаут записи
		DisablePathNormalizing:   true,             // Отключаем нормализацию пути
		NoDefaultUserAgentHeader: true,             // Убираем дефолтный User-Agent
	}

	// Создаем и настраиваем запрос
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)
	req.SetRequestURI(finalRequestURL.String()) // Укажите нужный URL
	req.Header.SetMethod("GET")
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:128.0) Gecko/20100101 Firefox/128.0") // Кастомный User-Agent
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "uk")
	req.Header.Set("Accept-Encoding", "deflate, br, zstd")
	referer, err := olxURLReferFixer.FixedOriginalURLReffer(originalLinkURL)
	if err != nil {
		return nil, fmt.Errorf("failed build refferer: %s", err)
	}
	req.Header.Set("Referer", referer)
	req.Header.Set("X-Platform-Type", "mobile-html5")
	req.Header.Set("X-Client", "DESKTOP")
	req.Header.Set("Version", "v1.19")
	req.Header.Set("DNT", "1")
	req.Header.Set("Sec-GPC", "1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Connection", "keep-alive") // Используем keep-alive
	req.Header.Set("Priority", "u=4")
	req.Header.Set("Pragma", "no-cache")
	req.Header.Set("Cache-Control", "no-cache")

	req.Header.Set("TE", "trailers")

	// Создаем ответ
	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	// Выполняем запрос
	if err := client.Do(req, resp); err != nil {
		return nil, err
	}

	if resp.StatusCode() != 200 {
		return nil, errors.New("response is not 200 respCode: " + fmt.Sprintf("%d", resp.StatusCode()))
	}

	retVal := &olxURLInfo.OlxURLInfo{
		OriginalURL:     originalLinkURL,
		FixedReferedURL: referer,
		Title:           "",
	}

	parsedResponse := map[string]interface{}{}
	err = json.Unmarshal(resp.Body(), &parsedResponse)
	if err != nil {
		return nil, errors.New("failed parse response err " + err.Error())
	}

	parsedResponseData, ok := parsedResponse["data"].(map[string]interface{})
	if !ok {
		return nil, errors.New("failed parse response 'data' not found")
	}

	searchRequestParams := map[string]any{}

	for k, v := range parsedResponseData {
		switch v := v.(type) {
		case bool:
			searchRequestParams[k] = v
		case string:
			searchRequestParams[k] = v
		case int:
			searchRequestParams[k] = v
		case uint:
			searchRequestParams[k] = v
		case float64:
			searchRequestParams[k] = v
		case []any:
			for i := range v {
				searchRequestParams[fmt.Sprintf("%s[%d]", k, i)] = v[i]
			}

		default:
			return nil, errors.New("failed parseResponseData unsupported type")
		}

	}
	retVal.QueryKV = searchRequestParams

	//title and loc detect
	metadata, ok := parsedResponse["metadata"].(map[string]any)
	if ok {

		seo, ok := metadata["seo"].(map[string]any)
		if ok {
			title, ok := seo["title"].(string)
			if ok {
				retVal.Title = title
			} else {
				retVal.Title = "Не удалось определить название"
			}
		} else {
			retVal.Title = "Не удалось определить название"
		}

		cityDataTitle := ""

		names, ok := metadata["names"].(map[string]any)
		if ok {
			location, ok := names["location"].(map[string]any)
			if ok {
				city, ok := location["city"].(map[string]any)
				if ok {
					cityName, ok := city["name"].(string)
					if ok {
						cityDataTitle = cityDataTitle + cityName
					}
				}
				municipality, ok := location["municipality"].(map[string]any)
				if ok {
					municipalityName, ok := municipality["name"].(string)
					if ok {
						if len(cityDataTitle) != 0 {
							cityDataTitle = cityDataTitle + "/"
						}
						cityDataTitle = cityDataTitle + municipalityName
						if !strings.Contains(strings.ToLower(cityDataTitle), "регіон") {
							cityDataTitle = cityDataTitle + " регіон"
						}
					}
				}
				region, ok := location["region"].(map[string]any)
				if ok {
					regionName, ok := region["name"].(string)
					if ok {
						if len(cityDataTitle) != 0 {
							cityDataTitle = cityDataTitle + "/"
							cityDataTitle = cityDataTitle + regionName
						}
						if !strings.Contains(strings.ToLower(cityDataTitle), "область") {
							cityDataTitle = cityDataTitle + " область"
						}
					}
				}

			}
		}
		retVal.Location = cityDataTitle
		if retVal.Location == "" {
			retVal.Location = "Вся Украина"
		}
	} else {
		retVal.Title = "Не удалось определить название"
	}

	return retVal, nil
}
