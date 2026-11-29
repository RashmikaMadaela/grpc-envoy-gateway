# Gateway image = official Envoy + our config baked in.
# Baking (instead of a bind mount) makes the image self-contained and works
# with Docker Desktop no matter where the project lives on disk.
FROM envoyproxy/envoy:v1.37.0
COPY envoy.yaml /etc/envoy/envoy.yaml
# The base image's default command is already: envoy -c /etc/envoy/envoy.yaml
