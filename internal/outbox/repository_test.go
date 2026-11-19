package outbox

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func TestLosslessMultipartAndUnicodeLimit(t *testing.T) {
	text := strings.Repeat("😀", 2000) + "\n" + strings.Repeat("x", 2000)
	parts := SplitMessage(text)
	if strings.Join(parts, "") != text || len(parts) != 2 {
		t.Fatal("summary was lost or truncated")
	}
	for _, part := range parts {
		if len(utf16.Encode([]rune(part))) > 4000 {
			t.Fatal("provider message limit exceeded")
		}
	}
}
