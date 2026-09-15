#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
  echo "Run as root (for example: sudo $0)." >&2
  exit 1
fi

root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
install -d -m 0755 /etc/systemd/system/asterisk.service.d /etc/systemd/system/cellharbor.service.d
install -m 0644 "$root/systemd/asterisk-usb2.conf" /etc/systemd/system/asterisk.service.d/10-cellharbor-usb2.conf
install -m 0644 "$root/systemd/cellharbor-usb3.conf" /etc/systemd/system/cellharbor.service.d/10-at-port-usb3.conf
install -m 0755 "$root/ddns-go-update" /usr/local/sbin/ddns-go-update
install -m 0644 "$root/systemd/ddns-go-update.service" /etc/systemd/system/ddns-go-update.service

# The included driver is deliberately limited to the Asterisk build it was
# verified against. Do not load an ABI-incompatible channel module.
module="$root/asterisk/modules/linux-amd64/chan_quectel.so"
if [ "$(dpkg --print-architecture)" = amd64 ] && [ -f "$module" ]; then
  case "$(asterisk -V 2>/dev/null || true)" in
    'Asterisk 22.5.2'*)
      install -d -m 0755 /usr/lib/x86_64-linux-gnu/asterisk/modules
      install -m 0644 "$module" /usr/lib/x86_64-linux-gnu/asterisk/modules/chan_quectel.so
      ;;
    *)
      echo "Refusing to install chan_quectel.so: it supports only Asterisk 22.5.2 on linux/amd64." >&2
      echo "Build the driver from deploy/telephony/asterisk/modules/source instead." >&2
      exit 1
      ;;
  esac
fi

install -d -m 0750 /opt/ddns-go /opt/cellharbor/infrastructure
if [ ! -e /opt/ddns-go/compose.yaml ]; then
  install -m 0644 "$root/ddns-go/compose.yaml" /opt/ddns-go/compose.yaml
fi
if [ ! -e /opt/ddns-go/.ddns_go_config.yaml ]; then
  install -m 0600 "$root/ddns-go/ddns-go-config.example.yaml" /opt/ddns-go/.ddns_go_config.yaml
fi
if [ ! -e /opt/cellharbor/infrastructure/acme.json ]; then
  install -m 0600 "$root/acme/acme.example.json" /opt/cellharbor/infrastructure/acme.json
fi

systemctl daemon-reload
echo "Installed safe templates and service policies. Edit the two runtime configuration files before starting ddns-go."
