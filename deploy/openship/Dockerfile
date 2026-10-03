# One-shot used by the OpenShip project. The image only needs a Docker client
# and this script. The script talks to the host daemon through the mounted socket.
FROM docker:27-cli
COPY ensure-wireguard.sh /ensure-wireguard.sh
RUN chmod 755 /ensure-wireguard.sh
ENTRYPOINT ["/bin/sh", "/ensure-wireguard.sh"]
