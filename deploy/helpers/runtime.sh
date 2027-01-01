#!/bin/bash
# Stages the two programs with their shared runtime, licence texts and build records, tests
# them in an isolated root and writes helpers-linux-ARCH.tar.gz. Run it after build.sh.
# Usage: runtime.sh <amd64|arm64> <sources.sha256> <output directory>
set -euo pipefail
export LC_ALL=C
recipe=$(cd "$(dirname "$0")" && pwd)
inputs=$recipe/inputs
case "$1" in
    amd64) arch=x64; lib=x86_64-linux-gnu; loader=/lib64/ld-linux-x86-64.so.2 ;;
    arm64) arch=arm64; lib=aarch64-linux-gnu; loader=/lib/ld-linux-aarch64.so.1 ;;
    *) exit 1 ;;
esac
test "$(dpkg --print-architecture)" = "$1"
test "$(dpkg-query -W -f='${Version}' libc6)" = '2.36-9+deb12u14'
for pkg in libgcc-s1 libstdc++6; do
    test "$(dpkg-query -W -f='${Version}' "$pkg")" = '12.2.0-14+deb12u1'
done
# The image recipe copies this package's certificate list into the image.
test "$(dpkg-query -W -f='${Version}' ca-certificates)" = '20250419~deb12u2'

cd /work
python3 -m tarfile -e "$inputs/7z2605-linux-$arch.tar.xz" seven
python3 -m tarfile -e "$inputs/7z2605-src.tar.xz" source
root=/work/root
share=$root/usr/local/share
info=$share/helpers
mkdir -p "$info" "$share/ffmpeg" "$share/7zip" "$root/lib/$lib" "$root$(dirname "$loader")"
cp seven/License.txt "$share/7zip/"
cp source/DOC/{copying,unRarLicense}.txt "$share/7zip/"
cp ffmpeg-8.1.4/COPYING.LGPLv2.1 "$share/ffmpeg/LICENSE.txt"
cp ffmpeg-8.1.4/{LICENSE.md,CREDITS,config.h,config_components.h,ffbuild/config.mak} "$share/ffmpeg/"
cp lame-3.100/LICENSE "$info/LAME-LICENSE"
cp lame-3.100/COPYING "$info/LAME-COPYING"
cp lame-3.100/debian/copyright "$info/LAME-copyright"
cp /usr/share/common-licenses/{GPL-2,GPL-3,LGPL-2,LGPL-2.1,LGPL-3} "$info/"
cp /usr/share/doc/libc6/copyright "$info/glibc-copyright"
cp /usr/share/doc/gcc-12-base/copyright "$info/GCC-copyright"
cp /usr/share/doc/ca-certificates/copyright "$info/ca-certificates-copyright"
cp "$recipe"/{NOTICE.md,inputs.sha256} "$info/"
cp "$2" "$info/sources.sha256"
dpkg-query -W libc6 gcc-12-base libgcc-s1 libstdc++6 ca-certificates > "$info/packages.txt"

install -m 0555 "$loader" "$root$loader"
for file in libc.so.6 libm.so.6 libpthread.so.0 libgcc_s.so.1 libstdc++.so.6; do
    cp -L "/lib/$lib/$file" "$root/lib/$lib/"
done
# Only the upstream arm64 7zz has a DT_NEEDED entry for libdl.
if test "$1" = arm64; then cp -L "/lib/$lib/libdl.so.2" "$root/lib/$lib/"; fi
cp -L /usr/local/lib/libmp3lame.so.0 "$root/lib/$lib/"
install -m 0555 -D seven/7zz "$root/usr/local/bin/7zz"
install -m 0555 ffmpeg-8.1.4/ffmpeg "$root/usr/local/bin/ffmpeg"
# No compiler image libraries or ld.so.cache may mask a missing runtime file.
mkdir -m 777 "$root/test"
run() { chroot --userspec=65532:65532 "$root" "/usr/local/bin/$1" "${@:2}"; }
run ffmpeg -version > "$info/ffmpeg-version.txt" 2>&1
run ffmpeg -hide_banner -loglevel error -f lavfi -i sine=duration=1 -c:a aac /test/audio.m4a
run ffmpeg -hide_banner -loglevel error -i /test/audio.m4a -af atempo=1.25 -c:a libmp3lame /test/audio.mp3
run ffmpeg -hide_banner -loglevel error -xerror -i /test/audio.mp3 -f null -
run 7zz a -ptest-only -mhe=on /test/test.7z /test/audio.mp3
if run 7zz t -pwrong /test/test.7z >/dev/null 2>&1; then exit 1; fi
run 7zz x -ptest-only -o/test/recovered /test/test.7z
cmp "$root/test/audio.mp3" "$root/test/recovered/audio.mp3"

# The calls Kit & Bard makes: the encoder probe, two stretches joined and sped up as one
# MP3, a file's length, its chapter text and the search for a pause.
quiet='silencedetect=noise=-35dB:d=0.400,ametadata=mode=print:file=-'
run ffmpeg -hide_banner -encoders > probe.txt
grep -q libmp3lame probe.txt
run ffmpeg -hide_banner -nostdin -loglevel error -y -ss 0.000 -t 0.500 -i /test/audio.m4a \
    -ss 0.200 -t 0.500 -i /test/audio.mp3 \
    -filter_complex '[0:a:0][1:a:0]concat=n=2:v=0:a=1,atempo=1.250[a]' -map '[a]' \
    -vn -map_metadata -1 -map_chapters -1 -c:a libmp3lame -b:a 192k -id3v2_version 0 -f mp3 /test/joined.mp3
run ffmpeg -hide_banner -nostdin -loglevel error -nostats -progress pipe:1 -i /test/joined.mp3 \
    -map 0:a:0 -c copy -f null - > probe.txt
grep -q '^out_time_us=[1-9]' probe.txt
run ffmpeg -hide_banner -nostdin -loglevel error -i /test/audio.m4a -f ffmetadata pipe:1 > probe.txt
grep -q '^;FFMETADATA1' probe.txt
run ffmpeg -hide_banner -loglevel error -f lavfi -i anullsrc -t 1 -c:a pcm_s16le /test/quiet.wav
run ffmpeg -hide_banner -nostdin -loglevel info -ss 0.000 -t 1.000 -i /test/quiet.wav \
    -map 0:a:0 -af "$quiet" -f null - > probe.txt 2>/dev/null
grep -q 'silence_start' probe.txt

mkdir context
mv "$root/usr/local/bin/"{7zz,ffmpeg} context/
mv "$share/7zip/License.txt" context/7zip-License.txt
mv "$share/ffmpeg/LICENSE.txt" context/ffmpeg-LICENSE.txt
mkdir context/ffmpeg-runtime
mv "$root/lib" "$root/usr" context/ffmpeg-runtime/
if test -d "$root/lib64"; then mv "$root/lib64" context/ffmpeg-runtime/; fi
cd context
find . -type f -exec chmod 0444 {} +
chmod 0555 ffmpeg 7zz "ffmpeg-runtime$loader"
tar --sort=name --mtime=@0 --owner=0 --group=0 -czf "$3/helpers-linux-$1.tar.gz" .
