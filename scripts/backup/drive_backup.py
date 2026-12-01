#!/usr/bin/env python3
"""Upload an encrypted Feather backup into the Google Drive backup folder.

    drive_backup.py <file.enc> <YYYYMMDD-HHMM>

Writes into rotating slots instead of adding a new file every hour, because
contributors on a shared drive cannot delete files:
  feather-mariadb-hour-HH.sql.gz.enc  (24 slots, overwritten every day)
  feather-mariadb-day-DD.sql.gz.enc   (31 slots, written by the 00:xx run)
Each upload also records the backup time in the file description.

Uses only the Python standard library. The OAuth token (scope drive.file:
this app can only see the files it created) is read from
~/.secrets/drive_token.json and is never printed. Slot file ids are kept in
~/backup/drive_slots.json.
"""
import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request

FOLDER = os.environ.get("FEATHER_BACKUP_DRIVE_FOLDER", "1x6EccUBDgLUGZiZUJgqk525B-LJGO1mc")
TOKEN_FILE = os.path.expanduser("~/.secrets/drive_token.json")
STATE_FILE = os.path.expanduser("~/backup/drive_slots.json")
API = "https://www.googleapis.com"


def access_token():
    t = json.load(open(TOKEN_FILE))
    body = urllib.parse.urlencode({
        "client_id": t["client_id"], "client_secret": t["client_secret"],
        "refresh_token": t["refresh_token"], "grant_type": "refresh_token",
    }).encode()
    with urllib.request.urlopen(urllib.request.Request(t["token_uri"], data=body), timeout=60) as r:
        return json.load(r)["access_token"]


def request(method, url, token, data=None, headers=None):
    req = urllib.request.Request(url, data=data, method=method)
    req.add_header("Authorization", "Bearer " + token)
    for k, v in (headers or {}).items():
        req.add_header(k, v)
    try:
        with urllib.request.urlopen(req, timeout=300) as r:
            raw = r.read()
            return r.status, (json.loads(raw) if raw else {}), r.headers
    except urllib.error.HTTPError as e:
        return e.code, {"error": e.read().decode("utf-8", "replace")[:300]}, e.headers


def upload(token, path, name, description, file_id=None):
    """Resumable upload; creates the file in FOLDER, or replaces file_id's content."""
    meta = {"name": name, "description": description}
    if file_id:
        url = f"{API}/upload/drive/v3/files/{file_id}?uploadType=resumable&supportsAllDrives=true"
        method = "PATCH"
    else:
        meta["parents"] = [FOLDER]
        url = f"{API}/upload/drive/v3/files?uploadType=resumable&supportsAllDrives=true"
        method = "POST"
    size = os.path.getsize(path)
    status, body, headers = request(method, url, token, json.dumps(meta).encode(), {
        "Content-Type": "application/json; charset=UTF-8",
        "X-Upload-Content-Type": "application/octet-stream",
        "X-Upload-Content-Length": str(size),
    })
    if status != 200:
        return status, body
    session = headers["Location"]
    with open(path, "rb") as f:
        data = f.read()
    status, body, _ = request("PUT", session, token, data, {"Content-Type": "application/octet-stream"})
    return status, body


def main():
    path, stamp = sys.argv[1], sys.argv[2]          # stamp: YYYYMMDD-HHMM (UTC)
    hour, day = stamp[9:11], stamp[6:8]
    slots = [f"feather-mariadb-hour-{hour}.sql.gz.enc"]
    if hour == "00":
        slots.append(f"feather-mariadb-day-{day}.sql.gz.enc")

    state = {}
    if os.path.exists(STATE_FILE):
        state = json.load(open(STATE_FILE))
    token = access_token()
    description = f"Feather MariaDB backup taken {stamp} UTC (AES-256, key on Toolforge)"
    failed = False
    for name in slots:
        status, body = upload(token, path, name, description, state.get(name))
        if status == 404 and state.get(name):          # slot file was removed: create it again
            status, body = upload(token, path, name, description, None)
        if status in (200, 201) and body.get("id"):
            state[name] = body["id"]
            print(f"[drive] uploaded {name} ({os.path.getsize(path)} bytes, id {body['id']})")
        else:
            failed = True
            print(f"[drive] ERROR uploading {name}: HTTP {status} {body.get('error', '')[:200]}")
    tmp = STATE_FILE + ".tmp"
    with open(tmp, "w") as f:
        json.dump(state, f, indent=1)
    os.replace(tmp, STATE_FILE)
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
