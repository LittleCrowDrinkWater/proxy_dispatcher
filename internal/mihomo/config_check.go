package mihomo

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

var addressPattern = regexp.MustCompile(`https?://[^\s"\\]+`)

// CheckConfig 让 mihomo 校验配置文件，返回的错误里会隐藏网址，避免泄露订阅地址。
func CheckConfig(ctx context.Context, options ProcessOptions) error {
	output, err := exec.CommandContext(ctx, options.CorePath, "-t", "-d", options.DataDir, "-f", options.ConfigPath).CombinedOutput()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("check core config: %w", ctx.Err())
	}
	var reasons []string
	for line := range strings.Lines(string(output)) {
		if strings.Contains(line, "level=error") || strings.Contains(line, "level=fatal") {
			reasons = append(reasons, addressPattern.ReplaceAllString(strings.TrimSpace(line), "<url>"))
		}
	}
	return fmt.Errorf("check core config: %w: %s", err, strings.Join(reasons, "; "))
}
