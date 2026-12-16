package dg_ability_encryption

import (
	"encoding/json"
	"testing"

	"github.com/george012/gtbox/gtbox_encryption"
)

func TestDGFatalEncMatchesLibgtgo(t *testing.T) {
	key := "dg-test-enc-key"
	samples := []string{
		"1234567",
		"12345678",
		"123456789012345",
		"a",
		"abcdefghij",
	}
	for _, name := range []string{"owner", "tester", "membera", "outsider", "reviewers", "developerx", "development", "maintainerxx"} {
		encoded, err := json.Marshal(name + "@example.test")
		if err != nil {
			t.Fatal(err)
		}
		samples = append(samples, string(encoded))
	}
	for _, plain := range samples {
		got, err := dgFatalEnc(plain, key)
		if err != nil {
			t.Fatal(err)
		}
		gotAgain, err := dgFatalEnc(plain, key)
		if err != nil || got != gotAgain {
			t.Fatalf("ciphertext not stable len=%d", len(plain))
		}
		back, err := dgFatalDec(got, key)
		if err != nil || back != plain {
			t.Fatalf("roundtrip len=%d mod=%d back=%q err=%v", len(plain), len(plain)%8, back, err)
		}
		cipher := gtbox_encryption.GTEnc(plain, key)
		cipherAgain := gtbox_encryption.GTEnc(plain, key)
		if cipher == "" {
			t.Fatalf("GTEnc returned empty len=%d", len(plain))
		}
		decoded, err := dgFatalDec(cipher, key)
		if err != nil || decoded != plain {
			t.Fatalf("decrypt libgtgo ciphertext len=%d mod=%d go=%q c=%q decoded=%q err=%v", len(plain), len(plain)%8, got, cipher, decoded, err)
		}
		// 长度模 8 为 0 或 7 时，末组不会读过 C 字符串分配，两边必须逐字节相同。
		if len(plain)%8 == 0 || len(plain)%8 == 7 {
			if cipher != cipherAgain || cipher != got {
				t.Fatalf("len=%d mod=%d stable=%t match=%t", len(plain), len(plain)%8, cipher == cipherAgain, cipher == got)
			}
		}
	}
}
