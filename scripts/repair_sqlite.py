#!/usr/bin/env python3
"""
Rebuild a corrupt Feather SQLite database into a fresh, verified file.

Usage (stop the webservice first, so nothing writes while this runs):

    python3 scripts/repair_sqlite.py /data/project/feather/feather.db /data/project/feather/feather-repaired.db

What it does:
  1. Copies SRC with its -wal/-shm files and folds them into one snapshot
     (pending WAL content included), then runs PRAGMA integrity_check on it.
  2. Creates OUT with the same schema (tables first, indexes/triggers/views
     last) and copies every table row by row through the table B-tree, never
     through an index. If a table page is damaged, rows the full scan could
     not reach are fetched one rowid at a time; rows that still cannot be
     read are listed as lost.
  3. Restores AUTOINCREMENT counters, runs integrity_check on OUT and
     compares row counts per table.

It never modifies SRC. Exit code 0 only when OUT passes integrity_check.
Standard library only (runs on the Toolforge bastion's python3).
"""
import os
import sqlite3
import sys
import time

CHUNK = 500


def log(msg):
    print(msg, flush=True)


def snapshot(src, dst):
    """Copy SRC and its -wal/-shm byte for byte, then fold them into one
    file with the backup API. SRC itself is never opened, so it cannot be
    checkpointed or otherwise changed."""
    import shutil
    raw = dst + ".raw"
    for suffix in ("", "-wal", "-shm"):
        for p in (dst + suffix, raw + suffix):
            if os.path.exists(p):
                os.remove(p)
        if os.path.exists(src + suffix):
            shutil.copy2(src + suffix, raw + suffix)
    s = sqlite3.connect(raw)
    d = sqlite3.connect(dst)
    s.backup(d)
    d.close()
    s.close()
    for suffix in ("", "-wal", "-shm"):
        if os.path.exists(raw + suffix):
            os.remove(raw + suffix)


def integrity(conn, limit=40):
    try:
        rows = [r[0] for r in conn.execute(f"PRAGMA integrity_check({limit})")]
    except sqlite3.DatabaseError as e:
        rows = [f"integrity_check itself failed: {e}"]
    return rows


def quote(name):
    return '"' + name.replace('"', '""') + '"'


def table_columns(conn, table):
    return [r[1] for r in conn.execute(f"PRAGMA table_info({quote(table)})")]


def read_table(conn, table):
    """Return ({rowid: row_tuple}, [unreadable rowids], note)."""
    cols = table_columns(conn, table)
    select = "SELECT rowid, " + ", ".join(quote(c) for c in cols) + f" FROM {quote(table)}"
    rows, note = {}, "full scan ok"
    try:
        dups = []
        for r in conn.execute(select):
            if r[0] in rows and rows[r[0]] != r[1:]:
                dups.append(r[0])
            rows[r[0]] = r[1:]  # a damaged page can hold a stale and a newer copy; the later one wins
        if dups:
            note = f"rowids seen twice with different content, kept the later copy: {sorted(set(dups))[:20]}"
        return rows, [], note
    except sqlite3.DatabaseError as e:
        note = f"full scan stopped after {len(rows)} rows ({e}); falling back to rowid lookups"

    # Fallback: probe every rowid up to the highest one we can learn.
    hi = max(rows) if rows else 0
    for q in (f"SELECT max(rowid) FROM {quote(table)}", "SELECT seq FROM sqlite_sequence WHERE name = ?"):
        try:
            v = conn.execute(q, (table,) if "?" in q else ()).fetchone()
            if v and v[0]:
                hi = max(hi, int(v[0]))
        except sqlite3.DatabaseError:
            pass
    lost = []

    def fetch_range(a, b):
        try:
            got = conn.execute(select + " WHERE rowid BETWEEN ? AND ?", (a, b)).fetchall()
            for r in got:
                rows.setdefault(r[0], r[1:])
            return True
        except sqlite3.DatabaseError:
            return False

    a = 1
    while a <= hi:
        b = min(a + CHUNK - 1, hi)
        if not fetch_range(a, b):
            for rid in range(a, b + 1):
                if rid in rows:
                    continue
                try:
                    r = conn.execute(select + " WHERE rowid = ?", (rid,)).fetchone()
                    if r:
                        rows[rid] = r[1:]
                except sqlite3.DatabaseError:
                    lost.append(rid)
        a = b + 1
    return rows, lost, note


