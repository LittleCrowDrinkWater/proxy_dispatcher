// Package updater 从 GitHub 的发布页面更新本程序。
//
// 正在运行的程序下载并检查新版本，然后交给一个单独的进程：它等本程序退出后替换文件，
// 再启动新版本，启动不了时换回原来的。
package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"proxy_dispatcher/internal/status"
)

const latestTimeout = 20 * time.Second

// 版本号会成为网址和文件名的一部分，所以只接受这一种写法
var versionPattern = regexp.MustCompile(`^v\d{1,6}\.\d{1,6}\.\d{1,6}$`)

// Origin 是发布新版本的仓库。
type Origin struct {
	Address string
}

// GitHub 是本程序的仓库。
var GitHub = Origin{Address: "https://github.com/LittleCrowDrinkWater/proxy_dispatcher"}

// Latest 返回最新的版本号，还没有公开发布过时返回 status.UpdateProblemNoRelease。
//
// 看网页跳转到哪里，不用 GitHub 的接口：接口按 IP 限制次数，节点的地址有很多人共用，经常已经用完。
func (origin Origin) Latest(ctx context.Context, clients []*http.Client) (string, error) {
	var version string
	err := tryEach(clients, func(client *http.Client) error {
		ctx, cancel := context.WithTimeout(ctx, latestTimeout)
		defer cancel()
		response, err := get(ctx, client, origin.Address+"/releases/latest")
		if err != nil {
			return err
		}
		defer response.Body.Close()
		address := response.Request.URL.Path
		if strings.HasSuffix(address, "/releases") {
			return status.UpdateProblemNoRelease
		}
		if version = path.Base(address); !versionPattern.MatchString(version) {
			return fmt.Errorf("%w: unexpected address %s", status.UpdateProblemUnreachable, address)
		}
		return nil
	})
	return version, err
}

// PageOf 返回说明这个版本的网页。
func (origin Origin) PageOf(version string) string {
	return origin.Address + "/releases/tag/" + version
}

func (origin Origin) packageOf(version string) string {
	return fmt.Sprintf("%s/releases/download/%s/proxy_dispatcher_%s_windows_amd64.zip", origin.Address, version, version)
}

// tryEach 依次使用每个客户端，直到有一个能连上。已经得到明确的答复时不再换。
func tryEach(clients []*http.Client, attempt func(client *http.Client) error) error {
	err := error(status.UpdateProblemUnreachable)
	for _, client := range clients {
		if err = attempt(client); err == nil || !errors.Is(err, status.UpdateProblemUnreachable) {
			return err
		}
	}
	return err
}

func get(ctx context.Context, client *http.Client, address string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", status.UpdateProblemUnreachable, err)
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("%w: %s answered %s", status.UpdateProblemUnreachable, request.URL.Host, response.Status)
	}
	return response, nil
}

func readLimited(response *http.Response, limit int64) ([]byte, error) {
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, limit))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", status.UpdateProblemUnreachable, err)
	}
	return content, nil
}
