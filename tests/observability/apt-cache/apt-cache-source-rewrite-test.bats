#!/usr/bin/env bats
# apt-cache-source-rewrite-test.bats — hermetic test of apt source URI rewriting.
#
# Asserts rewrite_apt_uri produces correct proxy URIs for Ubuntu and vendor
# sources. No Multipass, Docker, or network required.

setup() {
	source "$BATS_TEST_DIRNAME/apt-cache-rewrite.sh"
}

HOST_IP="192.168.101.5"

@test "rewrites ubuntu https source to cache proxy" {
	result="$(rewrite_apt_uri "https://archive.ubuntu.com/ubuntu" "$HOST_IP")"
	[ "$result" = "http://${HOST_IP}:3142/archive.ubuntu.com/ubuntu" ]
}

@test "rewrites ubuntu http source to cache proxy" {
	result="$(rewrite_apt_uri "http://archive.ubuntu.com/ubuntu" "$HOST_IP")"
	[ "$result" = "http://${HOST_IP}:3142/archive.ubuntu.com/ubuntu" ]
}

@test "rewrites google chrome vendor source to cache proxy" {
	result="$(rewrite_apt_uri "https://dl.google.com/linux/chrome/deb/" "$HOST_IP")"
	[ "$result" = "http://${HOST_IP}:3142/dl.google.com/linux/chrome/deb/" ]
}

@test "rewrites microsoft vscode vendor source to cache proxy" {
	result="$(rewrite_apt_uri "https://packages.microsoft.com/repos/code/stable" "$HOST_IP")"
	[ "$result" = "http://${HOST_IP}:3142/packages.microsoft.com/repos/code/stable" ]
}

@test "passes through a uri without a scheme" {
	result="$(rewrite_apt_uri "archive.ubuntu.com/ubuntu" "$HOST_IP")"
	[ "$result" = "http://${HOST_IP}:3142/archive.ubuntu.com/ubuntu" ]
}
