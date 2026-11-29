# Multi-stage build for any Go service under cmd/.
#   docker build --build-arg SERVICE=users -t users .

# ---- Stage 1: build -------------------------------------------------------
FROM golang:1.27 AS build
WORKDIR /src

# Copy only the dependency files first: this layer (the downloaded modules)
# stays cached until go.mod/go.sum change, so code edits rebuild fast.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG SERVICE=users
# CGO_ENABLED=0 -> fully static binary (no libc needed at runtime).
# -trimpath / -s -w -> reproducible paths, strip debug info (smaller binary).
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/${SERVICE}

# ---- Stage 2: run ---------------------------------------------------------
# distroless/static: just CA certs, tzdata and a non-root user. No shell.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
USER nonroot:nonroot
EXPOSE 50051
ENTRYPOINT ["/server"]
