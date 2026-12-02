package system

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// RandomIDGenerator 使用加密安全随机数生成 32 位十六进制唯一 ID。
type RandomIDGenerator struct{}

// NewRandomIDGenerator 构造随机 ID 生成器。
func NewRandomIDGenerator() RandomIDGenerator {
	return RandomIDGenerator{}
}

// NewID 生成 128 位随机十六进制字符串标识。
func (RandomIDGenerator) NewID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("read crypto/rand: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}
