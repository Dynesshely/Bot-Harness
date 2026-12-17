package core

import "testing"

func TestTranslatePromptPreservesNamesAndMarks(t *testing.T) {
	for _, want := range []string{
		"昵称", "专有名词", "拼音", "原样", "群名", "技术术语",
		"颜文字", "emoji", "URL", "代码", "引用标记", "换行",
	} {
		if !containsString(translateSystem, want) {
			t.Fatalf("translateSystem lost %q: %s", want, translateSystem)
		}
	}
}

func containsString(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
