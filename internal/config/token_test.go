package config

import "testing"

func TestRandomToken(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		tok := RandomToken()
		if len(tok) < 24 { // 24 字节 base64url ≈ 32 字符
			t.Fatalf("token 过短: %q", tok)
		}
		if seen[tok] {
			t.Fatalf("token 重复: %s", tok)
		}
		seen[tok] = true
	}
}
