# Trailer Park plugin for Silo

An admin page in Silo that lists movies and shows without a trailer and grabs them, and
shows details for existing trailers so you can replace them.
Trailer Park does the work; the plugin only forwards these calls:

- `GET /api/items?status=missing|present`
- `GET /api/items/<connection>/<id>`
- `POST /api/items/<connection>/<id>/force` (a YouTube link)
- `POST /api/items/<connection>/<id>/grab`
- `GET /api/jobs/<id>`

## Build

    make test
    make build        # dist/silo-plugin-trailer-park, linux/amd64

No Go on the server? Build in a container:

    docker run --rm -v "$PWD":/src -w /src golang:1.27 make build

## Install

1. Put the Silo and Trailer Park containers on a shared Docker network.
2. In Silo's admin plugin page, upload `dist/silo-plugin-trailer-park` and enable it.
3. Open the plugin's settings if Trailer Park is not at `http://trailer-park:8080`.
4. Open **Trailer Park** from the plugin's menu, or under Plugin apps in the admin sidebar.
