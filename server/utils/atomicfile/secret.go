package atomicfile

import (
	"errors"
	"os"
	"strings"
)

// ReadSecret returns the secret a file of one line holds, as WriteFile wrote it
// with a line break after it. A file that is missing or empty holds none.
func ReadSecret(path string) (secret string, ok bool, err error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", false, err
	}
	secret = strings.TrimRight(string(data), "\n")
	return secret, secret != "", nil
}
