#!/usr/bin/env bash
# Собирает «Garage Season.app» с иконкой — запуск игры двойным кликом из Finder.
set -e
cd "$(dirname "$0")"
APP="Garage Season.app"
ICONSET=$(mktemp -d)/AppIcon.iconset
mkdir -p "$ICONSET"
for s in 16 32 128 256 512; do
  sips -z $s $s icon_1024.png --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
  d=$((s*2))
  sips -z $d $d icon_1024.png --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o AppIcon.icns
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp AppIcon.icns "$APP/Contents/Resources/AppIcon.icns"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Garage Season</string>
  <key>CFBundleDisplayName</key><string>Garage Season</string>
  <key>CFBundleIdentifier</key><string>local.garage-season</string>
  <key>CFBundleExecutable</key><string>garage-season</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>1.0</string>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST
cat > "$APP/Contents/MacOS/garage-season" <<'SH'
#!/usr/bin/env bash
# Запускает игру из папки проекта (приложение лежит в ней же): пересобирает и стартует.
export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin:$PATH"
DIR="$(cd "$(dirname "$0")/../../.." && pwd)"
cd "$DIR"
exec ./play.sh
SH
chmod +x "$APP/Contents/MacOS/garage-season"
touch "$APP"
echo "Готово: $APP"
