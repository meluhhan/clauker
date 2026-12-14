# Builds the tracker into a small image with no shell and no root user.
#
#   docker buildx build --platform linux/amd64 -t claudetrack --load .
#   docker run --rm -p 4318:4318 -e CLAUDETRACK_TOKEN=dev claudetrack
#
# Build stage: runs on the builder's own CPU and cross-compiles a static
# binary for the target (GKE nodes are linux/amd64). Running the Go
# toolchain under emulation is slow and can crash, so we never do.
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27 AS build
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/claudetrack .

# Run stage: distroless "nonroot" has only CA certificates and runs as UID 65532.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/claudetrack /claudetrack
EXPOSE 4318
USER 65532:65532
ENTRYPOINT ["/claudetrack", "-addr", ":4318", "-data-dir", "/data"]
