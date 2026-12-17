package store

import (
	"regexp"
	"strconv"
)

// shareNamedSequences lists the issue numbers some text names by identifier
// (KEY-123), the same way upstream's share pages resolve linked issues. The
// boundaries are checked by hand because Go's regexp has no lookarounds.
func shareNamedSequences(key string, texts []string) []int {
	if key == "" {
		return nil
	}
	re := regexp.MustCompile(regexp.QuoteMeta(key) + `-([1-9][0-9]{0,8})`)
	seen := map[int]bool{}
	var out []int
	for _, text := range texts {
		for _, loc := range re.FindAllStringSubmatchIndex(text, -1) {
			start, end := loc[0], loc[1]
			if start > 0 && shareWordByte(text[start-1]) {
				continue
			}
			if end < len(text) && shareWordByte(text[end]) {
				continue
			}
			n, err := strconv.Atoi(text[loc[2]:loc[3]])
			if err != nil || seen[n] {
				continue
			}
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func shareWordByte(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z'
}
