# Purpose: Supply an isolated Linux X11 display for clipboard and WSL-fixture verification.
# Pattern: Disposable development-only image with a pinned operating-system base.
# Usage: The Linux integration profile builds and removes a unique image from this file.
# Related: scripts/test/integration_linux.py, scripts/test/clipboard-display.sh.
FROM ubuntu:24.04@sha256:541f4bc68ba6724c7bbf055e3f8e9fd1be134f690a5521a22e7904249ed82f09
RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends xvfb xclip x11-utils \
    && rm -rf /var/lib/apt/lists/*
