package dg_ability_encryption

import (
	"bytes"
	"crypto/des"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// dgFatalEnc 复刻 libgtgo 的 fatal_enc：密钥做四次 MD5 十六进制摘要，再展成 16 字节，
// 按双密钥 3DES-EDE（K1 加密、K2 解密、K1 加密）ECB 分组，最后做标准 Base64。
//
// C 实现用一次 8 字节加载读明文。长度不是 8 的倍数时，末组会读过字符串结尾，
// 把堆上未初始化字节一起加密。同一明文两次密文不同，SQLite 等值查询就会漏。
// 这里末组用 0 填充：长度模 8 为 0 或 7 时与 fatal_enc 逐字节相同；
// 其余长度与「越界字节恰好为 0」时的 fatal_enc 相同，并且稳定。
func dgFatalEnc(plain, key string) (string, error) {
	if plain == "" {
		return "", nil
	}
	block, err := dgTripleDES(key)
	if err != nil {
		return "", err
	}
	src := []byte(plain)
	paddedLen := (len(src) + 7) &^ 7
	buf := make([]byte, paddedLen)
	copy(buf, src)
	dst := make([]byte, paddedLen)
	for off := 0; off < paddedLen; off += 8 {
		block.Encrypt(dst[off:off+8], buf[off:off+8])
	}
	return base64.StdEncoding.EncodeToString(dst), nil
}

// dgFatalDec 解 dgFatalEnc 的密文。末组里第一个 0 是明文结束位
//（与 C 字符串的 '\0' 一致）。旧数据即使末组带堆垃圾，0 仍然在原文末尾，解密结果不变。
func dgFatalDec(encoded, key string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	if len(raw) == 0 || len(raw)%8 != 0 {
		return "", errors.New("invalid field ciphertext")
	}
	block, err := dgTripleDES(key)
	if err != nil {
		return "", err
	}
	dst := make([]byte, len(raw))
	for off := 0; off < len(raw); off += 8 {
		block.Decrypt(dst[off:off+8], raw[off:off+8])
	}
	if i := bytes.IndexByte(dst, 0); i >= 0 {
		dst = dst[:i]
	}
	if len(dst) == 0 {
		return "", errors.New("field decryption failed")
	}
	return string(dst), nil
}

// dgTripleDES 把密钥展开成 libgtgo 使用的 16 字节双密钥，再装成 Go 要求的 24 字节 K1||K2||K1。
func dgTripleDES(key string) (*dgDESBlock, error) {
	key16 := dgExpandKey(key)
	sched := make([]byte, 24)
	copy(sched[0:8], key16[0:8])
	copy(sched[8:16], key16[8:16])
	copy(sched[16:24], key16[0:8])
	block, err := des.NewTripleDESCipher(sched)
	if err != nil {
		return nil, err
	}
	return &dgDESBlock{block}, nil
}

// dgExpandKey 对密钥做四次 MD5。ZX_MD5HexString32 用 %02X，中间三轮吃的是大写十六进制；
// 最后一轮取原始 16 字节，与 ZX_ASCToBCD 的结果相同。
func dgExpandKey(key string) []byte {
	text := key
	var sum [md5.Size]byte
	for range 4 {
		sum = md5.Sum([]byte(text))
		text = strings.ToUpper(hex.EncodeToString(sum[:]))
	}
	return sum[:]
}

type dgDESBlock struct {
	cipher interface {
		Encrypt(dst, src []byte)
		Decrypt(dst, src []byte)
	}
}

func (b *dgDESBlock) Encrypt(dst, src []byte) { b.cipher.Encrypt(dst, src) }
func (b *dgDESBlock) Decrypt(dst, src []byte) { b.cipher.Decrypt(dst, src) }
