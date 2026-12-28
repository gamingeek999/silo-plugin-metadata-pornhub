// Command pornhub is a Silo metadata plugin for Pornhub videos.
package main

import (
	"context"
	_ "embed"
	"path"
	"time"

	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"

	"github.com/gamingeek999/silo-plugin-metadata-pornhub/internal/names"
	"github.com/gamingeek999/silo-plugin-metadata-pornhub/internal/pornhub"
	"github.com/gamingeek999/silo-plugin-metadata-pornhub/internal/provider"
)

var version string // set at build time

//go:embed manifest.json
var manifestJSON []byte

func main() {
	b := backend{pornhub.New(pornhub.Base, 2*time.Second)}
	runtime.ServeManifestWithOptions(manifestJSON, version, runtime.CapabilityServers{
		MetadataProvider: &provider.Server{ID: "pornhub", Backend: b},
	})
}

type backend struct{ api *pornhub.Client }

func (b backend) Find(ctx context.Context, name string) (*provider.Film, []*provider.Film, error) {
	n := names.Parse(name)
	if n.PimpBunny {
		return nil, nil, nil // the PimpBunny plugin's; two answers would tie
	}
	match, found, err := b.api.Find(ctx, n)
	if err != nil {
		return nil, nil, err
	}
	var others []*provider.Film
	for i := range found {
		others = append(others, found[i].Film())
	}
	if match == nil {
		return nil, others, nil
	}
	return match.Film(), others, nil
}

func (b backend) Get(ctx context.Context, id, file string) (*provider.Film, error) {
	v, err := b.api.ByID(ctx, id)
	if err != nil || v == nil {
		return nil, err
	}
	f := v.Film()
	// The API does not say who uploaded a video; the file name often does.
	n := pornhub.FromPath(file)
	f.Title = title(n, f.Title)
	if source := n.Source; file != "" && source != "" {
		if len(f.People) == 0 && isPerformer(source, path.Base(path.Dir(file))) {
			pornhub.AddPerformer(f, source)
		} else {
			f.Studios = []string{source}
		}
	}
	return f, nil
}

// title keeps the file's own title when the listed one shares next to nothing
// with it: videos are listed in their uploader's language but download under a
// translated title.
func title(n names.Name, listed string) string {
	if len(names.Words(n.Title)) >= 3 && n.TitleSimilarity(listed) < 0.3 {
		return n.Title
	}
	return listed
}

// isPerformer tells a performer's own channel from a studio's by the folder,
// which is usually the performer: "Samplemodell" in "Samplemodel".
func isPerformer(source, folder string) bool {
	a, b := []rune(names.Squash(source)), []rune(names.Squash(folder))
	return len(a) >= 3 && len(b) >= 3 && string(a[:min(4, len(a))]) == string(b[:min(4, len(b))])
}
