package pathSplitter

import "strings"

func SplitPath(path string) []string {
	components := strings.Split(strings.TrimPrefix(path, "/"), "/")
	return components
}
