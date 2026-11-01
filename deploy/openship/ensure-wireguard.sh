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

# The two commands above are kernel state, so a container restart or host boot
# silently returns to the /32-no-route blackhole (seen again 2026-10-18 after a
# 15:45Z reboot: peers handshaked, every ros dial to 10.0.0.2:8728 timed out).
# Write the same correction into the persisted wg-quick conf so boot fixes itself.
docker exec syntropy-os-wireguard sh -c '
  f=/config/wg_confs/wg0.conf
  [ -s "$f" ] || exit 0
  sed -i "s|^Address = 10.0.0.1\$|Address = 10.0.0.1/24|" "$f"
  grep -q "ip route replace 10.0.0.0/24" "$f" ||
    sed -i "s|^PostUp = .*\$|&; ip route replace 10.0.0.0/24 dev wg0|" "$f"
'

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

# Both of those are volatile kernel state, so a host reboot silently removes
# them and re-outages authentication for the whole fleet at once (2026-10-18
# 15:45Z reboot: routers got "connection refused" for 15 hours and every
# captive portal looped). Install the same correction as a boot unit.
if ! systemctl is-active --quiet syntropy-radius-publish.service; then
  echo "installing RADIUS publish boot unit"
  cat >/usr/local/bin/syntropy-radius-publish.sh <<'EOS'
#!/bin/sh
# Deliver public UDP 1812/1813 to the RADIUS container's loopback socket.
sysctl -w net.ipv4.conf.all.route_localnet=1 >/dev/null
for port in 1812 1813; do
  iptables -t nat -C PREROUTING -p udp --dport ${port} -j DNAT --to-destination 127.0.0.1:${port} 2>/dev/null ||
    iptables -t nat -A PREROUTING -p udp --dport ${port} -j DNAT --to-destination 127.0.0.1:${port}
done
EOS
  chmod 0755 /usr/local/bin/syntropy-radius-publish.sh
  echo 'net.ipv4.conf.all.route_localnet = 1' >/etc/sysctl.d/90-syntropy-radius.conf
  cat >/etc/systemd/system/syntropy-radius-publish.service <<'EOS'
[Unit]
Description=Syntropy: publish RADIUS UDP 1812/1813 on the public address
After=docker.service
Requires=docker.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/bin/syntropy-radius-publish.sh

[Install]
WantedBy=multi-user.target
EOS
  systemctl daemon-reload
  systemctl enable --now syntropy-radius-publish.service
fi

# Tunnel RADIUS. 10.0.0.1 is in the wireguard netns and FreeRADIUS is the
# radius container. Destination NAT only, so Packet-Src-IP-Address stays
# 10.0.0.x. route_localnet above is the public 127.0.0.1 path and is not
# used here. No default route. ALLOWEDIPS=0.0.0.0/0 stays the unused-slot
# template; peer AllowedIPs stay the /32 from the API. Docker DNS "radius"
# is re-resolved on every run and by syntropy-tunnel-radius.service on boot.
echo "forwarding tunnel RADIUS 10.0.0.1:1812/1813 without source rewrite"
docker run --rm -i --privileged --pid=host alpine:3.21 \
  sh -c 'apk add --no-cache util-linux >/dev/null && nsenter -t 1 -m -p -- /bin/sh -s' <<'EOS'
set -eu
cat > /usr/local/bin/syntropy-tunnel-radius.sh <<'SCRIPT'
#!/bin/sh
# Destination NAT for tunnel RADIUS. Re-resolved on every ExecStart.
# Do not rewrite the source address. Do not add a default route.
set -eu

ipv4() {
  printf '%s\n' "$1" | grep -Eq '^[0-9]{1,3}(\.[0-9]{1,3}){3}$'
}

echo "tunnel radius: waiting for radius and wireguard"
net=""
radius_id=""
i=0
while [ "$i" -lt 90 ]; do
  net=""
  radius_id=""
  if docker inspect syntropy-os-wireguard >/dev/null 2>&1; then
    for id in $(docker ps -q --filter label=openship.service=radius); do
      rnet=$(docker inspect "$id" --format '{{range $k, $v := .NetworkSettings.Networks}}{{println $k}}{{end}}' | grep '^openship-' | head -n 1 || true)
      [ -n "$rnet" ] || continue
      on_wg=$(docker inspect syntropy-os-wireguard --format '{{range $k, $v := .NetworkSettings.Networks}}{{println $k}}{{end}}' | grep -Fx "$rnet" || true)
      if [ -n "$on_wg" ]; then
        net=$rnet
        radius_id=$id
        break
      fi
    done
  fi
  if [ -n "$radius_id" ]; then
    break
  fi
  i=$((i + 1))
  sleep 2