def main():
    if len(sys.argv) != 3:
        print(__doc__)
        return 2
    src, out = sys.argv[1], sys.argv[2]
    if not os.path.exists(src):
        log(f"source not found: {src}")
        return 2
    if os.path.abspath(src) == os.path.abspath(out):
        log("OUT must be a different file than SRC")
        return 2
    for p in (out, out + "-wal", out + "-shm", out + "-journal"):
        if os.path.exists(p):
            os.remove(p)

    snap = out + ".snapshot"
    log(f"[1/4] Snapshot {src} -> {snap}")
    snapshot(src, snap)
    old = sqlite3.connect(snap)
    report = integrity(old)
    log("      integrity_check on snapshot: " + ("ok" if report == ["ok"] else f"{len(report)} problem line(s)"))
    for line in report[:15]:
        if line != "ok":
            log("        " + line)

    schema = old.execute(
        "SELECT type, name, tbl_name, sql FROM sqlite_master WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite_%'"
    ).fetchall()
    tables = [s for s in schema if s[0] == "table"]
    later = [s for s in schema if s[0] in ("index", "trigger", "view")]

    log(f"[2/4] Rebuilding {len(tables)} tables into {out}")
    new = sqlite3.connect(out)
    new.execute("PRAGMA foreign_keys = OFF")
    for _, name, _, sql in tables:
        new.execute(sql)

    summary = []
    total_lost = 0
    for _, name, _, _ in tables:
        rows, lost, note = read_table(old, name)
        cols = table_columns(old, name)
        ins = f"INSERT INTO {quote(name)} (rowid, " + ", ".join(quote(c) for c in cols) + ") VALUES (" + ", ".join(["?"] * (len(cols) + 1)) + ")"
        with new:
            for rid in sorted(rows):
                new.execute(ins, (rid,) + tuple(rows[rid]))
        total_lost += len(lost)
        summary.append((name, len(rows), lost, note))
        flag = "" if note == "full scan ok" else f"  [{note}]"
        log(f"      {name}: {len(rows)} rows" + (f", LOST {len(lost)}: {lost[:50]}" if lost else "") + flag)

    log(f"[3/4] Recreating {len(later)} indexes/triggers/views and AUTOINCREMENT counters")
    for kind, name, _, sql in later:
        try:
            new.execute(sql)
        except sqlite3.DatabaseError as e:
            log(f"      WARNING could not create {kind} {name}: {e}")
    try:
        seqs = old.execute("SELECT name, seq FROM sqlite_sequence").fetchall()
    except sqlite3.DatabaseError:
        seqs = []
    with new:
        for name, seq in seqs:
            try:
                cur = new.execute("SELECT seq FROM sqlite_sequence WHERE name = ?", (name,)).fetchone()
                if cur is None:
                    new.execute("INSERT INTO sqlite_sequence (name, seq) VALUES (?, ?)", (name, seq))
                elif (cur[0] or 0) < seq:
                    new.execute("UPDATE sqlite_sequence SET seq = ? WHERE name = ?", (seq, name))
            except sqlite3.DatabaseError:
                pass
    new.commit()

    log("[4/4] Verifying the rebuilt database")
    check = integrity(new)
    ok = check == ["ok"]
    log("      integrity_check on rebuilt file: " + ("ok" if ok else "FAILED"))
    for line in check[:15]:
        if line != "ok":
            log("        " + line)
    for name, n, lost, _ in summary:
        got = new.execute(f"SELECT count(*) FROM {quote(name)}").fetchone()[0]
        if got != n:
            ok = False
            log(f"      row count mismatch in {name}: copied {n}, found {got}")
    new.close()
    old.close()
    os.remove(snap)

    log("")
    if ok:
        log(f"REBUILT OK -> {out}  (rows lost: {total_lost})")
        if total_lost:
            log("Lost rows are listed above. Lost talk_page_jobs rows are re-created by the")
            log("organizer's 'Enqueue missing' button; tell the maintainers about any other table.")
        return 0
    log("REBUILD FAILED VERIFICATION - do not swap this file in.")
    return 1


if __name__ == "__main__":
    t0 = time.time()
    code = main()
    log(f"(finished in {time.time() - t0:.1f}s)")
    sys.exit(code)
