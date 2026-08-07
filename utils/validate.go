package utils

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_]{3,20}$`)
	tagNamePattern  = regexp.MustCompile(`^[\p{Han}a-zA-Z0-9_\-]{1,20}$`)
)

// 用户名限定字母数字下划线，长度 3-20，避免奇怪字符进库
func ValidateUsername(name string) error {
	if name == "" {
		return errors.New("用户名不能为空")
	}
	if !usernamePattern.MatchString(name) {
		return errors.New("用户名只能是3-20位字母、数字或下划线")
	}
	return nil
}

func ValidatePassword(pwd string) error {
	n := utf8.RuneCountInString(pwd)
	if n < 6 {
		return errors.New("密码长度不能少于6位")
	}
	if n > 32 {
		return errors.New("密码长度不能超过32位")
	}
	if strings.TrimSpace(pwd) != pwd {
		return errors.New("密码首尾不能有空格")
	}
	return nil
}

func ValidateNickname(nick string) error {
	if nick == "" {
		return nil
	}
	if utf8.RuneCountInString(nick) > 20 {
		return errors.New("昵称不能超过20个字符")
	}
	return nil
}

func ValidateNoteTitle(title string) error {
	t := strings.TrimSpace(title)
	if t == "" {
		return errors.New("标题不能为空")
	}
	if utf8.RuneCountInString(t) > 100 {
		return errors.New("标题不能超过100个字符")
	}
	return nil
}

func ValidateNoteContent(content string) error {
	if utf8.RuneCountInString(content) > 20000 {
		return errors.New("正文不能超过20000个字符")
	}
	return nil
}

func ValidateTagName(name string) error {
	n := strings.TrimSpace(name)
	if n == "" {
		return errors.New("标签名不能为空")
	}
	if !tagNamePattern.MatchString(n) {
		return errors.New("标签名只能是1-20位中文、字母、数字、下划线或中划线")
	}
	return nil
}

// 标签列表去重并保序，顺手过滤掉空串
func NormalizeTags(raw []string) ([]string, error) {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}
		if err := ValidateTagName(name); err != nil {
			return nil, err
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	if len(out) > 10 {
		return nil, errors.New("单条笔记最多绑定10个标签")
	}
	return out, nil
}

// LIKE 的通配符要转义，否则用户搜 % 会把全表捞出来
func EscapeLike(keyword string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(keyword)
}

func ParsePositiveInt(s string, def, max int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return def
	}
	if max > 0 && n > max {
		return max
	}
	return n
}

func ParseUintParam(s string) (uint, error) {
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || n == 0 {
		return 0, errors.New("ID 参数不合法")
	}
	return uint(n), nil
}
