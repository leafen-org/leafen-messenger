package messenger

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
)

// What lets whoever holds it in — an invitation's link, a file's link anyone
// opens, the address that starts a workflow, what an app proves itself by —
// is told to who may make it. A key that only reads (account.GradeRead), and
// an installed app as it reads, hears that it is there without it: the field
// is empty, and named in "withheld" beside it.

// keyWithheld is where an answer says which of its fields were left empty.
const keyWithheld = "withheld"

// openers are the fields that hold such a value, and what one looks like
// where others go by the same name.
var openers = map[string]func(value string) bool{
	"client_secret":    func(string) bool { return true },
	"signing_secret":   func(string) bool { return true },
	"permalink_public": func(string) bool { return true },
	"webhook":          func(value string) bool { return strings.Contains(value, Prefix+"triggers/") },
	"code":             func(value string) bool { return strings.HasPrefix(value, "svi_") },
	"link":             func(value string) bool { return strings.Contains(value, "/connect/") },
}

// toldNoOpeners says whether what a call is answered goes to a key that only
// reads, or to an installed app that reads.
func toldNoOpeners(call *slackapi.Call) bool {
	return call.Person.Grade == account.GradeRead || call.Person.App.ID != "" && !call.Changes
}

// withoutOpeners is an answer's or an event's JSON without those values.
func withoutOpeners(said []byte) ([]byte, error) {
	if !slices.ContainsFunc(openerNames, func(name []byte) bool { return bytes.Contains(said, name) }) {
		return said, nil
	}
	var plain any
	decoder := json.NewDecoder(bytes.NewReader(said))
	decoder.UseNumber()
	if err := decoder.Decode(&plain); err != nil {
		return nil, err
	}
	if !closeOpeners(plain) {
		return said, nil
	}
	return json.Marshal(plain)
}

// openerNames are the names as JSON has them, looked for first: most answers
// have none.
var openerNames = func() [][]byte {
	names := make([][]byte, 0, len(openers))
	for name := range openers {
		names = append(names, []byte(`"`+name+`":"`))
	}
	return names
}()

// closeOpeners empties them wherever they are, and says whether there were any.
func closeOpeners(value any) bool {
	closed := false
	switch value := value.(type) {
	case []any:
		for _, one := range value {
			closed = closeOpeners(one) || closed
		}
	case map[string]any:
		withheld := []string{}
		for name, one := range value {
			if text, ok := one.(string); ok && text != "" && openers[name] != nil && openers[name](text) {
				value[name] = ""
				withheld = append(withheld, name)
				continue
			}
			closed = closeOpeners(one) || closed
		}
		if len(withheld) > 0 {
			slices.Sort(withheld)
			value[keyWithheld], closed = withheld, true
		}
	}
	return closed
}
