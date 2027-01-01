FROM ubuntu:26.04
ARG CHEZMOI_VERSION=2.74.2
# Bump ARG and digest together from the release checksums file.
ARG CHEZMOI_SHA256=5f2024119a1860f18f2243b892dd43a79f0fefe2ebef9786ee143f4d5fd69ccb
ARG GO_SHA256=7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840
ARG GOLANGCI_LINT_VERSION=2.16.0
# Bump ARG and digest together from the release checksums file.
ARG GOLANGCI_LINT_SHA256=9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758
RUN apt-get update \
  && apt-get install -y --no-install-recommends bats shellcheck python3 git curl ca-certificates gcc libc6-dev \
  && rm -rf /var/lib/apt/lists/*
COPY go.mod go.sum /tmp/
COPY tests/docker/install-tool.sh /tmp/install-tool.sh
COPY tests/docker/install-go.sh /tmp/install-go.sh
COPY tests/docker/install-chezmoi.sh /tmp/install-chezmoi.sh
COPY tests/docker/install-golangci-lint.sh /tmp/install-golangci-lint.sh
ENV PATH="/usr/local/go/bin:${PATH}"
ENV GOMODCACHE="/go/pkg/mod"
RUN bash /tmp/install-go.sh \
  && mkdir -p /tmp/gomod \
  && cp /tmp/go.mod /tmp/go.sum /tmp/gomod/ \
  && (cd /tmp/gomod && go mod download) \
  && chmod -R a+rX /go/pkg/mod \
  && bash /tmp/install-chezmoi.sh \
  && bash /tmp/install-golangci-lint.sh \
  && rm -rf /tmp/gomod /tmp/go.mod /tmp/go.sum /tmp/install-tool.sh /tmp/install-go.sh /tmp/install-chezmoi.sh /tmp/install-golangci-lint.sh
WORKDIR /work
CMD ["./tests/test.sh"]
