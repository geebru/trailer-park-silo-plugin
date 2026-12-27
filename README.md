# Trailer Park plugin for Silo

An admin page in Silo that lists movies and shows without a trailer and grabs them, and
shows details for existing trailers so you can replace them.
Trailer Park does the work; the plugin only forwards these calls:

- `GET /api/items?status=missing|present`
- `GET /api/items/<connection>/<id>`
- `POST /api/items/<connection>/<id>/force` (a YouTube link)
- `POST /api/items/<connection>/<id>/grab`
- `GET /api/jobs/<id>`

## Requirements

- A running [Trailer Park](https://github.com/geebru/trailer-park) instance that the Silo server can reach.
  The plugin is only a front end for it.

## Install

1. Put the Silo and Trailer Park containers on a shared Docker network.
2. In Silo's plugin admin, add this catalog:

       https://github.com/geebru/trailer-park-silo-plugin/releases/latest/download/repository.json

3. Install **Trailer Park** from the catalog and enable it.
4. Open the plugin's settings if Trailer Park is not at `http://trailer-park:8080`.
5. Open **Trailer Park** from the plugin's menu, or under Plugin apps in the admin sidebar.

To install by hand instead, download the binary for your server from the latest
release and upload it on the plugin admin page.

## Release

    git tag v0.3.0
    git push origin v0.3.0

GitHub Actions tests, builds amd64 and arm64, and publishes the release. The tag sets
the plugin's version.

## Build locally

    make test
    make build        # dist/trailer-park-silo-plugin-linux-amd64
