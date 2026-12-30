package activity

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"proxy_dispatcher/internal/status"
)

// LogHandler 把本程序的日志同时存进 LogHistory。
type LogHandler struct {
	history    *LogHistory
	attributes []slog.Attr
}

func NewLogHandler(history *LogHistory) *LogHandler {
	return &LogHandler{history: history}
}

func (handler *LogHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelInfo
}

func (handler *LogHandler) Handle(_ context.Context, record slog.Record) error {
	var text strings.Builder
	text.WriteString(record.Message)
	write := func(attribute slog.Attr) bool {
		value := attribute.Value.Resolve().String()
		if value == "" || strings.ContainsAny(value, " \"") {
			value = strconv.Quote(value)
		}
		text.WriteString(" " + attribute.Key + "=" + value)
		return true
	}
	for _, attribute := range handler.attributes {
		write(attribute)
	}
	record.Attrs(write)
	handler.history.Add(status.LogFromDispatcher, levelOf(record.Level), text.String())
	return nil
}

func (handler *LogHandler) WithAttrs(attributes []slog.Attr) slog.Handler {
	return &LogHandler{history: handler.history, attributes: append(handler.attributes[:len(handler.attributes):len(handler.attributes)], attributes...)}
}

// WithGroup 忽略分组，页面上只显示属性本身的名称。
func (handler *LogHandler) WithGroup(string) slog.Handler {
	return handler
}

func levelOf(level slog.Level) status.LogLevel {
	switch {
	case level >= slog.LevelError:
		return status.LogError
	case level >= slog.LevelWarn:
		return status.LogWarning
	default:
		return status.LogInfo
	}
}
