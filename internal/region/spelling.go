package region

import "strings"

// spelling 是一个国家或地区的一种写法。
type spelling struct {
	code string
	text string
	// isLatin 要求前后都不是字母，否则 AUS 里的 US 会被当成美国
	isLatin     bool
	ignoresCase bool
}

func (spelling spelling) search(name string) int {
	for start := 0; ; {
		index := strings.Index(name[start:], spelling.text)
		if index < 0 {
			return -1
		}
		index += start
		end := index + len(spelling.text)
		isInsideWord := index > 0 && isLetter(name[index-1]) || end < len(name) && isLetter(name[end])
		if !spelling.isLatin || !isInsideWord {
			return index
		}
		start = index + 1
	}
}

func isLetter(character byte) bool {
	return character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z'
}
