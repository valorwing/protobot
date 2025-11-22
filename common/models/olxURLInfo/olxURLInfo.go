package olxURLInfo

import "strings"

type OlxURLInfo struct {
	OriginalURL     string         `json:"original_url"`
	FixedReferedURL string         `json:"fixed_refered_url"`
	Title           string         `json:"title"`
	Location        string         `json:"location"`
	QueryKV         map[string]any `json:"query_kv"`
}

func (u *OlxURLInfo) URL() string {
	retVal := strings.Clone(u.OriginalURL)
	return retVal
}
