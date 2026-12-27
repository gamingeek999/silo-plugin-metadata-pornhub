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
