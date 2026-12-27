# Pornhub metadata for Silo

Finds videos saved from Pornhub through the site's public API and fills in title, date, length, tags, listed
performers and a small picture. No account or key is needed.

It matches a video ID in the file name (`#60123456789ab`, `#ph5a123456789ab`) or an identical title. Deleted
videos are not found. Files marked "PimpBunny" are left to the plugin for that site.

## Install

1. In Silo's admin plugin page, add this repository:
   `https://raw.githubusercontent.com/gamingeek999/silo-plugin-metadata-pornhub/main/index.json`
2. Install **Pornhub Metadata** from the catalog. Silo then updates it from here.
3. In the library's movie provider chain, turn it on and turn TMDB, TVDB and other general providers off.
   If one of them returns anything at all for a file, Silo ignores this plugin's results.
4. Refresh the library's unmatched items.

It is off by default in other libraries.

## Related plugins

They divide the files by name, so they can be on in the same library.

- [ThePornDB](https://github.com/gamingeek999/silo-plugin-metadata-theporndb)
- [PimpBunny](https://github.com/gamingeek999/silo-plugin-metadata-pimpbunny)
- [JAV](https://github.com/gamingeek999/silo-plugin-metadata-jav)

## Develop

`go test ./...` runs offline. `sh build.sh` builds `dist/` and writes `index.json`, the catalog Silo reads.
To release, raise `version` in `manifest.json`, commit, and run `sh release.sh`.
