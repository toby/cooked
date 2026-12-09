#!/usr/bin/env bash
# Record cooked's demo: a made-up portfolio taken through every screen,
# with captions underneath. Writes demo/out/cooked-demo.mp4.
#
# Needs vhs, ffmpeg built with libass, and the Inter and SauceCodePro Nerd
# Font Mono fonts. The data is live, so record while the market is open.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=$here/out
mkdir -p "$out"
(cd "$here/.." && go build -o "$out/cooked" .)

# What vhs runs out of sight before the take: a fresh copy of the
# portfolio, and this build of cooked first on the path.
cat >"$out/setup.sh" <<EOF
rm -rf "$out/home" && mkdir -p "$out/home/cooked" && cp "$here/portfolio.json" "$out/home/cooked/cooked.json"
export XDG_CONFIG_HOME="$out/home" COLORTERM=truecolor PATH="$out:\$PATH"
alias cooked='cooked --theme dark'
PS1='\[\e[38;2;224;164;58m\]❯\[\e[0m\] '
clear
EOF

python3 "$here/build.py" "$out"
(cd "$out" && vhs demo.tape)
python3 "$here/render.py" "$out" "$out/cooked-demo.mp4"
