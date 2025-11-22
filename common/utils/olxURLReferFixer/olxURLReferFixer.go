package olxURLReferFixer

import (
	"net/url"
	"protobot/common/utils/urlDecoder"
)

func FixedOriginalURLReffer(originalLinkURL string) (string, error) {
	parsedOriginal, err := url.Parse(originalLinkURL)
	if err != nil {
		return "", err
	}
	paramsOriginal, err := urlDecoder.DecodeURLParams(parsedOriginal.RawQuery)
	if err != nil {
		return "", err
	}
	newParams := map[string][]string{}
	for k, v := range paramsOriginal {
		if k == "page" {
			//page ignored
		} else if k == "search[order]" {
			//search order hardcoded later
		} else {
			newVals := make([]string, 0, len(v))
			for _, vals := range v {
				newVals = append(newVals, vals)
			}
			newParams[k] = newVals
		}
	}
	newParams["search[order]"] = []string{"created_at:desc"}

	urlVals := url.Values{}

	for k, v := range newParams {
		for _, v1 := range v {
			urlVals.Add(k, v1)
		}
	}
	parsedOriginal.RawQuery = urlVals.Encode()
	return parsedOriginal.String(), nil
}
