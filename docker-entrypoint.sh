#!/bin/sh
set -e

mkdir -p /dev/net

if [ ! -e /dev/net/tun ]; then
    echo "Creating /dev/net/tun..."
    mknod /dev/net/tun c 10 200
    chmod 0666 /dev/net/tun
else
    echo "/dev/net/tun already exists"
fi

exec /usr/local/bin/xmonitor "$@"
