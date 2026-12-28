# Convenience recipe only. Docker was NOT available on the finishing machine; this image was
# not built or run. The evidence in ../evidence was produced natively on Windows 10 with
# Go 1.24.2 and Python 3.7/3.12. The verifier itself needs only a Go 1.24.x toolchain, Python
# 3.7+ and this order directory mounted at /work.
FROM golang:1.24-bookworm

RUN apt-get update \
    && apt-get install -y --no-install-recommends python3 \
    && rm -rf /var/lib/apt/lists/*

ENV GOTOOLCHAIN=local \
    GOWORK=off \
    GO111MODULE=on \
    CGO_ENABLED=0

WORKDIR /work
