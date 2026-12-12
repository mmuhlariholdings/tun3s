#!/usr/bin/env python3
"""Generate the website's vector art deterministically (no dependencies).

    python3 tools/siteart/gen.py

Writes website/art/contours.svg and website/art/surface.svg, and refreshes the
inline boost gauge between the GAUGE markers in website/index.html. All shapes
come from the same synthetic "boost map" function as the hero heatmap; nothing
is traced from real calibration data or from anyone else's artwork.
"""

import math
import os
import re

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
ART = os.path.join(ROOT, "website", "art")

# Thermal palette (ADR-0009), blue → cyan → green → yellow → red.
STOPS = [(38, 70, 200), (20, 160, 200), (40, 175, 90), (235, 205, 40), (220, 50, 40)]


def thermal(t):
    t = max(0.0, min(1.0, t)) * (len(STOPS) - 1)
    i = min(int(t), len(STOPS) - 2)
    f = t - i
    a, b = STOPS[i], STOPS[i + 1]
    return "#%02x%02x%02x" % tuple(round(a[k] + (b[k] - a[k]) * f) for k in range(3))


def smoothstep(a, b, x):
    t = min(1.0, max(0.0, (x - a) / (b - a)))
    return t * t * (3 - 2 * t)


def boost(u, v):
    """Synthetic boost-target surface; u = load 0..1, v = rpm 0..1."""
    spool = smoothstep(0.05, 0.55, v)
    taper = 1 - 0.35 * smoothstep(0.7, 1.0, v)
    return (u ** 1.25) * spool * taper


def field(x, y):
    """Terrain for the contour background: the boost map plus soft hills."""
    h = 1.4 * boost(x, y)
    h += 0.35 * math.exp(-((x - 0.18) ** 2 + (y - 0.72) ** 2) / 0.02)
    h += 0.25 * math.exp(-((x - 0.82) ** 2 + (y - 0.18) ** 2) / 0.035)
    h += 0.06 * math.sin(9 * x + 2 * y) * math.cos(7 * y - x)
    return h


def write(name, svg):
    path = os.path.join(ART, name)
    with open(path, "w") as f:
        f.write(svg)
    print(f"wrote {os.path.relpath(path, ROOT)} ({len(svg) // 1024} KiB)")


# ---------------------------------------------------------------- contours
def marching_squares(nx, ny, f, level):
    """Return line segments where f crosses level on an nx×ny grid over 0..1."""
    vals = [[f(i / (nx - 1), j / (ny - 1)) for i in range(nx)] for j in range(ny)]
    segs = []

    def interp(p1, p2, v1, v2):
        t = (level - v1) / (v2 - v1) if v2 != v1 else 0.5
        return (p1[0] + t * (p2[0] - p1[0]), p1[1] + t * (p2[1] - p1[1]))

    for j in range(ny - 1):
        for i in range(nx - 1):
            corners = [(i, j), (i + 1, j), (i + 1, j + 1), (i, j + 1)]
            v = [vals[c[1]][c[0]] for c in corners]
            idx = sum(1 << k for k in range(4) if v[k] > level)
            if idx in (0, 15):
                continue
            edges = []
            for k in range(4):
                a, b = k, (k + 1) % 4
                if (v[a] > level) != (v[b] > level):
                    edges.append(interp(corners[a], corners[b], v[a], v[b]))
            if len(edges) == 2:
                segs.append((edges[0], edges[1]))
            elif len(edges) == 4:
                segs.append((edges[0], edges[1]))
                segs.append((edges[2], edges[3]))
    return segs


def join(segs):
    """Join segments into polylines by shared endpoints."""
    key = lambda p: (round(p[0], 4), round(p[1], 4))
    ends = {}
    for s in segs:
        for p in s:
            ends.setdefault(key(p), []).append(s)
    used, lines = set(), []
    for s in segs:
        if id(s) in used:
            continue
        used.add(id(s))
        line = [s[0], s[1]]
        for forward in (True, False):
            while True:
                tip = line[-1] if forward else line[0]
                nxt = next((t for t in ends.get(key(tip), []) if id(t) not in used), None)
                if not nxt:
                    break
                used.add(id(nxt))
                other = nxt[1] if key(nxt[0]) == key(tip) else nxt[0]
                if forward:
                    line.append(other)
                else:
                    line.insert(0, other)
        lines.append(line)
    return lines


def contours():
    w, h, nx, ny = 1600, 1000, 120, 76
    levels = 22
    lo, hi = -0.1, 1.55
    paths = []
    for n in range(1, levels):
        level = lo + (hi - lo) * n / levels
        t = n / levels
        d = []
        for line in join(marching_squares(nx, ny, field, level)):
            if len(line) < 4:
                continue
            pts = [(p[0] / (nx - 1) * w, (1 - p[1] / (ny - 1)) * h) for p in line]
            d.append("M" + " ".join("%.1f %.1f" % p for p in pts))
        if d:
            major = n % 5 == 0
            paths.append(
                '<path d="%s" stroke="%s" stroke-opacity="%.2f" stroke-width="%s"/>'
                % (" ".join(d), thermal(t), 0.55 if major else 0.28, "1.4" if major else "0.8")
            )
    write(
        "contours.svg",
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" preserveAspectRatio="xMidYMid slice" fill="none" stroke-linejoin="round" stroke-linecap="round">%s</svg>\n'
        % (w, h, "".join(paths)),
    )


