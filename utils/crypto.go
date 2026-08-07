package utils

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
)

// 密码不存明文：随机盐 + 多轮 sha256，落库格式 "盐$哈希"
const (
	saltBytes  = 16
	hashRounds = 8192
	hashSep    = "$"
)

var ErrBadHashFormat = errors.New("密码哈希格式不正确")

func HashPassword(plain string) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	saltHex := hex.EncodeToString(salt)
	return saltHex + hashSep + deriveKey(plain, saltHex), nil
}

// 校验用 subtle 定长比较，避免比较耗时泄露信息
func CheckPassword(plain, stored string) bool {
	parts := strings.SplitN(stored, hashSep, 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	want := deriveKey(plain, parts[0])
	return subtle.ConstantTimeCompare([]byte(want), []byte(parts[1])) == 1
}

// 反复摘要拉长计算时间，纯标准库实现，不引第三方加密库
func deriveKey(plain, saltHex string) string {
	sum := sha256.Sum256([]byte(saltHex + plain))
	buf := sum[:]
	for i := 0; i < hashRounds; i++ {
		next := sha256.Sum256(append(buf, saltHex...))
		buf = next[:]
	}
	return hex.EncodeToString(buf)
}

// 生成随机十六进制串，用于 token 里的 jti 之类
func RandomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
