package messenger

import "testing"

// What the messenger's bot tells someone says names as they are: one written
// like a link or a call on everyone is neither.
func TestBotLinesSayNamesAsTheyAre(t *testing.T) {
	line := botLine("Kim <https://example.com|Click> & <!channel> joined.", "https://leafen.test/admin", "Take a look")
	if want := "Kim &lt;https://example.com|Click&gt; &amp; &lt;!channel&gt; joined. <https://leafen.test/admin|Take a look>"; line != want {
		t.Fatalf("%s, not %s", line, want)
	}
}
