# --- build stage ---
# CGO_ENABLED=0 + distroless/static below = a fully static binary with no
# libc dependency at all, which is what makes the runtime image below able
# to omit a shell, package manager, or any userland beyond the binary itself.
FROM golang:1.22-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY main.go ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/app .

# --- runtime stage ---
# distroless "static" + "nonroot" variant: no shell, no package manager, runs
# as uid 65532 by default. Combined with the Deployment's securityContext
# (runAsNonRoot, readOnlyRootFilesystem, drop ALL capabilities) this is the
# smallest attack surface this image can realistically have.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/app /app
EXPOSE 8080
ENTRYPOINT ["/app"]