# ---------------------------------------------------------------- surface
def surface():
    n = 18
    w, h = 900, 620
    cx, cy, sx, sy, sz = 450, 215, 24, 12, 190
    ang = math.radians(30)

    def proj(i, j, z):
        x = (i - j) * math.cos(ang) * sx
        y = (i + j) * math.sin(ang) * sx * (sy / sx) * 2
        return (cx + x, cy + y - z * sz)

    # Peak towards the back, so the slope never hides behind itself.
    z = [[boost(1 - i / (n - 1), 1 - j / (n - 1)) for i in range(n)] for j in range(n)]
    zmax = max(max(r) for r in z)
    quads = []
    for j in range(n - 1):
        for i in range(n - 1):
            zs = [z[j][i], z[j][i + 1], z[j + 1][i + 1], z[j + 1][i]]
            pts = [proj(i, j, zs[0]), proj(i + 1, j, zs[1]), proj(i + 1, j + 1, zs[2]), proj(i, j + 1, zs[3])]
            depth = i + j
            quads.append((depth, pts, sum(zs) / 4 / zmax))
    quads.sort(key=lambda q: q[0])  # painter's algorithm: back to front
    out = []
    # floor grid
    for k in range(n):
        a, b = proj(k, 0, 0), proj(k, n - 1, 0)
        c, d = proj(0, k, 0), proj(n - 1, k, 0)
        out.append('<path d="M%.1f %.1fL%.1f %.1fM%.1f %.1fL%.1f %.1f" stroke="#2a3140" stroke-width="0.7"/>' % (*a, *b, *c, *d))
    for _, pts, t in quads:
        col = thermal(t)
        out.append(
            '<path d="M%s Z" fill="#0d1016" stroke="%s" stroke-width="1.1"/>'
            % (" L".join("%.1f %.1f" % p for p in pts), col)
        )
    write(
        "surface.svg",
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" fill="none" stroke-linejoin="round">%s</svg>\n'
        % (w, h, "".join(out)),
    )


# ---------------------------------------------------------------- gauge
def gauge():
    """Boost gauge, -1..2 bar. Inline in index.html so it uses the site font."""
    r, cx, cy = 150, 170, 170
    a0, a1 = 135, 405  # degrees, clockwise from +x

    def pt(deg, rad):
        t = math.radians(deg)
        return cx + rad * math.cos(t), cy + rad * math.sin(t)

    def arc(d0, d1, rad):
        x0, y0 = pt(d0, rad)
        x1, y1 = pt(d1, rad)
        large = 1 if d1 - d0 > 180 else 0
        return "M%.1f %.1f A%d %d 0 %d 1 %.1f %.1f" % (x0, y0, rad, rad, large, x1, y1)

    parts = [
        '<circle cx="%d" cy="%d" r="%d" class="g-face"/>' % (cx, cy, r + 14),
        '<path d="%s" class="g-track"/>' % arc(a0, a1, r - 6),
        '<path d="%s" class="g-red"/>' % arc(a0 + (a1 - a0) * 0.8, a1, r - 6),
    ]
    for k in range(31):
        deg = a0 + (a1 - a0) * k / 30
        major = k % 5 == 0
        x0, y0 = pt(deg, r - (24 if major else 16))
        x1, y1 = pt(deg, r - 10)
        parts.append('<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" class="%s"/>' % (x0, y0, x1, y1, "g-maj" if major else "g-min"))
        if major:
            tx, ty = pt(deg, r - 44)
            parts.append('<text x="%.1f" y="%.1f" class="g-num">%s</text>' % (tx, ty + 5, "%g" % (-1 + 3 * k / 30)))
    parts += [
        '<text x="%d" y="%d" class="g-lbl">BOOST</text>' % (cx, cy - 52),
        '<text x="%d" y="%d" class="g-unit">bar</text>' % (cx, cy - 34),
        '<g class="g-needle" id="needle" style="transform-origin:%dpx %dpx"><path d="M%d %d L%d %d L%d %d Z"/></g>'
        % (cx, cy, cx - 22, cy - 3.5, cx + r - 28, cy, cx - 22, cy + 3.5),
        '<circle cx="%d" cy="%d" r="9" class="g-hub"/>' % (cx, cy),
    ]
    svg = '<svg class="gauge" viewBox="0 0 340 340" aria-hidden="true">%s</svg>' % "".join(parts)
    idx = os.path.join(ROOT, "website", "index.html")
    html = open(idx).read()
    new, count = re.subn(r"<!--GAUGE-->.*?<!--/GAUGE-->", "<!--GAUGE-->" + svg + "<!--/GAUGE-->", html, flags=re.S)
    if count:
        open(idx, "w").write(new)
        print("updated gauge in website/index.html")


if __name__ == "__main__":
    os.makedirs(ART, exist_ok=True)
    contours()
    surface()
    gauge()
