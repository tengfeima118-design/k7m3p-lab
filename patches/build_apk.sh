#!/bin/bash
# 空网关 APK 构建（k7m3p；无 Gradle 手编链路）
#   aapt2 compile → link → javac → d8 → zip .so → zipalign -P 16 → apksigner(v1+v2)
set -euo pipefail
V4="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$V4/out"
BG="$V4/buildgen"

SDK="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
[ -n "$SDK" ] || { echo "::error::ANDROID_HOME 未设置"; exit 1; }
BT="$SDK/build-tools/$(ls -1 "$SDK/build-tools" 2>/dev/null | sort -V | tail -1)"
[ -d "$BT" ] || { echo "::error::build-tools 不存在"; exit 1; }
AJ=""
for d in "$SDK"/platforms/android-*/; do [ -f "$d/android.jar" ] && AJ="$d/android.jar" && break; done
[ -n "$AJ" ] || { echo "::error::android.jar 不存在"; exit 1; }
for t in aapt2 d8 zipalign apksigner; do [ -x "$BT/$t" ] || { echo "::error::缺 $t"; exit 1; }; done

echo "SDK=$SDK" "BT=$BT" "AJ=$AJ"
rm -rf "$OUT" "$BG"
mkdir -p "$OUT/jni/lib/arm64-v8a" "$BG/gen" "$BG/classes" "$BG/dex"

# 1. 编 Go 网关 → libhub.so
( cd "$V4" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$OUT/jni/lib/arm64-v8a/libhub.so" . )
ls -lh "$OUT/jni/lib/arm64-v8a/libhub.so"

# 2. 壳源码
SRC="$V4/build/apk-src"
rm -rf "$SRC"; mkdir -p "$V4/build"
cp -r "$V4/shell-src" "$SRC"

# 3. 资源编译 + 链接
"$BT/aapt2" compile --dir "$SRC/res" -o "$BG/res.zip"
"$BT/aapt2" link -o "$BG/base.apk" -I "$AJ" \
  --manifest "$SRC/AndroidManifest.xml" -R "$BG/res.zip" \
  --java "$BG/gen" --min-sdk-version 24 --target-sdk-version 34 \
  --version-code 7 --version-name 7.0.0 --auto-add-overlay

# 4. javac 全部 java（含 R.java）
find "$SRC/java" "$BG/gen" -name '*.java' > "$BG/sources.txt"
cat "$BG/sources.txt"
javac --release 11 -encoding UTF-8 -nowarn -classpath "$AJ" -d "$BG/classes" @"$BG/sources.txt"
echo "class count: $(find "$BG/classes" -name '*.class' | wc -l)"

# 5. d8
find "$BG/classes" -name '*.class' > "$BG/classes.txt"
"$BT/d8" --release --min-api 24 --lib "$AJ" --output "$BG/dex" @"$BG/classes.txt"
ls -l "$BG/dex"

# 6. 组装
cp "$BG/base.apk" "$BG/unsigned.apk"
( cd "$BG/dex" && zip -q -X "$BG/unsigned.apk" classes.dex )
( cd "$OUT/jni" && zip -q -X -0 "$BG/unsigned.apk" lib/arm64-v8a/libhub.so )

# 7. 对齐 + 签名
"$BT/zipalign" -P 16 -f 4 "$BG/unsigned.apk" "$BG/aligned.apk"
# 固定签名：从 GitHub Secrets 取（KEYSTORE_BASE64 = base64(gw7.ks)，KEYSTORE_PASSWORD = gw7pass123）。
# 不允许再现场 keytool -genkeypair：那会让每次构建指纹都变，覆盖安装必失败、卸载重装清数据。
# 参考 wb2api .github/workflows/build-apk.yml L225-245 的做法。
KS="$RUNNER_TEMP/gw7.ks"
if [ -z "${KEYSTORE_BASE64:-}" ] || [ -z "${KEYSTORE_PASSWORD:-}" ]; then
  echo "::error::缺 KEYSTORE_BASE64 / KEYSTORE_PASSWORD secret（固定签名必需，不允许随机生成）"
  exit 1
fi
echo "$KEYSTORE_BASE64" | base64 -d > "$KS"
[ -s "$KS" ] || { echo "::error::KEYSTORE_BASE64 解出来是空"; exit 1; }
printf '%s\n' "$KEYSTORE_PASSWORD" > "$RUNNER_TEMP/ks4.pass"
APK="$OUT/AgentHub-v7.apk"
"$BT/apksigner" sign --ks "$KS" --ks-pass "file:$RUNNER_TEMP/ks4.pass" \
  --ks-key-alias gw7 --min-sdk-version 24 \
  --v1-signing-enabled true --v2-signing-enabled true \
  --v3-signing-enabled false --v4-signing-enabled false \
  --out "$APK" "$BG/aligned.apk"
"$BT/apksigner" verify --verbose "$APK"
python3 - "$APK" <<'PY'
import sys, zipfile
z = zipfile.ZipFile(sys.argv[1]); n = set(z.namelist())
assert 'classes.dex' in n and 'lib/arm64-v8a/libhub.so' in n
assert any(x.startswith('META-INF/') and x.endswith(('.SF', '.RSA')) for x in n), 'v1 sig missing'
print('APK OK entries', len(n))
PY
ls -lh "$APK"
echo "APK_BUILT=$APK"
