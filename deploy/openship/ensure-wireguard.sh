#!/bin/sh
# Runs inside the OpenShip wireguard-ensure container, on the VPS Docker socket.
# Starts the LinuxServer WireGuard container and hub-agent with NET_ADMIN, on
# this project's network. Safe to run again: existing containers are kept, and
# hub-agent is replaced only when OpenShip built a new image.
set -eu

host="${SYNTROPY_PUBLIC_HOST:-syntropy.com.ng}"

echo "ensuring the wireguard kernel module is loaded"
if ! docker run --rm --privileged --pid=host alpine:3.21 \
  sh -c 'apk add --no-cache util-linux >/dev/null && nsenter -t 1 -m -- modprobe wireguard'; then
  echo "modprobe wireguard did not succeed; continuing because the module may already be built in"
fi

echo "waiting for the api container for ${host}"
api_id=""
i=0
while [ "$i" -lt 90 ]; do
  for id in $(docker ps -q --filter label=openship.service=api); do
    if docker inspect "$id" --format '{{range .Config.Env}}{{println .}}{{end}}' | grep -Fxq "SYNTROPY_PUBLIC_HOST=${host}"; then
      api_id=$id
      break
    fi
  done
  if [ -n "$api_id" ]; then
    break
  fi
  i=$((i + 1))
  sleep 2
done
if [ -z "$api_id" ]; then
  echo "no running api container with SYNTROPY_PUBLIC_HOST=${host}" >&2
  exit 1
fi

net=$(docker inspect "$api_id" --format '{{range $k, $v := .NetworkSettings.Networks}}{{println $k}}{{end}}' | grep '^openship-' | head -n 1)
if [ -z "$net" ]; then
  echo "api container is not on an openship network" >&2
  exit 1
fi

token=$(docker inspect "$api_id" --format '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's/^SYNTROPY_HUB_AGENT_TOKEN=//p' | head -n 1)
if [ -z "$token" ]; then
  echo "api container has no SYNTROPY_HUB_AGENT_TOKEN" >&2
  exit 1
fi

image_container="${net}-hub-agent-image"
echo "waiting for ${image_container}"
i=0
while [ "$i" -lt 90 ]; do
  if docker inspect "$image_container" >/dev/null 2>&1; then
    break
  fi
  i=$((i + 1))
  sleep 2
done
if ! docker inspect "$image_container" >/dev/null 2>&1; then
  echo "missing ${image_container}; the hub-agent image was not built" >&2
  exit 1
fi
image=$(docker inspect "$image_container" --format '{{.Image}}')

docker volume create syntropy_os_wireguard_config >/dev/null
docker volume create syntropy_os_hub_agent_data >/dev/null

if ! docker inspect syntropy-os-wireguard >/dev/null 2>&1; then
  echo "creating syntropy-os-wireguard"
  docker run -d \
    --name syntropy-os-wireguard \
    --restart unless-stopped \
    --cap-add NET_ADMIN \
    --sysctl net.ipv4.conf.all.src_valid_mark=1 \
    --sysctl net.ipv4.ip_forward=1 \
    -e PUID=1000 \
    -e PGID=1000 \
    -e TZ=Africa/Lagos \
    -e SERVERURL="${host}" \
    -e SERVERPORT=51820 \
    -e PEERS=0 \
    -e PEERDNS=auto \
    -e INTERNAL_SUBNET=10.0.0.0/24 \
    -e ALLOWEDIPS=0.0.0.0/0 \
    -e LOG_CONFS=true \
    -v syntropy_os_wireguard_config:/config \
    -p 51820:51820/udp \
    lscr.io/linuxserver/wireguard:latest
fi
docker start syntropy-os-wireguard >/dev/null

attached=$(docker inspect syntropy-os-wireguard --format '{{range $name, $net := .NetworkSettings.Networks}}{{$name}} {{range $net.Aliases}}{{.}} {{end}}{{"\n"}}{{end}}' | grep "^${net} " || true)
case "$attached" in
  *" wireguard "*) ;;
  *)
    docker network disconnect "$net" syntropy-os-wireguard >/dev/null 2>&1 || true
    docker network connect --alias wireguard --alias hub-agent "$net" syntropy-os-wireguard
    ;;
