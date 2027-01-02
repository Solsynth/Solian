#!/bin/sh
# Build Solian's iOS app extensions into build/ios/*.appex and the watchOS app
# into build/ios/SolianWatch.app for iuf.json. Usage: ios/build.sh [simulator|device]
#
# The extensions are compiled directly against the iOS SDK with swiftc, as
# IUF builds its own Swift host, so no Xcode project is required. Run this
# before `iuf dev --platform ios` or `iuf build --platform ios`; for a device
# build the provisioning profiles named by iuf.json must allow each
# extension's bundle identifier and capabilities (App Groups).
set -eu

MODE="${1:-simulator}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
IOS="$ROOT/ios"
OUT="${IOS_OUT:-$ROOT/build/ios}"
VERSION="${SOLIAN_IOS_VERSION:-5.0.0}"
BUILD_NUMBER="${SOLIAN_IOS_BUILD:-1}"

case "$MODE" in
  simulator)
    SDK_NAME=iphonesimulator
    TARGET_ARCH=arm64
    ;;
  device)
    SDK_NAME=iphoneos
    TARGET_ARCH=arm64
    ;;
  *)
    echo "usage: $0 [simulator|device]" >&2
    exit 2
    ;;
esac

SDK="$(xcrun --sdk "$SDK_NAME" --show-sdk-path)"
SWIFTC="$(xcrun --sdk "$SDK_NAME" --find swiftc)"
ACTOOL="$(xcrun --sdk "$SDK_NAME" --find actool)"
if [ "$MODE" = simulator ]; then
  TRIPLE="${TARGET_ARCH}-apple-ios17.0-simulator"
else
  TRIPLE="${TARGET_ARCH}-apple-ios17.0"
fi

mkdir -p "$OUT"

