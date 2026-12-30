package scope

import (
	"slices"

	"proxy_dispatcher/internal/outlet"
)

// Selection 是一个服务的候选。Manual 选中的只能由用户手动选定，即使 Automatic 也选中了它。
type Selection struct {
	Automatic []outlet.Selector
	Manual    []outlet.Selector
}

func (selection Selection) UseOf(candidate outlet.Outlet) Use {
	matches := func(selector outlet.Selector) bool { return selector.Matches(candidate) }
	switch {
	case slices.ContainsFunc(selection.Manual, matches):
		return UseManual
	case slices.ContainsFunc(selection.Automatic, matches):
		return UseAutomatic
	default:
		return UseNever
	}
}

func (selection Selection) of(source string) Selection {
	isOther := func(selector outlet.Selector) bool { return selector.Source != source }
	return Selection{Automatic: slices.DeleteFunc(slices.Clone(selection.Automatic), isOther), Manual: slices.DeleteFunc(slices.Clone(selection.Manual), isOther)}
}

// arrange 按服务自己的先后排列来源，它没有提到的排在最后。
func (selection Selection) arrange(sources []string) []string {
	var arranged []string
	for _, selector := range selection.Automatic {
		if slices.Contains(sources, selector.Source) && !slices.Contains(arranged, selector.Source) {
			arranged = append(arranged, selector.Source)
		}
	}
	for _, name := range sources {
		if !slices.Contains(arranged, name) {
			arranged = append(arranged, name)
		}
	}
	return arranged
}

// usual 是对一个来源里以后新增的节点的用法。只选了一部分节点时，新增的不算在内。
func (selection Selection) usual(source string) Use {
	takesAll := func(selector outlet.Selector) bool {
		return selector.Source == source && selector.Pattern == nil && selector.Filter == nil
	}
	switch {
	case slices.ContainsFunc(selection.Manual, takesAll):
		return UseManual
	case slices.ContainsFunc(selection.Automatic, takesAll):
		return UseAutomatic
	default:
		return UseNever
	}
}

func (selection Selection) mostCommon(outlets []outlet.Outlet) Use {
	counts := make(map[Use]int)
	for _, candidate := range outlets {
		counts[selection.UseOf(candidate)]++
	}
	best := UseNever
	for _, use := range []Use{UseManual, UseAutomatic} {
		if counts[use] > counts[best] {
			best = use
		}
	}
	return best
}

func (selection Selection) directUse() DirectUse {
	isDirect := func(selector outlet.Selector) bool { return selector.Source == outlet.DirectName }
	index := slices.IndexFunc(selection.Automatic, isDirect)
	switch {
	case slices.ContainsFunc(selection.Manual, isDirect):
		return DirectManual
	case index < 0:
		return DirectNever
	case index == 0:
		return DirectFirst
	default:
		return DirectLast
	}
}