esac

echo "waiting for the hub public key"
i=0
while [ "$i" -lt 45 ]; do
  if docker exec syntropy-os-wireguard cat /config/server/publickey-server >/dev/null 2>&1; then
    break
  fi
  i=$((i + 1))
  sleep 2
done
if ! docker exec syntropy-os-wireguard cat /config/server/publickey-server >/dev/null 2>&1; then
  echo "wireguard did not write /config/server/publickey-server" >&2
  exit 1
fi

current=""
if docker inspect syntropy-os-hub-agent >/dev/null 2>&1; then
  current=$(docker inspect syntropy-os-hub-agent --format '{{.Image}}')
fi
if [ "$current" != "$image" ]; then
  echo "starting hub-agent"
  docker rm -f syntropy-os-hub-agent >/dev/null 2>&1 || true
  docker run -d \
    --name syntropy-os-hub-agent \
    --restart unless-stopped \
    --cap-add NET_ADMIN \
    --network container:syntropy-os-wireguard \
    -v syntropy_os_wireguard_config:/config:ro \
    -v syntropy_os_hub_agent_data:/var/lib/syntropy/hub-agent \
    -e SYNTROPY_HUB_AGENT_ADDR=0.0.0.0:8090 \
    -e SYNTROPY_HUB_AGENT_TOKEN="$token" \
    -e SYNTROPY_HUB_AGENT_INSECURE_LAB=0 \
    -e SYNTROPY_ENV=production \
    -e SYNTROPY_WG_APPLY_HOST=1 \
    -e SYNTROPY_WG_INTERFACE=wg0 \
    -e SYNTROPY_WG_HUB_PUBLIC_KEY_FILE=/config/server/publickey-server \
    -e SYNTROPY_WG_HUB_PRIVATE_KEY_FILE=/config/server/privatekey-server \
    -e SYNTROPY_PEERS_PERSIST_PATH=/var/lib/syntropy/hub-agent/peers.json \
    "$image"
fi

docker start syntropy-os-hub-agent >/dev/null

# The linuxserver server-mode conf (PEERS=0) writes the wg0 address without a
# prefix, so wg-quick assigns /32 and adds no subnet route; with no peers there
# are no AllowedIPs entries for wg-quick to route the subnet either. Without
# this enforcement every hub->router inner packet leaves via eth0 and dies
# (2026-10-06 field incident: handshakes + keepalives fine, zero data flow).
docker exec syntropy-os-wireguard sh -c \
  'ip -4 addr show dev wg0 | grep -q "inet 10.0.0.1/24 " || ip addr replace 10.0.0.1/24 dev wg0'
docker exec syntropy-os-wireguard ip route replace 10.0.0.0/24 dev wg0

# OpenShip publishes the RADIUS container on 127.0.0.1 only, so a router on
# the internet gets "connection refused" and the captive login falls back to
# the portal. Deliver public UDP 1812/1813 to that localhost socket.
echo "publishing RADIUS UDP 1812/1813"
docker run --rm --privileged --pid=host alpine:3.21 \
  sh -c 'apk add --no-cache util-linux iptables >/dev/null && nsenter -t 1 -n -m -- sh -c "
    set -eu
    sysctl -w net.ipv4.conf.all.route_localnet=1 >/dev/null
    for port in 1812 1813; do
      iptables -t nat -C PREROUTING -p udp --dport \$port -j DNAT --to-destination 127.0.0.1:\$port 2>/dev/null \
        || iptables -t nat -A PREROUTING -p udp --dport \$port -j DNAT --to-destination 127.0.0.1:\$port
    done
    echo radius-published
  "'

docker stop "$image_container" >/dev/null 2>&1 || true
echo "wireguard and hub-agent are up on ${net}"
