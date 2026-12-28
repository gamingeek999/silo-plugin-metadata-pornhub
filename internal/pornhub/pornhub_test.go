package pornhub

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPictureHost(t *testing.T) {
	asked, good := 0, 3 // the request that names a usable host
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		host := "pix-cdn77"
		if asked >= good {
			host = "pix-fl"
		}
		fmt.Fprintf(w, `{"video":{"video_id":"60123456789ab","title":"A Title","thumb":"https://%s.example.com/1.jpg"}}`, host)
	}))
	defer srv.Close()
	for _, x := range []struct{ good, asks int }{{1, 1}, {3, 3}, {99, pictureTries}} {
		asked, good = 0, x.good
		c := New(srv.URL, 0)
		for range 2 { // the second is cached, once usable
			v, err := c.ByID(context.Background(), "60123456789ab")
			if err != nil || v == nil || v.Title != "A Title" {
				t.Fatal(v, err)
			}
			if v.loadable() != (x.good <= pictureTries) {
				t.Errorf("%+v: got %s", x, v.Thumb)
			}
			if asked != x.asks {
				t.Errorf("%+v: asked %d times", x, asked)
			}
			if x.good > pictureTries {
				break
			}
		}
	}
}

func TestBrowserPage(t *testing.T) {
	asked, from := 0, map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		from[r.RemoteAddr] = true
		fmt.Fprint(w, "<html><body>Loading</body></html>")
	}))
	defer srv.Close()
	c := New(srv.URL, 0)
	for range 3 {
		if _, err := c.Search(context.Background(), "a title"); err == nil {
			t.Error("a page is not an answer")
		}
	}
	if len(from) != pageTries {
		t.Errorf("%d connections", len(from))
	}
	if asked != pageTries {
		t.Errorf("asked %d times instead of pausing", asked)
	}
}

func TestFromPath(t *testing.T) {
	for file, want := range map[string][2]string{
		"/v/A Long Walk - Jane Sample_uploader_1080p.mp4":      {"uploader", "A Long Walk - Jane Sample"},
		"/v/Jane - A Long Walk_Jane_1080p [1080p].mp4":         {"Jane", "A Long Walk"},
		"/v/A Long Walk_Some Uploader_720p_2.mp4":              {"Some Uploader", "A Long Walk"},
		"/v/Uploader #649b7f5a844cd - A Long_Walk [1080p].mp4": {"Uploader", "A Long Walk"},
	} {
		if n := FromPath(file); n.Source != want[0] || n.Title != want[1] {
			t.Errorf("%s: %+v", file, n)
		}
	}
}
