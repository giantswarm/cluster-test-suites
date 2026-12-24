# The test binaries come from `make build-tests pack-tests`, which CI runs with a Go build
# cache before it builds this image. They are linux/amd64, so build the image with
# `--platform linux/amd64` on other machines.
FROM buildpack-deps:bookworm-curl AS download

ARG TARGETARCH
# repo: crust-gather/crust-gather
ARG CRUST_GATHER_VERSION=0.18.2
RUN curl -sSfL \
    "https://github.com/crust-gather/crust-gather/releases/download/v${CRUST_GATHER_VERSION}/kubectl-crust-gather_${CRUST_GATHER_VERSION}_linux_${TARGETARCH}.tar.gz" \
    | tar -xz -C /tmp

FROM debian:bookworm-slim

WORKDIR /app

# Copy the CA bundle instead of `apt-get install`, so the target stage has no
# RUN step.
COPY --from=download /etc/ssl/certs /etc/ssl/certs

COPY --from=download /tmp/kubectl-crust-gather /usr/local/bin/crust-gather
COPY entrypoint.sh ./
# Unpacks bin/ginkgo and providers/.
ADD tests.tar.zst ./

ENV PATH="/app/bin:${PATH}"

ENTRYPOINT ["/app/entrypoint.sh"]
