#!/bin/sh
set -eu
cd "$(dirname "$0")"
swiftc -O -import-objc-header ui.h -Xcc "-I$(xcrun --show-sdk-path)/usr/include/libxml2" main.swift Graphics.swift Offline.swift -lncurses -lxml2 -o "${1:-nnw}"
