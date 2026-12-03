#!/usr/bin/env python3
"""Convert a tmux `capture-pane -e` dump into an HTML terminal snippet.

Used to make the README screenshots and the website's terminal mockups from
real vidlet output. Block characters (▀ ▄ █) are drawn as CSS gradients so
thumbnails and the logo render as crisp cells regardless of font metrics.

usage: ansi2html.py input.ans [--fragment] > out.html
"""
import html
import re
import sys

PALETTE16 = ["#000000", "#cd3131", "#0dbc79", "#e5e510", "#2472c8", "#bc3fbc", "#11a8cd", "#e5e5e5",
             "#666666", "#f14c4c", "#23d18b", "#f5f543", "#3b8eea", "#d670d6", "#29b8db", "#ffffff"]


def xterm256(n):
    if n < 16:
        return PALETTE16[n]
    if n < 232:
        n -= 16
        steps = [0, 95, 135, 175, 215, 255]
        return "#%02x%02x%02x" % (steps[n // 36], steps[(n // 6) % 6], steps[n % 6])
    v = 8 + (n - 232) * 10
    return "#%02x%02x%02x" % (v, v, v)


SGR = re.compile(r"\x1b\[([0-9;:]*)m")
OTHER = re.compile(r"\x1b\[[0-9;?]*[A-Za-ln-z]|\x1b\][^\x07]*\x07|\x1b_[^\x1b]*\x1b\\")


def parse_color(params, i):
    mode = params[i + 1] if i + 1 < len(params) else None
    if mode == 2 and i + 4 < len(params):
        return "#%02x%02x%02x" % tuple(params[i + 2:i + 5]), i + 5
    if mode == 5 and i + 2 < len(params):
        return xterm256(params[i + 2]), i + 3
    return None, i + 1


def convert_line(line, default_fg):
    st = {"fg": None, "bg": None, "bold": False, "dim": False, "italic": False, "ul": False, "rev": False}
    out = []
    pos = 0
    line = OTHER.sub("", line)
    for m in list(SGR.finditer(line)) + [None]:
        text = line[pos:m.start()] if m else line[pos:]
        if text:
            out.append(render(text, dict(st), default_fg))
        if not m:
            break
        pos = m.end()
        params = [int(p) if p.isdigit() else 0 for p in re.split(r"[;:]", m.group(1) or "0")]
        i = 0
        while i < len(params):
            p = params[i]
            if p == 0:
                st.update(fg=None, bg=None, bold=False, dim=False, italic=False, ul=False, rev=False)
            elif p == 1:
                st["bold"] = True
            elif p == 2:
                st["dim"] = True
            elif p == 3:
                st["italic"] = True
            elif p == 4:
                st["ul"] = True
            elif p == 7:
                st["rev"] = True
            elif p == 22:
                st["bold"] = st["dim"] = False
            elif p == 23:
                st["italic"] = False
            elif p == 24:
                st["ul"] = False
            elif p == 27:
                st["rev"] = False
            elif 30 <= p <= 37:
                st["fg"] = PALETTE16[p - 30]
            elif 90 <= p <= 97:
                st["fg"] = PALETTE16[p - 90 + 8]
            elif 40 <= p <= 47:
                st["bg"] = PALETTE16[p - 40]
            elif 100 <= p <= 107:
                st["bg"] = PALETTE16[p - 100 + 8]
            elif p == 39:
                st["fg"] = None
            elif p == 49:
                st["bg"] = None
            elif p in (38, 48):
                c, i = parse_color(params, i)
                st["fg" if p == 38 else "bg"] = c
                continue
            i += 1
    return "".join(out)


def render(text, st, default_fg):
    fg, bg = st["fg"], st["bg"]
    if st["rev"]:
        fg, bg = (bg or "var(--term-bg)"), (fg or default_fg)
    css = []
    if fg:
        css.append("color:" + fg)
    if st["bold"]:
        css.append("font-weight:700")
    if st["dim"]:
        css.append("opacity:.6")
    if st["italic"]:
        css.append("font-style:italic")
    if st["ul"]:
        css.append("text-decoration:underline")

    # Split block characters into gradient cells.
    parts = []
    buf = ""
    for ch in text:
        if ch in "▀▄█":
            if buf:
                parts.append(("t", buf))
                buf = ""
            parts.append(("b", ch))
        else:
            buf += ch
    if buf:
        parts.append(("t", buf))

    html_parts = []
    for kind, s in parts:
        if kind == "t":
            style = list(css)
            if bg:
                style.append("background:" + bg)
            attr = f' style="{";".join(style)}"' if style else ""
            html_parts.append(f"<span{attr}>{html.escape(s)}</span>")
        else:
            top = fg or default_fg
            bot = bg or "transparent"
            if s == "▀":
                grad = f"linear-gradient({top} 50%,{bot} 50%)"
            elif s == "▄":
                grad = f"linear-gradient({bg or 'transparent'} 50%,{top} 50%)"
            else:
                grad = top
            html_parts.append(f'<span class="blk" style="background:{grad}"></span>')
    return "".join(html_parts)


def main():
    path = sys.argv[1]
    fragment = "--fragment" in sys.argv
    lines = open(path, encoding="utf-8").read().rstrip("\n").split("\n")
    body = "".join(f'<div class="ln">{convert_line(l, "#ECECF1") or "&#8203;"}</div>' for l in lines)
    term = f'<pre class="term">{body}</pre>'
    if fragment:
        print(term)
        return
    print(f"""<!doctype html><html><head><meta charset="utf-8"><style>
:root {{ --term-bg:#0B0B10; }}
html,body {{ margin:0; background:transparent; }}
.win {{ display:inline-block; margin:28px; border-radius:14px; background:var(--term-bg);
  box-shadow:0 30px 80px rgba(0,0,0,.55), 0 0 0 1px rgba(255,255,255,.06); overflow:hidden; }}
.bar {{ height:34px; display:flex; align-items:center; gap:8px; padding:0 14px; }}
.bar i {{ width:12px; height:12px; border-radius:50%; display:block; }}
{TERM_CSS}
</style></head><body><div class="win"><div class="bar"><i style="background:#ff5f57"></i><i style="background:#febc2e"></i><i style="background:#28c840"></i></div>{term}</div></body></html>""")


TERM_CSS = """
.term { margin:0; padding:6px 22px 22px; color:#ECECF1; font:14px/18px "SF Mono","JetBrains Mono",Menlo,ui-monospace,monospace;
  font-variant-ligatures:none; white-space:pre; }
.term .ln { height:18px; }
.term .blk { display:inline-block; width:1ch; height:18px; vertical-align:top; }
"""

if __name__ == "__main__":
    main()
