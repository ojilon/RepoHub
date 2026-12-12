# RepoHub phone server API (scaffold)

`repohub serve` starts a token-authenticated HTTP server on your LAN. It
exists so a phone on the same Wi-Fi/hotspot can browse repositories, git
clone/pull/push, list PRs and run tasks. **There is no phone UI** — use
curl or a git client. Defaults: `0.0.0.0:8377` (change in Settings →
Connection → server bind).

On start, the terminal prints:

```
RepoHub server listening on 0.0.0.0:8377
LAN URL:   http://192.168.43.17:8377
Pairing code: 483920
Pair with: curl -s -X POST http://192.168.43.17:8377/api/pair -d '{"code":"483920"}'
```

All examples below assume:

```sh
HOST=http://192.168.43.17:8377    # your LAN URL from the banner
```

## Authentication

1. Exchange the pairing code for a token (5 wrong attempts → restart
   serve for a new code):

```sh
curl -s -X POST $HOST/api/pair \
  -H 'Content-Type: application/json' \
  -d '{"code":"483920"}'
# {"token":"3f2a..."}
```

2. Send the token on every API call: `Authorization: Bearer <token>`.
   Git clients can't set headers easily — embed the token as the URL
   username: `http://<token>@host/git/<name>.git` (git then sends it as
   Basic auth, which the server accepts).

Tokens live in memory: restarting `repohub serve` issues a new pairing
code and invalidates old tokens (phones must re-pair).

## Endpoints

### GET /api/health

No auth. `{"ok":true,"service":"repohub"}`.

### GET /api/repos

Registered repositories.

```sh
curl -s $HOST/api/repos -H "Authorization: Bearer $TOKEN"
# {"repos":[{"id":1,"path":"C:/code/demo","name":"demo","kind":"personal",...}]}
```

### POST /api/repos/clone

Clone a repository through the PC (PC does the network work) and register
it. `path` optional (default: appdata/clones/<name>), `depth` optional.

```sh
curl -s -X POST $HOST/api/repos/clone \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"url":"https://github.com/you/repo.git","depth":1}'
# 201 {"repo":{...},"path":"C:/Users/you/AppData/.../clones/repo"}
```

### GET /api/prs?repo=<name>[&status=open|closed|merged]

Local pull requests for a repository.

```sh
curl -s "$HOST/api/prs?repo=demo" -H "Authorization: Bearer $TOKEN"
# {"prs":[{"id":1,"title":"...","base":"main","head":"feature","status":"open",...}]}
```

### POST /api/prs

Create a local PR (validated: both branches exist, base != head).

```sh
curl -s -X POST $HOST/api/prs \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"repo":"demo","base":"main","head":"feature","title":"Add X","description":"..."}'
# 201 {"pr":{...}}
```

### GET /api/tasks?repo=<name>

Task definitions from the repo's `repohub.toml` plus recent runs.

```sh
curl -s "$HOST/api/tasks?repo=demo" -H "Authorization: Bearer $TOKEN"
# {"tasks":[{"name":"build","command":"gradle assembleDebug",...}],"runs":[...]}
```

### POST /api/tasks/run

Start one task in the background.

```sh
curl -s -X POST $HOST/api/tasks/run \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"repo":"demo","task":"build"}'
# 202 {"run":{"id":"run-20261212-083000-001","state":"running","logPath":"..."}}
```

### GET /api/tasks/runs/<id>[?log=1]

Poll status (`{"run":{...state: pending|running|success|failed|stopped}}`)
or fetch the log tail as text with `?log=1`.

```sh
curl -s "$HOST/api/tasks/runs/run-20261212-083000-001" -H "Authorization: Bearer $TOKEN"
curl -s "$HOST/api/tasks/runs/run-20261212-083000-001?log=1" -H "Authorization: Bearer $TOKEN"
```

### GET /api/artifacts?repo=<name>

Files produced by completed task runs plus common output globs
(`out/*`, `build/*`, `dist/*`, `*.apk`, `*.jar`).

```sh
curl -s "$HOST/api/artifacts?repo=demo" -H "Authorization: Bearer $TOKEN"
# {"artifacts":[{"path":".../app-debug.apk","size":1234567}]}
```

### GET /api/artifacts/download?path=<abs path>

Downloads one artifact. **403 unless the path is inside a registered
repository** (no arbitrary file reads).

```sh
curl -OJ "$HOST/api/artifacts/download?path=C:/.../app-debug.apk" -H "Authorization: Bearer $TOKEN"
```

### Git smart-HTTP: /git/<name>.git/*

Full git protocol (clone/fetch/pull/push) proxied through
`git http-backend`. `<name>` is the registered repository name; the repo
is served from its working copy on the PC.

```sh
# clone (token as URL username)
git clone http://$TOKEN@192.168.43.17:8377/git/demo.git

# inside the clone:
git pull
git push origin main
```

Push behaviour (scaffold):
- `http.receivepack=true` is enabled for these endpoints.
- Pushing to the branch checked out on the PC updates it **only if the
  working tree is clean** (`receive.denyCurrentBranch=updateInstead`);
  a dirty tree makes git refuse the push — RepoHub's local-edit guard.
- Pushing other branches always works.

Errors are JSON: `{"error":"..."}` with a matching HTTP status
(401 no/invalid token, 404 unknown repo, 409 PR validation, 410 conflict,
429 too many pairing attempts, 502 git failure).
