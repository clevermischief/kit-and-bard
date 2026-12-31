#!/bin/bash
# Compiles LAME and FFmpeg from the verified archives in inputs/ beside this script. The
# release image recipe runs it in the pinned Debian builder with the network disabled.
set -euo pipefail
export LC_ALL=C SOURCE_DATE_EPOCH=0
inputs=$(cd "$(dirname "$0")" && pwd)/inputs
mkdir /work
cd /work
tar -xf "$inputs/lame_3.100.orig.tar.gz"
python3 -m tarfile -e "$inputs/ffmpeg-8.1.4.tar.xz" .
cd lame-3.100
./configure --prefix=/usr/local --disable-frontend --disable-decoder --disable-static --enable-shared
make -j4
make install
ldconfig

cd ../ffmpeg-8.1.4
# Studio's file types, chapter metadata, silence detector and offline test fixtures.
./configure --disable-autodetect --disable-network --disable-doc --disable-debug \
    --disable-x86asm --disable-ffplay --disable-ffprobe --disable-everything \
    --enable-libmp3lame --enable-protocol=file,pipe --enable-indev=lavfi \
    --enable-demuxer=aac,flac,matroska,mov,mp3,ogg,wav,ffmetadata \
    --enable-parser=aac,aac_latm,flac,mpegaudio,opus,vorbis \
    '--enable-decoder=aac,aac_latm,alac,flac,mp2,mp3,mp3float,opus,vorbis,pcm_*,mjpeg' \
    --enable-muxer=mp3,mp4,ipod,mov,null,wav,ffmetadata,flac,adts \
    --enable-encoder=aac,libmp3lame,pcm_s16le,flac \
    --enable-filter=aformat,ametadata,anull,anullsrc,aresample,asplit,atempo,atrim,concat,silencedetect,sine
grep -Fx '#define FFMPEG_LICENSE "LGPL version 2.1 or later"' config.h
make -j4 ffmpeg
./ffmpeg -version
