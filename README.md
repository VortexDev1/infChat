# Friends Chat

A private chat app for friends, with **your own server**:

- **Client**: Flutter (Dart) + Material 3 with Material You dynamic color —
  builds an Android APK and a Linux desktop app from one codebase.
- **Server**: one Go binary (~5 MB, zero dependencies) that runs anywhere —
  Termux, a $5 VPS, a Raspberry Pi. Stores everything in a single JSON file.
- **Builds**: GitHub Actions compiles the APK and server binaries on every
  push, so no local development setup is needed.

## Quick start

Read **[GUIDE.md](GUIDE.md)** — it takes you from Termux to a working app
step by step, including uploading to GitHub, downloading the built APK, and
deploying the server to a VPS.

```
friends_chat/
├── GUIDE.md                     <-- start here (beginner, step by step)
├── .github/workflows/build.yml  GitHub Actions: builds APK + binaries
├── server/
│   └── main.go                  the whole backend (Go, stdlib only)
└── client/
    └── lib/
        ├── main.dart            app entry, Material 3 + dynamic color
        ├── models/models.dart   data classes for the server's JSON
        ├── services/            API client + saved session
        ├── screens/             server setup, auth, chat list, chat
        └── widgets/             message bubble
```

## Protocol summary

All JSON over HTTP. Auth via `Authorization: Bearer <token>`.

| Method + path | Purpose |
|---|---|
| `POST /api/register` | create account `{username, password, display_name}` → `{token, ...}` |
| `POST /api/login` | sign in → `{token, ...}` |
| `POST /api/logout` | invalidate token |
| `GET /api/health` | server status |
| `GET /api/conversations` | chat list with last message |
| `POST /api/conversations` | open/reuse direct chat by `{username}` → `{id}` |
| `GET /api/messages?conversation_id=&after=` | fetch messages (new ones only with `after`) |
| `POST /api/messages` | send `{conversation_id, content}` |

Security: PBKDF2-hashed passwords, random bearer tokens, membership checks
on every conversation/message access.
