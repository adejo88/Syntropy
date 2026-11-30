#!/usr/bin/env bash
# Key-only SSH. Run ONLY after key login works for root and deploy from every
# workstation, from a session you keep open until a fresh login succeeds.
set -euo pipefail
[ "$(id -u)" = 0 ] || { echo "run as root" >&2; exit 1; }
for u in root "${SYNTROPY_DEPLOY_USER:-deploy}"; do
  h=$(getent passwd "$u" | cut -d: -f6)
  [ -s "$h/.ssh/authorized_keys" ] || { echo "no authorized_keys for $u; refusing" >&2; exit 1; }
done
cat >/etc/ssh/sshd_config.d/10-syntropy-hardening.conf <<'CONF'
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin prohibit-password
PubkeyAuthentication yes
PermitEmptyPasswords no
X11Forwarding no
MaxAuthTries 4
LoginGraceTime 30
CONF
# cloud-init drop-ins may re-enable passwords; first match wins in sshd.
for f in /etc/ssh/sshd_config.d/*.conf; do
  [ "$f" = /etc/ssh/sshd_config.d/10-syntropy-hardening.conf ] && continue
  sed -i -E 's/^\s*(PasswordAuthentication|PermitRootLogin|KbdInteractiveAuthentication)\b/# disabled by syntropy: &/' "$f"
done
sshd -t
systemctl reload ssh
sshd -T | grep -Ei '^(passwordauthentication|permitrootlogin|kbdinteractiveauthentication|pubkeyauthentication) '
