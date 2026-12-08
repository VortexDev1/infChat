# Friends Chat — the complete beginner guide

You want a chat app that friends install, with **your own server**. You are
working from **Termux on your phone** and don't have a PC to compile with.
No problem: this project is set up so **GitHub compiles everything for you**
and you only ever download finished files.

```
THE BIG PICTURE

  [friend's phone]          [your phone / VPS]
   Android app  <── internet ──>  friends-chat server  ──> chat_data.json
   (the APK)                      (one small binary)        (all data)
```

- **Client**: `client/` — Flutter + Material 3 (the Google look). GitHub
  builds the APK for you.
- **Server**: `server/` — one Go binary, no dependencies, ~5 MB. Runs on
  Termux today, moves to a VPS later by copying one file.
- Data is stored in a single JSON file next to the server binary — back it
  up by copying that file.

---

## Step 0 — What you need

- Your phone with Termux
- A free GitHub account (github.com)
- ~20 minutes

## Step 1 — Put the project on GitHub

GitHub is not just storage — it will also **build the APK and server
binaries** for you automatically. That is the whole trick.

1. In Termux, install git:
   ```
   pkg update
   pkg install git
   ```
2. Copy this project folder into Termux (e.g. download `friends_chat.zip`,
   unzip it, or use `termux-setup-storage` to reach your Downloads folder).
3. Create an empty repository on github.com called **friends-chat**
   (New repository → Public → do NOT add a README).
4. In Termux, inside the project folder:
   ```
   git init
   git add -A
   git commit -m "first version"
   git branch -M main
   git remote add origin https://github.com/YOUR-USERNAME/friends-chat.git
   git push -u origin main
   ```
   When it asks for a password, GitHub wants a **Personal Access Token**:
   github.com → Settings → Developer settings → Personal access tokens →
   Tokens (classic) → Generate new token → tick the `repo` scope → copy it
   and paste as the password. Save the token somewhere; you'll reuse it.

## Step 2 — Let GitHub build everything

The moment you push, GitHub Actions starts building (see
`.github/workflows/build.yml`). To watch it:

1. Open your repo on github.com → **Actions** tab → click the running build.
2. After ~5-8 minutes it finishes with two green jobs:
   - **server-binaries** artifact:
     `friends-chat-server-linux-amd64` (for a VPS) and
     `friends-chat-server-linux-arm64` (for Termux)
   - **chat-apk** artifact: `app-release.apk` → this is the app your
     friends install
   - **chat-linux-x64**: the Linux desktop app (optional)

Artifacts are ZIP files. Download them from the Actions run page. You can
re-download any time, and every future change you push gets rebuilt
automatically.

## Step 3 — Run the server on Termux (testing)

1. Unzip `server-binaries.zip` and copy
   `friends-chat-server-linux-arm64` to your phone (Termux home, e.g.
   via `termux-setup-storage` then `cp ~/storage/downloads/... .`).
2. In Termux:
   ```
   chmod +x friends-chat-server-linux-arm64
   PORT=8080 ./friends-chat-server-linux-arm64
   ```
   You should see: `friends-chat listening on :8080`.
3. Check it works: open the browser on the same phone and go to
   `http://localhost:8080` — you should see "friends-chat server is
   running". Data is saved to `chat_data.json` in the same folder.
4. Find your phone's WiFi IP (friends on the same WiFi can use this):
   ```
   ifconfig wlan0 | grep 'inet '
   ```
   e.g. `192.168.1.20`. Friends open the app, enter
   `http://192.168.1.20:8080` and register.

Note: this only works while your phone is on and on WiFi. It's perfect for
testing; for real 24/7 use, go to Step 5 (VPS).

## Step 4 — Install and use the app

1. Unzip `chat-apk.zip` → copy `app-release.apk` to a phone → open it →
   Android will ask to allow installing from this source → allow.
2. Open "Friends Chat":
   - **Server address**: the address from step 3
     (e.g. `http://192.168.1.20:8080`) → Connect
   - Register: pick a username (a-z, 0-9, _), a password (6+ chars)
3. Tap **New chat** → enter a friend's username → send a message.
4. On the other phone: register, wait a few seconds, the chat appears in
   the list. Messages refresh every ~2 seconds.

## Step 5 — Deploy the server to a real VPS (24/7)

When you're ready for friends to use it over the internet:

1. Rent a cheap VPS (any Linux; Ubuntu assumed). You get an IP like
   `203.0.113.10` and an SSH command.
2. Upload the amd64 binary and start it:
   ```
   scp friends-chat-server-linux-amd64 root@203.0.113.10:/usr/local/bin/friends-chat-server
   ssh root@203.0.113.10
   friends-chat-server &        # quick test
   curl http://localhost:8080/api/health
   ```
3. Make it a service that survives reboots — create
   `/etc/systemd/system/friends-chat.service`:
   ```ini
   [Unit]
   Description=friends-chat server
   After=network.target

   [Service]
   ExecStart=/usr/local/bin/friends-chat-server
   WorkingDirectory=/var/lib/friends-chat
   Restart=always
   Environment=PORT=8080

   [Install]
   WantedBy=multi-user.target
   ```
   Then:
   ```
   mkdir -p /var/lib/friends-chat
   systemctl daemon-reload
   systemctl enable --now friends-chat
   ```
4. Open the firewall (Ubuntu: `ufw allow 8080`).
5. Friends now use `http://203.0.113.10:8080` in the app.

**Recommended (secure)**: put a domain on it and get automatic HTTPS with
Caddy (2 commands):
```
apt install caddy        # then point chat.example.com -> your VPS IP
caddy reverse-proxy --from chat.example.com --to localhost:8080
```
Friends then enter `https://chat.example.com` — traffic is encrypted.

## How to change the app later

1. Edit the Dart code in `client/lib/` (or the Go code in `server/main.go`).
2. Commit and push:
   ```
   git add -A && git commit -m "what I changed" && git push
   ```
3. GitHub rebuilds; download the new APK/binary from Actions.

## Troubleshooting

| Problem | Fix |
|---|---|
| "Cannot reach server" in the app | Is the server running? Correct address incl. port? Same WiFi for Termux hosting? |
| Termux: friends can't connect even on WiFi | Some routers isolate devices — try phone hotspot instead, or go straight to a VPS |
| App closes when typing the address | Address must include `http://` and the port, e.g. `http://192.168.1.20:8080` |
| Register says "username already taken" | Pick another; usernames are per-server |
| Messages don't arrive | Both devices must point at the **same** server address |
| Lost phone / reinstall | No problem — accounts and messages live on the server; just sign in again |

## What's next (ideas in rough order)

1. Group chats (server part is small; UI similar to direct chats)
2. Push notifications (FCM) — the biggest real-world improvement
3. Images (send as base64 for small ones, or add an upload endpoint)
4. Message delete + edit
5. End-to-end encryption (very advanced — do not attempt until the rest is
   boring to you)
