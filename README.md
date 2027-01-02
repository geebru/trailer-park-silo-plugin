# Trailer Park plugin for Silo

An admin page in Silo that lists movies and shows without a trailer and grabs them, and
shows details for existing trailers so you can replace them.

Each trailer's row shows its size, and flags a name mismatch or several files. With a
preferred language set in Trailer Park (1.1.0 and later), it shows the trailer's language
too, with a warning when it is not yours.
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
5. If Trailer Park has a password set, [add an API token](#trailer-park-with-a-login).
6. Open **Trailer Park** from the plugin's menu, or under Plugin apps in the admin sidebar.

To install by hand instead, download the binary for your server from the latest
release and upload it on the plugin admin page.

## Trailer Park with a login

Login is optional in Trailer Park (0.13.0 and later). With it off, leave the token blank.

With a password set:

1. In Trailer Park, open **Settings → Security** and generate an API token. It is shown
   only once. A token set as `API_TOKEN` in Trailer Park's environment works too.
2. In Silo, enter it as **API token** in the plugin's settings.

The plugin never needs the password. No token is needed if Trailer Park is set to skip
login for the local network and counts Silo's direct requests as local.

If you change the Trailer Park URL, enter the token again. Over plain `http` the token is
not encrypted on the way, so use `https` if the traffic leaves a network you trust. A
request carrying the token over `http` also ignores any `HTTP_PROXY` set for Silo.

## Release

[release-please](https://github.com/googleapis/release-please) handles releases; there is
nothing to tag or upload by hand.

1. Merge changes into `main` with Conventional Commit titles. `fix:` makes a patch release
   and `feat:` a minor one.
2. release-please opens a release PR with the next version and changelog, and keeps it up
   to date.
3. Merge that PR. GitHub Actions tags it, tests, builds amd64 and arm64, and publishes the
   release.

If the build fails, the release stays a draft and Silo keeps serving the previous one.
Re-run the failed job to finish it.

The repository needs **Settings → Actions → General → Allow GitHub Actions to create and
approve pull requests** turned on. CI does not start by itself on the release PR.

## Build locally

    make test
    make build        # dist/trailer-park-silo-plugin-linux-amd64

## License

[MIT](LICENSE)
