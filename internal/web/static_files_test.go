package web

import (
	"io/fs"
	"path"
	"regexp"
	"testing"
)

var (
	pageReference   = regexp.MustCompile(`(?:src|href)="([^"#]+)"`)
	moduleReference = regexp.MustCompile(`from "([^"]+)"`)
)

// 引用了不存在的模块时，浏览器只会显示空白页面，编译时发现不了。
func TestPageLoadsExactlyTheFilesThatExist(test *testing.T) {
	loaded := map[string]bool{}
	pending := []string{"static/index.html"}
	for len(pending) > 0 {
		current := pending[0]
		pending = pending[1:]
		if loaded[current] {
			continue
		}
		content, err := staticFiles.ReadFile(current)
		if err != nil {
			test.Errorf("the page refers to a missing file: %v", err)
			continue
		}
		loaded[current] = true
		pattern := moduleReference
		if path.Ext(current) == ".html" {
			pattern = pageReference
		}
		for _, match := range pattern.FindAllStringSubmatch(string(content), -1) {
			pending = append(pending, path.Join(path.Dir(current), match[1]))
		}
	}
	err := fs.WalkDir(staticFiles, "static", func(name string, entry fs.DirEntry, err error) error {
		extension := path.Ext(name)
		if err == nil && !entry.IsDir() && extension != ".txt" && extension != ".md" && !loaded[name] {
			test.Errorf("%s is never loaded", name)
		}
		return err
	})
	if err != nil {
		test.Fatal(err)
	}
}
