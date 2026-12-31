package ids

import (
	"crypto/sha256"
	"strings"
)

// Derived is an ID as New and Named make them, of what is made rather than at
// random: asked again of the same, it is the same, so what is done twice makes
// one. Nobody who doesn't know all of what it is of can say it.
func Derived(prefix string, length int, of ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(of, "\x00")))
	id := []byte(prefix)
	for at := 0; len(id) < len(prefix)+length; at++ {
		if at == len(sum) {
			sum, at = sha256.Sum256(sum[:]), 0
		}
		if int(sum[at]) < 256-256%len(alphabet) {
			id = append(id, alphabet[int(sum[at])%len(alphabet)])
		}
	}
	return string(id)
}
