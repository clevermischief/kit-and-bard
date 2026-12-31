# A prebuilt static Linux binary and CA bundle, produced with the pinned Go
# toolchain. The private server deployment wrapper supplies this build context.
FROM scratch
COPY ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY kitandbard /kitandbard
# The official 7-Zip static build makes encrypted backups; fetched and checked by
# deploy/fetch_7zip.py. It runs as a separate program; its LGPL licence ships beside it.
COPY 7zz /usr/local/bin/7zz
COPY 7zip-License.txt /usr/local/share/7zip/License.txt
# Publish only on host loopback by default (deploy/public/compose.yaml).
ENV LISTEN_ADDR=:8080 AUTH_MODE=admin
ENV SEVENZIP=/usr/local/bin/7zz
# An LGPL FFmpeg build with libmp3lame cuts, joins and converts audio Studio copies from a
# connected service; fetched and checked by deploy/fetch_ffmpeg.py. It runs as a
# separate program, never linked; its licence ships beside it. It is linked against glibc,
# so the deployment copies the loader and the few glibc libraries it needs (listed by ldd in
# the pinned Go build image) into ffmpeg-runtime/. Kit & Bard itself stays static.
COPY ffmpeg-runtime/ /
COPY ffmpeg /usr/local/bin/ffmpeg
COPY ffmpeg-LICENSE.txt /usr/local/share/ffmpeg/LICENSE.txt
ENV FFMPEG_PATH=/usr/local/bin/ffmpeg
USER 1002:100
# Seed an empty named volume with a directory the unprivileged process can write.
WORKDIR /data
WORKDIR /
EXPOSE 8080
ENTRYPOINT ["/kitandbard"]
