#!/usr/bin/env python3
"""Records a test flight: every 10 s, what autoortho has on disk and what
X-Plane uses, to Output/autoOr-simg-record.csv. Waits for X-Plane, stops
when it closes. Only reads. Usage: record.py "<X-Plane folder>" """
import csv, glob, json, os, re, subprocess, sys, time, urllib.request

XP = sys.argv[1]
STEP = float(os.environ.get("STEP", "10"))
OUT = os.path.join(XP, "Output", "autoOr-simg-record.csv")


def pid_of(name):
    for p in glob.glob("/proc/[0-9]*/comm"):
        d = os.path.dirname(p)
        try:
            exe = os.readlink(d + "/exe")
        except OSError:
            continue
        if os.path.basename(exe) == name:
            return int(os.path.basename(d))


def rss_mb(pid):
    try:
        m = re.search(r"VmRSS:\s+(\d+)", open(f"/proc/{pid}/status").read())
        return int(m.group(1)) // 1024 if m else 0
    except OSError:
        return 0


def gpu_mb():
    try:
        return int(subprocess.run(["nvidia-smi", "--query-gpu=memory.used", "--format=csv,noheader,nounits"],
                                  capture_output=True, text=True, timeout=5).stdout.split()[0])
    except Exception:
        return 0


def open_files(pid):
    """Scenery files X-Plane holds open or mapped (a leak would show here)."""
    n = 0
    try:
        for fd in os.listdir(f"/proc/{pid}/fd"):
            try:
                n += "z_xp_live" in os.readlink(f"/proc/{pid}/fd/{fd}")
            except OSError:
                pass
    except OSError:
        pass
    return n


def main():
    while not pid_of("X-Plane-x86_64"):
        time.sleep(3)
    known = None
    with open(OUT, "w", newline="") as f:
        w = csv.writer(f)
        w.writerow("clock lat lon alt_ft gs_kt connected ready queued building failed dsf_on_disk dsf_added dsf_removed "
                   "tex_queued tex_low tex_full tex_built far_needed far_built scenery_mb cache_mb freed_mb gpu_mb "
                   "xplane_mb xplane_open_files autoortho_mb".split())
        misses = 0
        while misses < 3:
            xp = pid_of("X-Plane-x86_64")
            misses = 0 if xp else misses + 1
            if not xp:
                time.sleep(2)
                continue
            try:
                live = json.load(urllib.request.urlopen("http://127.0.0.1:5000/api/state", timeout=5))["live"]
            except Exception:
                live = {}
            t, d, p = live.get("textures") or {}, live.get("disk") or {}, live.get("position") or {}
            st = [s.get("state") for s in live.get("squares") or []]
            dsf = {os.path.basename(x)[:-4] for x in
                   glob.glob(glob.escape(XP) + "/Custom Scenery/z_xp_live/Earth nav data/*/*.dsf")}
            added = sorted(dsf - known) if known is not None else []
            gone = sorted(known - dsf) if known is not None else []
            known = dsf
            ao = pid_of("autoortho")
            w.writerow([time.strftime("%H:%M:%S"), p.get("lat", ""), p.get("lon", ""), round(p.get("alt_ft", 0)),
                        round(p.get("gs_kt", 0)), live.get("xplane_connected", ""), st.count("ready"), st.count("queued"),
                        st.count("building"), st.count("failed"), len(dsf), " ".join(added), " ".join(gone),
                        t.get("queued", ""), t.get("low", ""), t.get("done", ""), t.get("built_session", ""),
                        t.get("far_needed", ""), t.get("far_built", ""), d.get("scenery_bytes", 0) // 2**20,
                        d.get("cache_bytes", 0) // 2**20,
                        (d.get("scenery_freed", 0) + d.get("cache_freed", 0)) // 2**20,
                        gpu_mb(), rss_mb(xp), open_files(xp), rss_mb(ao) if ao else 0])
            f.flush()
            time.sleep(STEP)
    print("X-Plane closed; recording in", OUT)


main()
