# Layers of frame rate, measured (DESIGN.md 16.27, 2026-12-23)

Not part of Eris: what the measurements were made with, for when this is built.

- `svc.c`: NVENC straight, with Eris's settings and 1 or 2 layers, or switching to 2 half way.
  `gcc -O2 -o svc svc.c -I DIR -ldl`, DIR holding NVIDIA's `nvEncodeAPI.h` (ffnvcodec, MIT; OBS brings it).
  `./svc LAYERS KBPS SWITCH_AT REFRESH OUT.h264 < frames.nv12` (1920x1080).
- `shim.c`: stands in for libnvidia-encode.so.1 (LD_LIBRARY_PATH), turning layers on in the real helper.
- `nal.py FILE.h264 [HALF.h264]`: which frames can be left out, their share, and the stream without them.
