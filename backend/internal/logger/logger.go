package logger

import (
	"context"
	"encoding/json"
	"os"
	"time"
)

type Logger struct {
	service   string
	requestId string
}

func New(service string) *Logger {
	return &Logger{service: service}
}

func (l *Logger) WithRequestId(requestId string) *Logger {
	return &Logger{service: l.service, requestId: requestId}
}

func (l *Logger) Info(ctx context.Context, msg string, fields map[string]interface{}) {
	l.log("INFO", msg, fields)
}

func (l *Logger) Error(ctx context.Context, msg string, err error, fields map[string]interface{}) {
	if fields == nil {
		fields = make(map[string]interface{})
	}
	if err != nil {
		fields["error"] = err.Error()
	}
	l.log("ERROR", msg, fields)
}

func (l *Logger) log(level, msg string, fields map[string]interface{}) {
	entry := map[string]interface{}{
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
		"level":     level,
		"service":   l.service,
		"message":   msg,
	}

	if l.requestId != "" {
		entry["requestId"] = l.requestId
	}

	for k, v := range fields {
		entry[k] = v
	}

	data, _ := json.Marshal(entry)
	os.Stdout.Write(data)
	os.Stdout.Write([]byte("\n"))
}
