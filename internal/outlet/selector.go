package outlet

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Selector 从登记的出口中选出一组候选，写法为「来源」或「来源:正则」。
type Selector struct {
	Source  string
	Pattern *regexp.Regexp
	// Filter 不为空时代替 Pattern，来自用户在页面上的设置
	Filter func(candidate Outlet) bool
}

func ParseSelector(text string) (Selector, error) {
	source, expression, hasPattern := strings.Cut(text, ":")
	if source == "" {
		return Selector{}, errors.New("outlet selector has no source name")
	}
	if !hasPattern {
		return Selector{Source: source}, nil
	}
	if expression == "" {
		return Selector{}, fmt.Errorf("outlet selector %q has an empty pattern", text)
	}
	pattern, err := regexp.Compile(expression)
	if err != nil {
		return Selector{}, fmt.Errorf("outlet selector %q: %w", text, err)
	}
	return Selector{Source: source, Pattern: pattern}, nil
}

func (selector Selector) Matches(candidate Outlet) bool {
	if candidate.Source != selector.Source {
		return false
	}
	if selector.Filter != nil {
		return selector.Filter(candidate)
	}
	if selector.Pattern == nil {
		return true
	}
	// 只匹配节点自己的名称，否则来源名称里的字母会被正则误中
	return selector.Pattern.MatchString(candidate.Label())
}
