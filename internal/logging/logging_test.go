package logging

import (
	"bytes"
	"strings"
	"testing"
)

func TestSetOutput(t *testing.T) {
	var buf bytes.Buffer
	SetOutput(&buf)
	defer SetOutput(nil) // 恢复默认 stdout

	Infof("hello %s", "world")
	Errorf("oops %d", 42)
	Debugf("hidden debug") // 默认级别 info，debug 应被过滤

	out := buf.String()
	if !strings.Contains(out, "hello world") {
		t.Errorf("日志未写入新输出: %q", out)
	}
	if !strings.Contains(out, "oops 42") {
		t.Errorf("日志未写入新输出: %q", out)
	}
	if strings.Contains(out, "hidden debug") {
		t.Errorf("debug 级别不应在 info 下输出: %q", out)
	}
}
