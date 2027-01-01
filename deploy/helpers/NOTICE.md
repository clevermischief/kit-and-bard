# Helper program notices

This image holds two programs beside Kit & Bard: FFmpeg and 7-Zip. Kit & Bard starts each
as a separate process and does not link it. Their own licences apply to them and to the
libraries they load.

The source that goes with these files is `helper-sources.zip`. `sources.sha256` in this
directory holds its SHA-256. Each release at
<https://github.com/clevermischief/kit-and-bard/releases> has the archive among its
files, beside the source of Kit & Bard itself. A build from source writes it with the
`helper-package` target of the image recipe. The archive holds the upstream source code,
the Debian source packages with their patches, the licence texts those sources carry, and
the scripts that built and installed the files here.
`inputs.sha256` lists every input with its address and SHA-256.

- FFmpeg 8.1.4 ([ffmpeg.org](https://ffmpeg.org/)), copyright the FFmpeg developers,
  compiled from the unmodified release. Its build configuration reports the licence as
  "LGPL version 2.1 or later". See `../ffmpeg/LICENSE.txt`, and `LICENSE.md`, `CREDITS` and
  the build configuration in that directory. FFmpeg publishes its own
  [licence guidance](https://ffmpeg.org/legal.html).
- LAME 3.100 ([lame.sourceforge.io](https://lame.sourceforge.io/)), the MP3 encoder,
  copyright the LAME team and contributors, compiled from the unmodified release. This
  FFmpeg loads it as the shared library `libmp3lame.so.0`. See `LAME-COPYING`,
  `LAME-LICENSE` and `LAME-copyright`.
- 7-Zip 26.05 for Linux ([release](https://github.com/ip7z/7zip/releases/tag/26.05)),
  copyright Igor Pavlov. The program `7zz` is the unchanged upstream file. See
  `../7zip/License.txt`, `../7zip/copying.txt` and `../7zip/unRarLicense.txt`. The first
  names the GNU LGPL, the BSD licences and the unRAR restriction that apply to parts of
  the code.
- The loader and the shared libraries of both programs come from Debian's glibc, libgcc
  and libstdc++ packages. `packages.txt` lists their versions. See `glibc-copyright` and
  `GCC-copyright`, which includes the GCC Runtime Library Exception, and the GNU licence
  texts `GPL-2`, `GPL-3`, `LGPL-2`, `LGPL-2.1` and `LGPL-3`.
- `/etc/ssl/certs/ca-certificates.crt` in this image is the certificate authority list
  of Debian's ca-certificates package 20250419~deb12u2, unchanged. The list is Mozilla's, under the
  Mozilla Public License 2.0. See `ca-certificates-copyright`, which holds that licence.
  The source package is in the archive.

`ffmpeg-version.txt` records what this FFmpeg prints about itself.
