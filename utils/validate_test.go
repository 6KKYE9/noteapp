package utils

import "testing"

func TestNormalizeTags(t *testing.T) {
	got, err := NormalizeTags([]string{" Go ", "go", "", " 学习 "})
	if err != nil {
		t.Fatalf("正常标签不该报错: %v", err)
	}
	if len(got) != 2 || got[0] != "Go" || got[1] != "学习" {
		t.Fatalf("去重保序结果不对: %v", got)
	}
	if _, err := NormalizeTags([]string{"含 空格"}); err == nil {
		t.Fatal("非法标签名应该报错")
	}
	many := make([]string, 0, 11)
	for i := 0; i < 11; i++ {
		many = append(many, "tag"+string(rune('a'+i)))
	}
	if _, err := NormalizeTags(many); err == nil {
		t.Fatal("超过 10 个标签应该报错")
	}
}

func TestEscapeLike(t *testing.T) {
	if got := EscapeLike(`100%_a\b`); got != `100\%\_a\\b` {
		t.Fatalf("EscapeLike = %q", got)
	}
}

func TestParsePositiveInt(t *testing.T) {
	cases := []struct {
		in       string
		def, max int
		want     int
	}{
		{"", 1, 10, 1},
		{"5", 1, 10, 5},
		{"abc", 1, 10, 1},
		{"0", 1, 10, 1},
		{"-3", 1, 10, 1},
		{"50", 1, 10, 10},
		{"50", 1, 0, 50},
	}
	for _, c := range cases {
		if got := ParsePositiveInt(c.in, c.def, c.max); got != c.want {
			t.Errorf("ParsePositiveInt(%q, %d, %d) = %d, 想要 %d", c.in, c.def, c.max, got, c.want)
		}
	}
}

func TestExtractBearer(t *testing.T) {
	if got := ExtractBearer("Bearer abc.def"); got != "abc.def" {
		t.Fatalf("带前缀解析不对: %q", got)
	}
	if got := ExtractBearer("abc.def"); got != "abc.def" {
		t.Fatalf("裸 token 应原样返回: %q", got)
	}
	if got := ExtractBearer(""); got != "" {
		t.Fatalf("空头应返回空串: %q", got)
	}
}
