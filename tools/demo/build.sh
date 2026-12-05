#!/bin/sh
# Builds the static online demo of the web UI into $1 (default _site/demo):
# the UI as shipped, every language, the recording in tools/demo/data.json
# and demo.js, which answers the UI's requests from it. Serve the directory
# as plain files (GitHub Pages publishes it beside the project website).
#
# To record again: run "traffic66 demo -addr 127.0.0.1:9066" with
# TRAFFIC66_PASSWORD set, wait for its first findings (a few minutes), then
#   node tools/demo/record.js http://127.0.0.1:9066 "$TRAFFIC66_PASSWORD" tools/demo/data.json
set -e
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
out=${1:-$root/_site/demo}
rm -rf "$out"; mkdir -p "$out/demo" "$out/manual"
cp -R "$root/internal/web/static/." "$out/"
cp "$here/demo.js" "$here/data.json" "$out/demo/"
cp "$root"/docs/images/*.png "$out/manual/"
# The UI asks the server for its logo and the manual's pictures at
# absolute paths; here they are files beside the page.
for f in "$out/index.html" "$out/app.js" "$out/theme.js"; do
  sed -i.bak -e "s#\([\"'\`]\)/logo#\1logo.svg#g" -e 's#/api/manual/images/#manual/#g' "$f"
  rm -f "$f.bak"
done
sed -i.bak 's#<link rel="stylesheet" href="app.css">#<link rel="stylesheet" href="app.css">\n<script src="demo/demo.js"></script>\n<style>.demo-ribbon{position:sticky;top:0;z-index:100;padding:6px 12px;line-height:16px;text-align:center;font:13px system-ui,sans-serif;background:\#1f6fc5;color:\#fff}.demo-ribbon a{color:\#fff;text-decoration:underline}</style>#' "$out/index.html"
rm -f "$out/index.html.bak"
grep -q 'demo/demo.js' "$out/index.html" || { echo "build.sh: index.html no longer has the stylesheet line the demo script goes after" >&2; exit 1; }
echo "demo built in $out"
