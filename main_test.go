package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/manifest"

	"github.com/gamingeek999/silo-plugin-metadata-pornhub/internal/pornhub"
	"github.com/gamingeek999/silo-plugin-metadata-pornhub/internal/provider"
)

const video = `{"duration":"27:28","video_id":"649b7f5a844cd","title":"A Long Day Out In Town","thumb":"https://example.com/1.jpg",
"publish_date":"2023-07-16 08:24:20","categories":[{"category":"big-dick"},{"category":"60fps-1"}],"pornstars":[{"pornstar_name":"Jane Sample"}]}`

func server(t *testing.T) *provider.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Query().Get("id") == "649b7f5a844cd":
			fmt.Fprintf(w, `{"video":%s}`, video)
		case r.URL.Query().Has("id"):
			fmt.Fprint(w, `{"code":"2002","message":"No video with this ID."}`)
		case r.URL.Query().Get("search") == "down":
			w.WriteHeader(http.StatusBadGateway)
		default:
			fmt.Fprintf(w, `{"videos":[%s,{"video_id":"6aac58a7b2f41","title":"Something Else"},{"video_id":"6aac58a7b2f42","title":"A Long Day Out In Town"}]}`, video)
		}
	}))
	t.Cleanup(srv.Close)
	return &provider.Server{ID: "pornhub", Backend: backend{pornhub.New(srv.URL, 0)}}
}

func TestSearch(t *testing.T) {
	s := server(t)
	for query, first := range map[string]string{
		"Sample #649b7f5a844cd - Renamed":     "649b7f5a844cd", // by ID
		"Sample - A long day out in town":     "649b7f5a844cd", // by title
		"Sample #6aac58a7b2f49 - Unknown One": "",              // deleted, no such title
		"A Long Day Out In Town PimpBunny":    "",              // the other plugin's
		// with the uploader's name at the end
		"A Long Day Out In Town Some Uploader":          "649b7f5a844cd",
		"Sample - A Long Day Out In Town Some Uploader": "649b7f5a844cd",
		"A Long Day Out In Town Part 2":                 "",
	} {
		r, err := s.Search(context.Background(), &pluginv1.SearchMetadataRequest{Query: query, ItemType: "movie"})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for i, x := range r.Results {
			if len(x.TitleAliases) > 0 {
				if i != 0 || x.TitleAliases[0].Title != query {
					t.Errorf("%s: %v", query, x)
				}
				got = x.ProviderId
			}
		}
		if got != first {
			t.Errorf("%s matched %q, want %q", query, got, first)
		}
		if got != "" && len(r.Results) != 2 { // the match and the other title, not the re-upload
			t.Errorf("%s: %d results", query, len(r.Results))
		}
	}
	if _, err := s.Search(context.Background(), &pluginv1.SearchMetadataRequest{Query: "down", ItemType: "movie"}); err == nil {
		t.Error("an outage must be an error, not a missing title")
	}
}

func TestMetadata(t *testing.T) {
	r, err := server(t).GetMetadata(context.Background(), &pluginv1.GetMetadataRequest{ProviderId: "649b7f5a844cd", ItemType: "movie",
		FilePath: "/v/X/Uploader/Uploader #649b7f5a844cd - Renamed [1080p].mp4"})
	i := r.GetItem()
	if err != nil || i.GetReleaseDate() != "2023-07-16" || i.Year != 2023 || i.Runtime != 27 || len(i.Genres) != 1 || i.Genres[0] != "Big Dick" ||
		len(i.People) != 1 || len(i.Studios) != 1 || i.Studios[0] != "Uploader" {
		t.Fatalf("%v %v", i, err)
	}
}

func TestTitle(t *testing.T) {
	n := pornhub.FromPath("/v/Jane - A Long Walk Outside_Jane_1080p.mp4")
	for listed, want := range map[string]string{
		"Un largo paseo":               "A Long Walk Outside",
		"A long walk outside! With me": "A long walk outside! With me",
	} {
		if got := title(n, listed); got != want {
			t.Errorf("%q became %q", listed, got)
		}
	}
	if got := title(pornhub.FromPath(""), "Un largo paseo"); got != "Un largo paseo" {
		t.Error("no file, yet", got)
	}
}

func TestIsPerformer(t *testing.T) {
	if !isPerformer("Samplemodell", "Samplemodel") || !isPerformer("Janesample", "Jane Sample") || isPerformer("Sample Studio", "OnlyFans") {
		t.Error("performer and studio channels confused")
	}
}

func TestManifest(t *testing.T) {
	if _, err := manifest.LoadWithChecksum(manifestJSON, "0.1.4"); err != nil {
		t.Error(err)
	}
}