done
if [ -z "$radius_id" ] || [ -z "$net" ]; then
  echo "tunnel radius: radius is not on the wireguard project network" >&2
  exit 1
fi

radius_ip=$(docker run --rm --network "$net" alpine:3.21 getent hosts radius | awk '$1 ~ /^[0-9.]+$/ {print $1; exit}')
wg_ip=$(docker run --rm --network "$net" alpine:3.21 getent hosts wireguard | awk '$1 ~ /^[0-9.]+$/ {print $1; exit}')
ipv4 "$radius_ip" || { echo "tunnel radius: Docker DNS did not resolve radius" >&2; exit 1; }
ipv4 "$wg_ip" || { echo "tunnel radius: Docker DNS did not resolve wireguard" >&2; exit 1; }

wg_pid=$(docker inspect -f '{{.State.Pid}}' syntropy-os-wireguard)
radius_pid=$(docker inspect -f '{{.State.Pid}}' "$radius_id")
if [ -z "$wg_pid" ] || [ "$wg_pid" = "0" ] || [ -z "$radius_pid" ] || [ "$radius_pid" = "0" ]; then
  echo "tunnel radius: missing network namespace" >&2
  exit 1
fi

bridge_if=$(docker network inspect "$net" --format '{{index .Options "com.docker.network.bridge.name"}}')
if [ -z "$bridge_if" ] || [ "$bridge_if" = "<no value>" ]; then
  bridge_id=$(docker network inspect "$net" --format '{{.Id}}')
  bridge_if=$(printf 'br-%.12s' "$bridge_id")
fi

docker run --rm -i --privileged --pid=host \
  -e WG_PID="$wg_pid" \
  -e RADIUS_PID="$radius_pid" \
  -e RADIUS_IP="$radius_ip" \
  -e WG_IP="$wg_ip" \
  -e BRIDGE_IF="$bridge_if" \
  alpine:3.21 \
  sh -s <<'ALPINE'
set -eu
apk add --no-cache iptables iproute2 >/dev/null
cat > /tmp/tunnel-dnat.sh <<'INNER'
set -eu
iptables -t nat -N SYNTROPY_TUNNEL_RADIUS 2>/dev/null || true
iptables -t nat -F SYNTROPY_TUNNEL_RADIUS
for port in 1812 1813; do
  iptables -t nat -C PREROUTING -d 10.0.0.1/32 -p udp --dport "$port" -j SYNTROPY_TUNNEL_RADIUS 2>/dev/null \
    || iptables -t nat -A PREROUTING -d 10.0.0.1/32 -p udp --dport "$port" -j SYNTROPY_TUNNEL_RADIUS
  iptables -t nat -A SYNTROPY_TUNNEL_RADIUS -p udp --dport "$port" -j DNAT --to-destination "${RADIUS_IP}:${port}"
done
INNER
nsenter -t "$WG_PID" -n -- sh /tmp/tunnel-dnat.sh
nsenter -t "$RADIUS_PID" -n -- ip route replace 10.0.0.0/24 via "$WG_IP"
nsenter -t 1 -n -- ip route replace 10.0.0.0/24 via "$WG_IP" dev "$BRIDGE_IF"
ALPINE

echo "tunnel radius: destination NAT for 10.0.0.1:1812/1813 installed"
SCRIPT
chmod 0755 /usr/local/bin/syntropy-tunnel-radius.sh
cat > /etc/systemd/system/syntropy-tunnel-radius.service <<'UNIT'
[Unit]
Description=Syntropy: DNAT tunnel RADIUS without source rewrite
After=docker.service
Requires=docker.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/bin/syntropy-tunnel-radius.sh

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable syntropy-tunnel-radius.service
systemctl restart syntropy-tunnel-radius.service
EOS

docker stop "$image_container" >/dev/null 2>&1 || true
echo "wireguard and hub-agent are up on ${net}"
