package application

import (
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The sentinel is what keeps a second transfer out, and its removal is what
// lets the next one in. A writer that still reports progress after the upload
// can put the file back, and then every transfer is refused until a restart.
func TestAnUploadDoesNotWriteTheSentinel(t *testing.T) {
	original := sentinelPath
	sentinelPath = filepath.Join(t.TempDir(), "sentinel")
	t.Cleanup(func() { sentinelPath = original })
	if err := createSentinelFile(); err != nil {
		t.Fatal(err)
	}

	body, w := io.Pipe()
	form := multipart.NewWriter(w)
	go func() {
		part, _ := form.CreateFormFile("file", "nanokvm_2.4.1.tar.gz")
		_, _ = part.Write([]byte("half"))
		// Longer than the old progress interval of 2.5 s.
		time.Sleep(2700 * time.Millisecond)
		_, _ = part.Write([]byte("half"))
		_ = form.Close()
		_ = w.Close()
	}()

	if _, err := processUpload(multipart.NewReader(body, form.Boundary()), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(sentinelPath); err != nil || string(got) != "downloading" {
		t.Fatalf("the sentinel holds %q, %v", got, err)
	}
	removeSentinelFile()
	if _, err := os.Stat(sentinelPath); !os.IsNotExist(err) {
		t.Fatalf("the sentinel is still there: %v", err)
	}
}
