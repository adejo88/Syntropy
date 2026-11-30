#!/usr/bin/env bash
# One-time (idempotent) host preparation for a single-host Syntropy deploy.
# Run as root on a fresh Ubuntu 24.04 VPS:
#
#   ssh root@HOST 'bash -s' < deploy/single-host/bootstrap-host.sh
#
# Does: apt upgrade + unattended-upgrades, timezone, 2G swap, Docker CE
# (official repo, log rotation, live-restore), non-root `deploy` user with
# root's authorized keys, ufw (22,80,443/tcp, 443/udp, WG udp), fail2ban.
# Does NOT touch sshd_config: run harden-ssh.sh only after key login has been
# proven for root and deploy from every workstation.
set -euo pipefail

WG_PORT="${SYNTROPY_WG_PORT:-51820}"
TZ_NAME="${SYNTROPY_TZ:-Africa/Lagos}"
DEPLOY_USER="${SYNTROPY_DEPLOY_USER:-deploy}"
SWAP_SIZE="${SYNTROPY_SWAP_SIZE:-2G}"
export DEBIAN_FRONTEND=noninteractive

[ "$(id -u)" = 0 ] || { echo "run as root" >&2; exit 1; }

echo "== packages"
apt-get update -q
apt-get -q -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold upgrade
apt-get -q -y install ca-certificates curl gnupg ufw fail2ban unattended-upgrades \
  apt-listchanges wireguard-tools jq rsync

echo "== timezone"
timedatectl set-timezone "$TZ_NAME"

echo "== unattended-upgrades"
cat >/etc/apt/apt.conf.d/20auto-upgrades <<'CONF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
APT::Periodic::AutocleanInterval "7";
CONF
systemctl enable --now unattended-upgrades >/dev/null

echo "== swap"
if ! swapon --show=NAME --noheadings | grep -q '^/swapfile$'; then
  [ -f /swapfile ] || { fallocate -l "$SWAP_SIZE" /swapfile; chmod 600 /swapfile; mkswap /swapfile >/dev/null; }
  swapon /swapfile
fi
grep -q '^/swapfile ' /etc/fstab || echo '/swapfile none swap sw 0 0' >>/etc/fstab
cat >/etc/sysctl.d/90-syntropy.conf <<'CONF'
vm.swappiness = 10
CONF
sysctl --system >/dev/null

echo "== docker"
if ! command -v docker >/dev/null; then
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc
  . /etc/os-release
  echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu ${VERSION_CODENAME} stable" \
    >/etc/apt/sources.list.d/docker.list
  apt-get update -q
  apt-get -q -y install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
fi
mkdir -p /etc/docker
cat >/etc/docker/daemon.json <<'CONF'
{
  "log-driver": "json-file",
  "log-opts": { "max-size": "10m", "max-file": "3" },
  "live-restore": true
}
CONF
systemctl enable docker >/dev/null
systemctl restart docker

echo "== deploy user"
id "$DEPLOY_USER" >/dev/null 2>&1 || adduser --disabled-password --gecos "" "$DEPLOY_USER" >/dev/null
usermod -aG docker "$DEPLOY_USER"
install -d -m 700 -o "$DEPLOY_USER" -g "$DEPLOY_USER" "/home/$DEPLOY_USER/.ssh"
install -m 600 -o "$DEPLOY_USER" -g "$DEPLOY_USER" /root/.ssh/authorized_keys "/home/$DEPLOY_USER/.ssh/authorized_keys"

echo "== layout"
install -d -m 750 -o "$DEPLOY_USER" -g "$DEPLOY_USER" /opt/syntropy /opt/syntropy/releases
install -d -m 700 -o "$DEPLOY_USER" -g "$DEPLOY_USER" /opt/syntropy/backups

echo "== firewall"
ufw --force reset >/dev/null
ufw default deny incoming
ufw default allow outgoing
ufw allow 22/tcp comment ssh
ufw allow 80/tcp comment http
ufw allow 443/tcp comment https
ufw allow 443/udp comment http3
ufw allow "${WG_PORT}/udp" comment wireguard
ufw --force enable

echo "== fail2ban"
cat >/etc/fail2ban/jail.d/sshd.local <<'CONF'
[sshd]
enabled = true
backend = systemd
maxretry = 5
findtime = 10m
bantime = 1h
CONF
systemctl enable fail2ban >/dev/null
systemctl restart fail2ban

echo "bootstrap complete: $(docker --version)"