compile_extension() {
  name="$1"
  src="$IOS/$name"
  bundle="$OUT/$name.appex"
  shift
  rm -rf "$bundle"
  mkdir -p "$bundle"
  "$SWIFTC" -parse-as-library -emit-executable -application-extension \
    -module-name "$name" \
    -target "$TRIPLE" \
    -sdk "$SDK" \
    -O \
    "$@" \
    "$src"/*.swift \
    -o "$bundle/$name"
  cp "$src/Info.plist" "$bundle/Info.plist"
  plutil -replace CFBundleShortVersionString -string "$VERSION" "$bundle/Info.plist"
  plutil -replace CFBundleVersion -string "$BUILD_NUMBER" "$bundle/Info.plist"
}

# --- WidgetKit widgets and Call Live Activity -------------------------------
WIDGET="$OUT/SolianWidgetExtension.appex"
compile_extension SolianWidgetExtension \
  -framework WidgetKit -framework SwiftUI -framework ActivityKit \
  -framework AppIntents -framework Intents -framework Foundation
WIDGET_SRC="$IOS/SolianWidgetExtension"
if [ -d "$WIDGET_SRC/Assets.xcassets" ]; then
  ASSET_WORK="$ROOT/build/ios-work/SolianWidgetExtension-assets"
  rm -rf "$ASSET_WORK" "$WIDGET/Assets.car"
  mkdir -p "$ASSET_WORK"
  "$ACTOOL" --compile "$WIDGET" --platform "$SDK_NAME" \
    --minimum-deployment-target 17.0 --target-device iphone --target-device ipad \
    --app-icon AppIcon --output-partial-info-plist "$ASSET_WORK/partial.plist" \
    --output-format human-readable-text "$WIDGET_SRC/Assets.xcassets" >/dev/null
fi
for lproj in "$WIDGET_SRC"/*.lproj; do
  [ -d "$lproj" ] && cp -R "$lproj" "$WIDGET/"
done

# --- Notification Service extension -----------------------------------------
compile_extension SolianNotificationService \
  -Xlinker -e -Xlinker _NSExtensionMain \
  -framework UserNotifications -framework Intents -framework ImageIO \
  -framework UniformTypeIdentifiers -framework UIKit -framework Foundation
for sound in SfxMessage.caf SfxNotification.caf SfxCall.wav; do
  cp "$ROOT/assets/ios/sounds/$sound" "$OUT/SolianNotificationService.appex/$sound"
done

# --- Share extension ---------------------------------------------------------
compile_extension SolianShareExtension \
  -Xlinker -e -Xlinker _NSExtensionMain \
  -framework UIKit -framework UniformTypeIdentifiers -framework Intents -framework Foundation

# --- Broadcast upload extension ---------------------------------------------
compile_extension SolianBroadcastExtension \
  -Xlinker -e -Xlinker _NSExtensionMain \
  -framework ReplayKit -framework CoreImage -framework CoreMedia \
  -framework CoreVideo -framework OSLog -framework Foundation

# --- watchOS app -------------------------------------------------------------
WATCH_OUT="$OUT/SolianWatch.app"
if [ "$MODE" = simulator ]; then
  WATCH_SDK_NAME=watchsimulator
  WATCH_TRIPLE="arm64-apple-watchos11.0-simulator"
else
  WATCH_SDK_NAME=watchos
  WATCH_TRIPLE="arm64_32-apple-watchos11.0"
fi
WATCH_SDK="$(xcrun --sdk "$WATCH_SDK_NAME" --show-sdk-path)"
WATCH_SWIFTC="$(xcrun --sdk "$WATCH_SDK_NAME" --find swiftc)"
WATCH_ACTOOL="$(xcrun --sdk "$WATCH_SDK_NAME" --find actool)"
rm -rf "$WATCH_OUT"
mkdir -p "$WATCH_OUT"
"$WATCH_SWIFTC" -swift-version 5 -default-isolation MainActor \
  -parse-as-library -emit-executable -application-extension \
  -module-name SolianWatchApp -target "$WATCH_TRIPLE" -sdk "$WATCH_SDK" -O \
  -framework SwiftUI -framework SwiftData -framework WatchKit \
  -framework WatchConnectivity -framework Combine -framework Security \
  -framework ImageIO -framework Foundation \
  $(find "$IOS/SolianWatchApp" -name '*.swift' | tr '\n' ' ') \
  -o "$WATCH_OUT/SolianWatchApp"
cp "$IOS/SolianWatchApp/Info.plist" "$WATCH_OUT/Info.plist"
plutil -replace CFBundleShortVersionString -string "$VERSION" "$WATCH_OUT/Info.plist"
plutil -replace CFBundleVersion -string "$BUILD_NUMBER" "$WATCH_OUT/Info.plist"
WATCH_SDK_VERSION="$(xcrun --sdk "$WATCH_SDK_NAME" --show-sdk-version)"
WATCH_SDK_BUILD="$(xcrun --sdk "$WATCH_SDK_NAME" --show-sdk-build-version)"
if [ "$MODE" = simulator ]; then
  WATCH_PLATFORM=WatchSimulator
else
  WATCH_PLATFORM=WatchOS
fi
XCODE_VERSION="$(xcodebuild -version | awk 'NR==1{print $2}')"
XCODE_BUILD="$(xcodebuild -version | awk '/Build version/{print $3}')"
DTXCODE="$(printf '%s' "$XCODE_VERSION" | awk -F. '{printf "%02d%s%s", $1, substr($2,1,1), substr($3,1,1)}')"
plutil -replace CFBundleSupportedPlatforms -json "[\"$WATCH_PLATFORM\"]" "$WATCH_OUT/Info.plist"
plutil -replace DTPlatformName -string "$WATCH_SDK_NAME" "$WATCH_OUT/Info.plist"
plutil -replace DTPlatformVersion -string "$WATCH_SDK_VERSION" "$WATCH_OUT/Info.plist"
plutil -replace DTSDKName -string "$WATCH_SDK_NAME$WATCH_SDK_VERSION" "$WATCH_OUT/Info.plist"
plutil -replace DTSDKBuild -string "$WATCH_SDK_BUILD" "$WATCH_OUT/Info.plist"
plutil -replace DTPlatformBuild -string "$WATCH_SDK_BUILD" "$WATCH_OUT/Info.plist"
plutil -replace DTXcode -string "$DTXCODE" "$WATCH_OUT/Info.plist"
plutil -replace DTXcodeBuild -string "$XCODE_BUILD" "$WATCH_OUT/Info.plist"
WATCH_ASSETS="$ROOT/build/ios-work/SolianWatch-assets"
rm -rf "$WATCH_ASSETS"
mkdir -p "$WATCH_ASSETS"
"$WATCH_ACTOOL" --compile "$WATCH_OUT" --platform "$WATCH_SDK_NAME" \
  --minimum-deployment-target 11.0 --target-device watch --app-icon AppIcon \
  --output-partial-info-plist "$WATCH_ASSETS/partial.plist" \
  --output-format human-readable-text "$IOS/SolianWatchApp/Assets.xcassets" >/dev/null
for lproj in "$IOS/SolianWatchApp"/*.lproj; do
  [ -d "$lproj" ] && cp -R "$lproj" "$WATCH_OUT/"
done

echo "Built iOS extensions and watch app in $OUT for $MODE ($SDK_NAME)."
