# 00 — Setup

## What you need

| Tool | Version used | What it's for |
|---|---|---|
| Go | 1.27 | Language for the services and the demo client |
| buf | 1.75 | Lints `.proto` files and runs code generators |
| protoc-gen-go | 1.36 | Plugin: `.proto` messages → Go structs |
| protoc-gen-go-grpc | 1.6 | Plugin: `.proto` services → Go client stub + server interface |
| grpcurl | 1.9 | "curl for gRPC": call any gRPC method from the terminal |
| Docker + Compose | 29 / v5 | Runs Envoy and the services together |
| Envoy | 1.37 (in Docker) | The gateway |

### Installing without sudo

```bash
# Go → ~/.local/go
curl -fsSLo /tmp/go.tgz https://go.dev/dl/go1.27.4.linux-amd64.tar.gz
tar -xzf /tmp/go.tgz -C ~/.local && rm /tmp/go.tgz

# Put Go and Go-installed tools on PATH (add to ~/.bashrc, then open a new terminal)
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"

# buf, the two code-generator plugins and grpcurl → ~/go/bin
make tools
```

The `Makefile` adds those two directories to `PATH` by itself, so `make` targets
work even in a terminal opened before you edited `~/.bashrc`.

## Day-to-day commands

```bash
make help     # list targets
make gen      # regenerate gen/go/ after editing a .proto
make lint     # buf lint + go vet
make test     # unit tests (no Docker needed)
make up       # build images, start envoy + users in the background
make smoke    # end-to-end checks through the gateway
make client   # run the demo Go client against localhost:8080
make logs     # follow all container logs (Ctrl-C to stop)
make down     # stop everything
```

Ports on your machine:

| Port | What |
|---|---|
| `8080` | The gateway — the only API entry point |
| `9901` | Envoy admin UI — open <http://localhost:9901> in a browser |
| `50051` | **Not** published. The users service is private on purpose. |

## Troubleshooting

**`error mounting ... not a directory` when running a container with `-v`.**
Docker Desktop runs containers in a VM and can only bind-mount folders it shares
with that VM (by default your home directory). This project bakes config files
into images instead (`envoy/Dockerfile`), so it doesn't depend on mounts.
If you do want mounts, add the project folder under Docker Desktop →
Settings → Resources → File sharing.

**Changed `envoy/envoy.yaml` but nothing happened.**
The config is inside the image; rebuild: `make up` (it runs `docker compose up -d --build`).

**`No space left on device`.**
Go's module/build caches and Docker images live on `/`. Check with `df -h /` and
clean up with `docker system prune` (removes stopped containers and unused
images) and `go clean -cache`.
