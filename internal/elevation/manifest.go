package elevation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// hostVersion 在宿主的参数、接口或计划任务改变时加一，旧的安装会被要求重新授权。
const hostVersion = 1

// manifest 记录已经安装的内容，用来判断是否需要重新安装。
type manifest struct {
	HostVersion int    `json:"host_version"`
	DataDir     string `json:"data_dir"`
	// CoreDigest 是安装时 mihomo 的 SHA-256，用来发现它已经更新
	CoreDigest string `json:"core_digest"`
}

func loadManifest(path string) (manifest, error) {
	var loaded manifest
	content, err := os.ReadFile(path)
	if err != nil {
		return loaded, err
	}
	return loaded, json.Unmarshal(content, &loaded)
}

func digestOf(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
