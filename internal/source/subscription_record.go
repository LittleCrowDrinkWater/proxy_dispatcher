package source

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
)

// subscriptionRecord 说明保存着的节点是从哪里、什么时候读到的。
type subscriptionRecord struct {
	// Origin 是订阅地址或文件路径的摘要，用来发现配置已经换成了别的订阅
	Origin    string    `json:"origin"`
	UpdatedAt time.Time `json:"updated_at"`
	Usage     *Usage    `json:"usage"`
}

func originOf(configured settings.SourceSettings) string {
	digest := sha256.Sum256([]byte(configured.URL + "\n" + configured.Path))
	return hex.EncodeToString(digest[:])
}

func recordFile(dataDir, name string) string {
	return filepath.Join(dataDir, providerDirectory, name+".json")
}

// loadRecord 在没有保存过或内容损坏时返回空的记录，相当于还没有读取过。
func loadRecord(dataDir, name string) subscriptionRecord {
	var record subscriptionRecord
	content, err := os.ReadFile(recordFile(dataDir, name))
	if err != nil || json.Unmarshal(content, &record) != nil {
		return subscriptionRecord{}
	}
	return record
}

func (record subscriptionRecord) save(dataDir, name string) error {
	content, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode subscription record: %w", err)
	}
	if err := platform.ReplaceFile(recordFile(dataDir, name), content); err != nil {
		return fmt.Errorf("save subscription record: %w", err)
	}
	return nil
}
