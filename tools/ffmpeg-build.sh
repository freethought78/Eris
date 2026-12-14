#!/usr/bin/env bash
# Builds the Windows FFmpeg that Eris's helper uses, with only what it uses
# (DESIGN.md 16.33): the full build Eris shipped had every codec, about
# 160 MB of the Windows app; the helper loads three of its libraries and
# names a handful of their parts. Built in BtbN's FFmpeg-Builds image (the
# toolchain and libraries the earlier build came from), from FFmpeg's source
# at the same commit, shared (DLLs), LGPL.
#
#   tools/ffmpeg-build.sh      # -> ~/.cache/eris-build/win/ffmpeg-eris-<commit>/ (bin, lib, include)
#
# Then every name below is checked to be in the DLLs: a missing one fails
# the build, so a part the helper needs can't be left out by mistake. Keep
# the lists in step with helper/internal/avenc/avenc_windows.go,
# helper/internal/avdec and helper/cmd/ptrecv (-hwdec).
set -euo pipefail
FFMPEG_COMMIT=${FFMPEG_COMMIT:-8dca1586f4} # n8.1.3-27 (release/8.1), as the earlier build
IMAGE=ghcr.io/btbn/ffmpeg-builds/win64-lgpl-8.1:latest
OUT="$HOME/.cache/eris-build/win/ffmpeg-eris-$FFMPEG_COMMIT"

ENCODERS="h264_nvenc h264_amf h264_qsv h264_mf libopus"   # avenc_windows.go; game sound
DECODERS="h264 opus"                                       # the player (avdec)
HWACCELS="h264_d3d11va h264_d3d11va2 h264_dxva2"           # ptrecv -hwdec on Windows
FILTERS="buffer buffersink ddagrab gfxcapture hwdownload hwupload format scale pad" # capture graphs
PARSERS="h264 opus"
BSFS="h264_mp4toannexb extract_extradata"

list() { local IFS=,; echo "$*"; }

src="$HOME/.cache/eris-build/win/ffmpeg-src"
if [ ! -d "$src/.git" ]; then
  git clone -q --filter=blob:none https://git.ffmpeg.org/ffmpeg.git "$src"
fi
git -C "$src" fetch -q origin release/8.1
git -C "$src" checkout -q "$FFMPEG_COMMIT"

rm -rf "$OUT"; mkdir -p "$OUT"
docker run --rm -u "$(id -u):$(id -g)" -v "$src:/src" -v "$OUT:/out" "$IMAGE" bash -c "
  set -e
  cd /src && make distclean >/dev/null 2>&1 || true
  ./configure --prefix=/out --pkg-config-flags=--static \$FFBUILD_TARGET_FLAGS \
    --extra-cflags=\"\$FF_CFLAGS\" --extra-cxxflags=\"\$FF_CXXFLAGS\" --extra-ldflags=\"\$FF_LDFLAGS\" --extra-libs=\"\$FF_LIBS\" \
    --cc=\"\$CC\" --cxx=\"\$CXX\" --ar=\"\$AR\" --ranlib=\"\$RANLIB\" --nm=\"\$NM\" \
    --enable-version3 --enable-shared --disable-static --disable-programs --disable-doc \
    --disable-everything --disable-avdevice --disable-avformat --disable-network \
    --enable-ffnvcodec --enable-nvenc --enable-amf --enable-libvpl --enable-mediafoundation \
    --enable-d3d11va --enable-dxva2 --enable-libopus \
    --enable-encoder=$(list $ENCODERS) --enable-decoder=$(list $DECODERS) \
    --enable-hwaccel=$(list $HWACCELS) --enable-filter=$(list $FILTERS) \
    --enable-parser=$(list $PARSERS) --enable-bsf=$(list $BSFS)
  make -j\$(nproc) >/dev/null
  make install >/dev/null
"
cp "$src/COPYING.LGPLv3" "$OUT/LICENSE.txt"

# Every part the helper names must be there (their names are in the DLLs).
miss=0
for n in $ENCODERS $DECODERS $HWACCELS; do strings "$OUT"/bin/avcodec-*.dll | grep -qx "$n" || { echo "missing in avcodec: $n" >&2; miss=1; }; done
for n in $FILTERS; do strings "$OUT"/bin/avfilter-*.dll | grep -qx "$n" || { echo "missing in avfilter: $n" >&2; miss=1; }; done
[ "$miss" = 0 ] || exit 1
ls -l "$OUT/bin"
echo "== built $OUT"
