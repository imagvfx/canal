# Canal Agent Rules

Canal is a Wails v2 desktop client of forge. It calls the forge JSON API and
uses the forge Go module for its types.

- `go build` needs `frontend/dist`. It is gitignored; a stub `index.html` is
  enough.
- After changing bound Go methods, run `wails generate module`, then
  `npx tsc --noEmit` in `frontend`.
- `wails generate module` changes the file mode of
  `frontend/wailsjs/runtime/package.json`. Revert it before committing.
- `go vet` fails on an old `fmt.Errorf` in `app.go`. Use `go build`.
- For the same reason, run tests with `go test -vet=off .`.
