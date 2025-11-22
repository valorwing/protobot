package sliceFilter

func FilterInPlace[T any](input []T, keep func(T) bool) []T {
	filtered := input[:0]
	for _, v := range input {
		if keep(v) {
			filtered = append(filtered, v)
		}
	}
	return filtered
}
