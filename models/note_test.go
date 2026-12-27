package models

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMakeSummary(t *testing.T) {
	if got := makeSummary("  第一行\n第二行  "); got != "第一行 第二行" {
		t.Fatalf("短文本摘要不对: %q", got)
	}
	long := strings.Repeat("字", 70)
	got := makeSummary(long)
	if utf8.RuneCountInString(got) != summaryRunes+3 || !strings.HasSuffix(got, "...") {
		t.Fatalf("长文本应截到 %d 字再加省略号，得到 %d 字: %q", summaryRunes, utf8.RuneCountInString(got), got)
	}
}
