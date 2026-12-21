# syntax=docker/dockerfile:1

# ---- build ----
# Compila na arquitetura da máquina de build e gera o binário para a de destino
# (amd64 ou arm64) via GOOS/GOARCH: rápido, sem emulação.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
ARG VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X github.com/lucasvieira-tx/finAi-core/internal/version.Version=${VERSION}" \
      -o /out/finai ./cmd/finai

# ---- runtime: distroless, sem shell, usuário não-root ----
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/finai /finai
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/finai", "healthcheck"]
ENTRYPOINT ["/finai"]
CMD ["serve"]
