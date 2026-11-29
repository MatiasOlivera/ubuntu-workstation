FROM ubuntu:26.04
ARG CHEZMOI_VERSION=2.74.2
# Bump ARG and digest together from the release checksums file.
ARG CHEZMOI_SHA256=5f2024119a1860f18f2243b892dd43a79f0fefe2ebef9786ee143f4d5fd69ccb
ARG GO_SHA256=7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840
RUN apt-get update \
  && apt-get install -y --no-install-recommends bats shellcheck python3 git curl ca-certificates \
  && rm -rf /var/lib/apt/lists/*
COPY go.mod /tmp/go.mod
COPY tests/docker/install-tool.sh /tmp/install-tool.sh
COPY tests/docker/install-go.sh /tmp/install-go.sh
COPY tests/docker/install-chezmoi.sh /tmp/install-chezmoi.sh
ENV PATH="/usr/local/go/bin:${PATH}"
RUN bash /tmp/install-go.sh \
  && bash /tmp/install-chezmoi.sh \
  && rm -f /tmp/go.mod /tmp/install-tool.sh /tmp/install-go.sh /tmp/install-chezmoi.sh
WORKDIR /work
CMD ["./tests/test.sh"]
