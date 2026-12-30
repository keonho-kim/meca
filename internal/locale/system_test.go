// Purpose: Verify terminal language precedence, fallback and display-only translations.
// Pattern: Behavioral locale tests.
// Usage: go test ./internal/locale.
// Related: internal/locale/system.go, internal/locale/locale.go.
package locale

import "testing"

func TestDetect(t *testing.T) {
	for _, test := range []struct {
		name   string
		env    map[string]string
		native string
		want   Language
	}{
		{"Korean Linux", map[string]string{"LANG": "ko_KR.UTF-8"}, "", Korean},
		{"locale with abbreviated encoding", map[string]string{"LANG": "ko_KR.utf8"}, "", Korean},
		{"messages override", map[string]string{"LANG": "en_US.UTF-8", "LC_MESSAGES": "ko_KR.UTF-8"}, "", Korean},
		{"all override", map[string]string{"LANG": "ko_KR.UTF-8", "LC_MESSAGES": "ko_KR.UTF-8", "LC_ALL": "en_US.UTF-8"}, "", English},
		{"GNU preference", map[string]string{"LANG": "en_US.UTF-8", "LANGUAGE": "fr:ko:en"}, "", French},
		{"C is neutral", map[string]string{"LANG": "C.UTF-8", "LANGUAGE": "ko"}, "ko-KR", English},
		{"native macOS", nil, "ko-KR", Korean},
		{"first supported native locale", nil, "nl-NL:pt-PT:en-US", Portuguese},
		{"English native", nil, "en-US", English},
		{"Chinese regional default", map[string]string{"LANG": "zh_TW.UTF-8"}, "", Chinese},
		{"Japanese locale", map[string]string{"LANG": "ja_JP.UTF-8"}, "", Japanese},
		{"French regional locale", map[string]string{"LANG": "fr_CA.UTF-8"}, "", French},
		{"German locale", map[string]string{"LANG": "de_DE.UTF-8"}, "", German},
		{"Spanish regional locale", map[string]string{"LANG": "es_MX.UTF-8"}, "", Spanish},
		{"Portuguese regional default", map[string]string{"LANG": "pt_PT.UTF-8"}, "", Portuguese},
		{"unsupported", map[string]string{"LANG": "ru_RU.UTF-8"}, "ko-KR", English},
		{"absent", nil, "", English},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := detect(func(key string) string { return test.env[key] }, func() string { return test.native })
			if got != test.want {
				t.Fatalf("got %v want %v", got, test.want)
			}
		})
	}
}

func TestModelLabelsArePresentationValues(t *testing.T) {
	if Korean.Text("thinking") != "추론" {
		t.Fatal("Korean model label missing")
	}
	if English.Text("thinking") != "Thinking" {
		t.Fatal("English model label missing")
	}
	if Korean.Text("unregistered literal") != "unregistered literal" {
		t.Fatal("unknown label changed")
	}
}
