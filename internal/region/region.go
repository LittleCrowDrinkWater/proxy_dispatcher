// Package region 从节点名称认出它所在的国家或地区。
package region

import (
	_ "embed"
	"strings"
	"sync"
	"unicode/utf8"
)

// 每行是代码和它的各种写法，两个字母的缩写只收常见的，其余的容易和普通单词混淆
//
//go:embed names.tsv
var table string

var (
	spellings = sync.OnceValue(func() []spelling { return parse(table) })
	known     sync.Map
)

// Of 返回两个字母的国家或地区代码，认不出时返回空。名称里常常还有中转地区，写在最前面的才是出口所在地。
func Of(name string) string {
	if code, isKnown := known.Load(name); isKnown {
		return code.(string)
	}
	code := find(name)
	known.Store(name, code)
	return code
}

func find(name string) string {
	lowered := strings.ToLower(name)
	code, first, length := "", len(name)+1, 0
	for _, candidate := range spellings() {
		searched := name
		if candidate.ignoresCase {
			searched = lowered
		}
		index := candidate.search(searched)
		if index < 0 || index > first || index == first && len(candidate.text) <= length {
			continue
		}
		code, first, length = candidate.code, index, len(candidate.text)
	}
	return code
}

func parse(table string) []spelling {
	var parsed []spelling
	for line := range strings.Lines(table) {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		for _, name := range append(fields[1:], flagOf(fields[0])) {
			candidate := spelling{code: fields[0], text: name, isLatin: isLatin(name), ignoresCase: utf8.RuneCountInString(name) > 3}
			if candidate.ignoresCase {
				candidate.text = strings.ToLower(name)
			}
			parsed = append(parsed, candidate)
		}
	}
	return parsed
}

// flagOf 国旗表情由两个区域指示符组成，正好对应两个字母的代码。
func flagOf(code string) string {
	var flag strings.Builder
	for _, letter := range code {
		flag.WriteRune(letter - 'A' + '\U0001F1E6')
	}
	return flag.String()
}

func isLatin(text string) bool {
	return !strings.ContainsFunc(text, func(letter rune) bool { return letter < ' ' || letter > '~' })
}
