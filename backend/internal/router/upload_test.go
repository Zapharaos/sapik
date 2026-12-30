package router

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/spf13/viper"
)

func TestTimeoutSparesUploads(t *testing.T) {
	for path, limited := range map[string]bool{
		"/api/v1/trips/x/expenses/y/images": false,
		"/api/v1/trips/import":              false,
		"/api/v1/trips/import/tricount":     false,
		"/api/v1/trips/x/expenses":          true,
	} {
		timeout(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			if _, ok := r.Context().Deadline(); ok != limited {
				t.Errorf("%s: limited %v, want %v", path, ok, limited)
			}
		})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", path, nil))
	}
}

// An upload is kept whole or not at all, and leaves no temporary file.
func TestRefusedUploadLeavesNothing(t *testing.T) {
	tmp := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, tmp)
	}
	s := newSecurityTest(t)
	tr, url := s.newTrip()
	ana, bob := tr.Participants[0].ID, tr.Participants[1].ID
	var e expense.Expense
	s.admin.expect(201, "POST", url+"/expenses", paid(ana, 10, "EUR", ana, bob), &e)

	upload := func(status int, files map[string][]byte, order ...string) {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for _, name := range order {
			part, _ := form.CreateFormFile("files", name)
			_, _ = part.Write(files[name])
		}
		_ = form.Close()
		s.admin.expect(status, "POST", url+"/expenses/"+e.ID.String()+"/images", io.Reader(&body), nil, "Content-Type", form.FormDataContentType())
	}
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 14<<20)...)
	files := map[string][]byte{"a.png": png, "b.png": png, "c.png": png, "d.png": png, "notes.txt": []byte("text")}
	upload(400, files, "a.png", "notes.txt")
	s.admin.expect(200, "GET", url+"/expenses/"+e.ID.String(), nil, &e)
	stored, _ := os.ReadDir(viper.GetString("storage.uploads"))
	if len(e.Images) != 0 || len(stored) != 0 {
		t.Fatalf("kept %d images and %d files of a refused upload", len(e.Images), len(stored))
	}

	upload(201, files, "a.png", "b.png", "c.png", "d.png")
	// The server removes its temporary files once it has answered.
	var left []os.DirEntry
	for range 50 {
		if left, _ = os.ReadDir(tmp); countPrefix(left, "multipart-") == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("temporary files left: %v", left)
}

func countPrefix(entries []os.DirEntry, prefix string) (n int) {
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			n++
		}
	}
	return n
}
