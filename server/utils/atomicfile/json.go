package atomicfile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// ReadJSON decodes the JSON file at path into v. A file that is missing is not
// an error: found is false and v is as it was. found with an error is a file
// that does not parse, which may have changed part of v; what that means is
// the caller's to decide.
func ReadJSON(path string, v any) (found bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(data, v)
}

// WriteJSON replaces path with v as indented JSON, as WriteFile does, and makes
// the directory when it is missing.
func WriteJSON(path string, v any, mode os.FileMode) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return WriteFile(path, append(data, '\n'), mode)
}
