#!/usr/bin/env python3
"""Put the captions under the recording: a band below the terminal in
cooked's own colours, the keys in saffron mono, what they do in Inter.

usage: render.py DIR OUT.mp4
"""
import json
import subprocess
import sys

d, out = sys.argv[1], sys.argv[2]
cues = json.load(open(f"{d}/cues.json"))
dur = float(subprocess.check_output(
    ["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", f"{d}/raw.mp4"]))
scale = dur / (cues["total"] / 1000)  # vhs runs a touch faster or slower than the script


def ts(sec):
    sec = max(sec, 0)
    h, rem = divmod(sec, 3600)
    m, s = divmod(rem, 60)
    return f"{int(h)}:{int(m):02d}:{s:05.2f}"


FLOUR, SAFFRON = "&HD5E5EC&", "&H3AA4E0&"
lines = [
    "[Script Info]", "ScriptType: v4.00+", "PlayResX: 1920", "PlayResY: 1080", "WrapStyle: 2", "",
    "[V4+ Styles]",
    "Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, "
    "Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, "
    "MarginR, MarginV, Encoding",
    f"Style: Cap,Inter Medium,29,{FLOUR},{FLOUR},&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,0,0,4,48,48,0,1",
    "",
    "[Events]",
    "Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text",
]
for c in cues["cues"]:
    a = c["start"] / 1000 * scale
    b = c["end"] / 1000 * scale
    text = r"{\an4\pos(48,1041)\fad(160,160)}"
    if c["keys"]:
        text += r"{\fnSauceCodePro Nerd Font Mono\fs32\b1\c" + SAFFRON + "}" + c["keys"] + r"{\r}" + r"\h\h\h"
    text += c["words"].replace("'", "’")
    lines.append(f"Dialogue: 0,{ts(a)},{ts(b)},Cap,,0,0,0,,{text}")
open(f"{d}/captions.ass", "w").write("\n".join(lines) + "\n")

# vhs converts its frames with the bt601 matrix and tags nothing, so
# players guess, and most guess bt709 for HD: the reds and greens shift.
# Read it as bt601 and write it as bt709, tagged.
vf = (
    "scale=in_color_matrix=bt601:in_range=tv:out_color_matrix=bt709:out_range=tv,"
    "pad=1920:1080:0:0:black,"
    "drawbox=x=0:y=1000:w=1920:h=1:color=0x38342f:t=fill,"
    f"ass={d}/captions.ass,"
    "format=yuv420p,"
    "setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"
)
subprocess.run(["ffmpeg", "-v", "error", "-y", "-i", f"{d}/raw.mp4", "-vf", vf,
                "-c:v", "libx264", "-preset", "slow", "-crf", "16", "-tune", "animation",
                "-movflags", "+faststart", "-an", out], check=True)
print(out, f"{dur:.1f}s, captions stretched by {scale:.4f}")
