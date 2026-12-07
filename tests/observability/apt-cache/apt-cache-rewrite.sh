#!/usr/bin/env bash
# apt-cache-rewrite.sh — rewrite apt source URIs to route through apt-cacher-ng.
#
# Provides rewrite_apt_uri, used by the e2e VM plumbing to point apt sources at
# the host's apt-cacher-ng (port 3142). The scheme is stripped and the original
# mirror path becomes the proxy path, e.g.
#   https://archive.ubuntu.com/ubuntu -> http://<host-ip>:3142/archive.ubuntu.com/ubuntu
set -euo pipefail

# Rewrite an apt source URI to route through apt-cacher-ng on the given host.
# $1 = original source URI (e.g. https://archive.ubuntu.com/ubuntu)
# $2 = host IP reachable from the VM (e.g. 192.168.101.5)
# Echoes the proxied URI.
rewrite_apt_uri() {
	local uri=$1 host_ip=$2
	# Strip any leading scheme so the mirror path becomes the proxy path.
	local path=${uri#*://}
	echo "http://${host_ip}:3142/${path}"
}
