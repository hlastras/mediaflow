# Third-party notices

## FFmpeg.wasm

MediaFlow includes browser assets from:

- `@ffmpeg/ffmpeg` 0.12.15
- `@ffmpeg/core` 0.12.10
- `@ffmpeg/core-mt` 0.12.10

Project and licence information: <https://github.com/ffmpegwasm/ffmpeg.wasm>.
The vendored wrapper contains a small MediaFlow patch that propagates worker
startup and message errors instead of leaving load operations pending forever.
The wrapper is MIT-licensed and the included cores declare
GPL-2.0-or-later. Their licence texts are stored alongside the assets as
`LICENSE.wrapper.MIT.txt` and `LICENSE.cores.GPL-2.0.txt`.

The distributed FFmpeg cores include components with their own licences. Before
shipping MediaFlow outside technical evaluation, review the generated FFmpeg
configuration and all applicable LGPL/GPL obligations, especially the codecs
used for H.264 encoding.

## Noto Sans

The FFmpeg WASM laboratory includes Noto Sans from the Google Fonts project.
It is distributed under the SIL Open Font License 1.1. The complete licence is
stored at `web/static/vendor/fonts/notosans/OFL.txt`.
