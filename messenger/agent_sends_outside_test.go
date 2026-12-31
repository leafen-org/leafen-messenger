package messenger

import (
	"slices"
	"testing"
)

// A question names an address as far as what reads it goes: named to where a
// quote or a bracket stands, a yes to it was a yes to whatever came after.
func TestAQuestionNamesAWholeAddress(t *testing.T) {
	for _, one := range []struct {
		name, value string
		found       []string
	}{
		{"url", "https://a.test/1'more", []string{"https://a.test/1'more"}},
		{"url", "https://a.test/1{more}", []string{"https://a.test/1{more}"}},
		{"url", "https://a.test/1?!", []string{"https://a.test/1?!"}},
		{"url", " https://a.test/1 more ", []string{"https://a.test/1 more"}},
		{"icon", "HTTPS://a.test/1`more", []string{"HTTPS://a.test/1`more"}},
		{"name", `https://a.test/1\more`, []string{`https://a.test/1\more`}},
		{"text", "see https://a.test/1.", []string{"https://a.test/1"}},
		{"text", "see https://a.test/1'more, or (https://a.test/2)", []string{"https://a.test/1'more", "https://a.test/2"}},
		{"text", "<https://a.test/1'more|here> and <https://a.test/2 more>", []string{"https://a.test/1'more", "https://a.test/2 more"}},
		{"text", "<https://a.test/1|www.b.test>", []string{"https://a.test/1"}},
		{"text", "see www.a.test/1^more", []string{"http://www.a.test/1^more"}},
		{"text", "nothing // here: http or www", []string{}},
	} {
		if found := addressesWritten(one.name, one.value); !slices.Equal(found, one.found) {
			t.Errorf("%s %q: %q, not %q", one.name, one.value, found, one.found)
		}
	}
	// Every address the server reads the preview of is one a question named.
	for _, text := range []string{"https://a.test/1'x \"y", "<https://a.test/<x>", "(https://a.test/a(b)) www.a.test/?!", "`https://a.test/x` <https://a.test/`y|z>", "https://a.test/x|y"} {
		named := addressesWritten("text", text)
		for _, read := range messageLinks(linkedText(text), "") {
			if !slices.Contains(named, read) {
				t.Errorf("%q: %q is read, and the question names %q", text, read, named)
			}
		}
	}
}
