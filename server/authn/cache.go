package authn

import (
	"io"
	"os"
	"sync"
	"time"
)

// settleTime is how old an account file's modification time must be before
// the parsed file is cached. Filesystem timestamps are coarse (a scheduler
// tick on ext4, two seconds on FAT), so a file written within one tick of
// being read could be rewritten at the same size and time without the change
// showing in its identity.
const settleTime = 5 * time.Second

type cachedDatabase struct {
	stamp fileStamp
	db    *database
}

// fileStamp identifies one version of the account file.
type fileStamp struct {
	size    int64
	modTime time.Time
	sys     sysStamp
}

func stampOf(info os.FileInfo) fileStamp {
	return fileStamp{size: info.Size(), modTime: info.ModTime(), sys: sysStampOf(info)}
}

func (a fileStamp) equal(b fileStamp) bool {
	return a.size == b.size && a.modTime.Equal(b.modTime) && a.sys == b.sys
}

// settled reports whether the file was last written long enough ago that a
// later write is bound to change its stamp. A modification time ahead of the
// clock counts as recent too, so a clock that stepped backwards cannot pin a
// stale file.
func (a fileStamp) settled(now time.Time) bool {
	age := now.Sub(a.modTime)
	return age >= settleTime || age <= -settleTime
}

// CachedFile keeps one small file parsed for as long as its identity stays the
// same, by the rules the account store follows: an unchanged file costs a stat,
// and one written in the last few seconds is read every time. The zero value is
// ready to use.
type CachedFile[T any] struct {
	mutex sync.Mutex
	path  string
	stamp fileStamp
	value T
	held  bool
}

// Load returns what parse makes of the file at path. Callers share the value
// and must not change it. A file that is missing or does not parse is the
// error, and is never remembered.
func (c *CachedFile[T]) Load(path string, parse func([]byte) (T, error)) (T, error) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	var none T
	info, err := os.Stat(path)
	if err == nil && c.held && c.path == path && c.stamp.equal(stampOf(info)) {
		return c.value, nil
	}
	c.held, c.value = false, none
	if err != nil {
		return none, err
	}
	data, info, err := readAccountFile(path)
	if err != nil {
		return none, err
	}
	value, err := parse(data)
	if err != nil {
		return none, err
	}
	if stamp := stampOf(info); stamp.settled(time.Now()) {
		c.path, c.stamp, c.value, c.held = path, stamp, value, true
	}
	return value, nil
}

// Forget drops the kept value. A writer calls it, so that the next Load does
// not depend on the new file's identity differing from the old one's.
func (c *CachedFile[T]) Forget() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	var none T
	c.held, c.value = false, none
}

// readAccountFile reads the file and stats the same open file, so the stamp
// describes the content that was read even if the file is replaced between
// the two. It is a variable so a test can count the reads.
var readAccountFile = func(path string) ([]byte, os.FileInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, nil, err
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, nil, err
	}
	return data, info, nil
}

func (db *database) clone() *database {
	copy := *db
	copy.Users = make([]User, len(db.Users))
	for index := range db.Users {
		copy.Users[index] = *cloneUser(&db.Users[index])
	}
	return &copy
}
