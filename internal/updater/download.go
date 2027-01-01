package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"proxy_dispatcher/internal/status"
)

const (
	checksumLimit = 1 << 10
	packageLimit  = 200 << 20
	// 节点慢的时候整个下载可能要十几分钟，所以只限制多久没有收到内容
	stallTimeout = 45 * time.Second
)

// download 把 version 的下载包存到 path，并核对一起发布的校验值。report 在收到内容时调用，total 未知时为 -1。
func (origin Origin) download(ctx context.Context, clients []*http.Client, version, path string, report func(received, total int64)) error {
	return tryEach(clients, func(client *http.Client) error {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		stalled := time.AfterFunc(stallTimeout, cancel)
		defer stalled.Stop()
		answer, err := get(ctx, client, origin.packageOf(version)+".sha256")
		if err != nil {
			return err
		}
		checksum, err := readLimited(answer, checksumLimit)
		if err != nil {
			return err
		}
		response, err := get(ctx, client, origin.packageOf(version))
		if err != nil {
			return err
		}
		defer response.Body.Close()
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return fmt.Errorf("%w: %w", status.UpdateProblemFolder, err)
		}
		digest := sha256.New()
		received := int64(0)
		progress := writerFunc(func(content []byte) (int, error) {
			stalled.Reset(stallTimeout)
			received += int64(len(content))
			report(received, response.ContentLength)
			return len(content), nil
		})
		_, err = io.Copy(io.MultiWriter(file, digest, progress), io.LimitReader(response.Body, packageLimit))
		if closeError := file.Close(); err == nil && closeError != nil {
			return fmt.Errorf("%w: %w", status.UpdateProblemFolder, closeError)
		}
		if err != nil {
			return fmt.Errorf("%w: %w", status.UpdateProblemUnreachable, err)
		}
		expected, _, _ := strings.Cut(strings.TrimSpace(string(checksum)), " ")
		if actual := hex.EncodeToString(digest.Sum(nil)); !strings.EqualFold(expected, actual) {
			return fmt.Errorf("%w: the checksum is %s instead of %s", status.UpdateProblemDamaged, actual, expected)
		}
		// 有的应答没有说明大小，这时才知道已经下载完
		report(received, received)
		return nil
	})
}

type writerFunc func(content []byte) (int, error)

func (write writerFunc) Write(content []byte) (int, error) {
	return write(content)
}
