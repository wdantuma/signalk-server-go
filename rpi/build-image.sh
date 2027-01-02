#!/bin/bash
# Creates a Raspberry Pi 4 image with signalk-server-go and mayara-server from
# Raspberry Pi OS Lite. Needs no root, the files are written with debugfs.
# The parameters come from the environment, see the rpi-image target in the Makefile.
set -euo pipefail
export LC_ALL=C PATH="$PATH:/usr/sbin:/sbin"

fail() { echo "rpi-image: $*" >&2; exit 1; }

ip2int() {
	local IFS=. a b c d
	read -r a b c d <<<"$1"
	echo $(((a << 24) + (b << 16) + (c << 8) + d))
}
int2ip() { echo "$(($1 >> 24 & 255)).$(($1 >> 16 & 255)).$(($1 >> 8 & 255)).$(($1 & 255))"; }
check_cidr() { # name value
	local o='(25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])'
	[[ $2 =~ ^$o\.$o\.$o\.$o/([89]|1[0-9]|2[0-8])$ ]] || fail "$1 must be an address with a prefix length from 8 to 28, e.g. 192.168.8.0/24, not '$2'"
}
mask() { echo $((0xffffffff << (32 - ${1#*/}) & 0xffffffff)); }
network() { echo $(($(ip2int "${1%/*}") & $(mask "$1"))); }
overlap() {
	local m=$(($(mask "$1") & $(mask "$2")))
	(((($(ip2int "${1%/*}") ^ $(ip2int "${2%/*}")) & m) == 0))
}
check_host() { # name value, the address may not be the network or broadcast address
	local host=$(($(ip2int "${2%/*}") - $(network "$2")))
	((host > 0 && host < (0xffffffff ^ $(mask "$2")))) || fail "$1 $2 is not the address of a host"
}

for tool in debugfs e2fsck resize2fs sfdisk xz wget openssl sha256sum; do
	command -v $tool >/dev/null || fail "$tool is not installed"
done

# Parameters
[[ $RPI_HOSTNAME =~ ^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$ ]] || fail "RPI_HOSTNAME may only have a-z, 0-9 and -, without .local"
[ -n "$RPI_PASSWORD" ] || fail "RPI_PASSWORD is required, the password of user pi"
[ -n "$WIFI_SSID" ] && ((${#WIFI_SSID} <= 32)) || fail "WIFI_SSID is required, at most 32 bytes"
[ -z "$WIFI_PASSWORD" ] || { ((${#WIFI_PASSWORD} >= 8 && ${#WIFI_PASSWORD} <= 63)) && [[ $WIFI_PASSWORD != *[![:print:]]* ]]; } || fail "WIFI_PASSWORD must have 8 to 63 characters"
[[ $WIFI_COUNTRY =~ ^[A-Z]{2}$ ]] || fail "WIFI_COUNTRY must be a country code, e.g. NL"
[ -n "$WIFI_IP" ] || fail "WIFI_IP is required, the network of the WiFi router, e.g. 192.168.8.0/24"
check_cidr WIFI_IP "$WIFI_IP"
[[ $MMSI =~ ^([0-9]{9})?$ ]] || fail "MMSI must have 9 digits"
for p in SIGNALK_PORT NMEA_PORT; do
	[[ ${!p} =~ ^[1-9][0-9]{3,4}$ ]] && ((${!p} >= 1024 && ${!p} <= 65535)) || fail "$p must be a port from 1024 to 65535"
done
[[ $SIGNALK_ARGS != *[\"\\\$\`\|\&]* && $SIGNALK_ARGS != *$'\n'* ]] || fail "SIGNALK_ARGS may not have quotes, \\, \$, | or &"
[ -z "$RPI_SSH_KEY" ] || [ -f "$RPI_SSH_KEY" ] || fail "RPI_SSH_KEY: $RPI_SSH_KEY not found"

# The cabled network has to be another one than the WiFi
if [ -z "$ETH_IP" ]; then
	ETH_IP=192.168.1.1/24
	! overlap "$ETH_IP" "$WIFI_IP" || ETH_IP=192.168.2.1/24
	! overlap "$ETH_IP" "$WIFI_IP" || ETH_IP=10.10.10.1/24
fi
check_cidr ETH_IP "$ETH_IP"
check_host ETH_IP "$ETH_IP"
! overlap "$ETH_IP" "$WIFI_IP" || fail "the cabled network $ETH_IP overlaps the WiFi network $WIFI_IP"
ETH_NETMASK=$(int2ip "$(mask "$ETH_IP")")
# The upper half of the network is for DHCP, the lower half for fixed addresses
eth_size=$((1 << (32 - ${ETH_IP#*/})))
DHCP_START=$(int2ip $(($(network "$ETH_IP") + eth_size / 2)))
DHCP_END=$(int2ip $(($(network "$ETH_IP") + eth_size - 2)))
(($(ip2int "${ETH_IP%/*}") < $(ip2int "$DHCP_START"))) || fail "ETH_IP must be in the lower half of its network, the upper half is for DHCP"

[ -f static/@signalk/freeboard-sk/index.html ] && [ -f static/@mxtommy/kip/index.html ] || fail "no webapps in static, run make webapps first"

# Downloads
mkdir -p build
os=build/${RPI_OS_URL##*/}
if [ ! -f "$os" ]; then
	echo "Downloading $RPI_OS_URL"
	wget -nv "$RPI_OS_URL" -O "$os.part"
	mv "$os.part" "$os"
fi
sum=$(wget -qO - "$RPI_OS_URL.sha256" || cat "$os.sha256") || fail "no checksum for $os"
echo "${sum%% *}  $os" | sha256sum -c --quiet || fail "$os is damaged, remove it and try again"
echo "$sum" >"$os.sha256"
mayara=build/mayara-server-v${MAYARA_VERSION}-aarch64-unknown-linux-musl.tar.gz
if [ ! -f "$mayara" ]; then
	wget -nv "https://github.com/MarineYachtRadar/mayara-server/releases/download/v${MAYARA_VERSION}/${mayara##*/}" -O "$mayara.part"
	mv "$mayara.part" "$mayara"
fi

# The image has the WiFi password in it
umask 077
work=$(mktemp -d build/rpi-image.XXXXXX)
trap 'rm -rf "$work"' EXIT
root=$work/root

# Collect the files
umask 022
mkdir "$root"
cp -r rpi/rootfs/. "$root"
find "$root" -type f -exec sed -i \
	-e "s|@HOSTNAME@|$RPI_HOSTNAME|g" -e "s|@ETH_IP@|$ETH_IP|g" -e "s|@ETH_NETMASK@|$ETH_NETMASK|g" \
	-e "s|@DHCP_START@|$DHCP_START|g" -e "s|@DHCP_END@|$DHCP_END|g" -e "s|@WIFI_COUNTRY@|$WIFI_COUNTRY|g" \
	-e "s|@SIGNALK_PORT@|$SIGNALK_PORT|g" -e "s|@NMEA_PORT@|$NMEA_PORT|g" -e "s|@MMSI@|$MMSI|g" \
	-e "s|@SIGNALK_ARGS@|$SIGNALK_ARGS|g" {} +
mkdir -p "$root/opt/signalk-server-go" "$root/opt/mayara" "$root/var/lib/NetworkManager" "$root/etc/cloud"
cp build/signalk-server-go-arm64 "$root/opt/signalk-server-go/signalk-server-go"
cp -r static "$root/opt/signalk-server-go/static"
tar -xzf "$mayara" -C "$root/opt/mayara" --no-same-owner mayara-server
chmod 755 "$root/opt/signalk-server-go/signalk-server-go" "$root/opt/mayara/mayara-server"
echo "$RPI_HOSTNAME" >"$root/etc/hostname"
printf '[main]\nWirelessEnabled=true\n' >"$root/var/lib/NetworkManager/NetworkManager.state"
# Everything cloud-init could set is already in the image
touch "$root/etc/cloud/cloud-init.disabled"

# The name as bytes and the password escaped, so that they can have any character
{
	printf '[connection]\nid=wifi\ntype=wifi\ninterface-name=wlan0\n\n'
	printf '[wifi]\nmode=infrastructure\npowersave=2\nssid=%s\n\n' "$(printf %s "$WIFI_SSID" | od -An -v -tu1 | tr -s ' \n' ';' | sed 's/^;//; s/;*$/;/')"
	if [ -n "$WIFI_PASSWORD" ]; then
		psk=${WIFI_PASSWORD//\\/\\\\}
		printf '[wifi-security]\nkey-mgmt=wpa-psk\npsk=%s\n\n' "${psk// /\\s}"
	fi
	if (($(ip2int "${WIFI_IP%/*}") == $(network "$WIFI_IP"))); then
		printf '[ipv4]\nmethod=auto\n'
	else
		check_host WIFI_IP "$WIFI_IP"
		printf '[ipv4]\nmethod=manual\naddress1=%s\n' "$WIFI_IP"
	fi
} >"$root/etc/NetworkManager/system-connections/wifi.nmconnection"

# The partitions
echo "Unpacking ${os##*/}"
umask 077
img=$work/image
xz -dcT0 "$os" >"$img"
start=$(sfdisk -d "$img" | sed -n 's/.*2 : start= *\([0-9]*\).*/\1/p')
size=$(sfdisk -d "$img" | sed -n 's/.*2 : start=.*size= *\([0-9]*\).*/\1/p')
[ -n "$start" ] && [ -n "$size" ] || fail "no root partition found in $os"
extra=$(($(du -sm "$root" | cut -f1) * 2048)) # in sectors, the space the files need
fs=$work/fs
dd if="$img" of="$fs" bs=4M iflag=skip_bytes,count_bytes skip=$((start * 512)) count=$((size * 512)) conv=sparse status=none
truncate -s $(((size + extra) * 512)) "$fs"
e2fsck -fy "$fs" >/dev/null 2>&1 || [ $? -le 1 ]
resize2fs "$fs" >/dev/null 2>&1

fscat() { debugfs -R "cat $1" "$fs" 2>/dev/null; }

# Name and user
fscat /etc/hosts | sed "s/^\(127\.0\.1\.1[[:space:]]*\).*/\1$RPI_HOSTNAME/" >"$root/etc/hosts"
grep -q "^127.0.1.1.*$RPI_HOSTNAME" "$root/etc/hosts" || fail "could not set the host name"
hash=$(printf %s "$RPI_PASSWORD" | openssl passwd -6 -stdin)
fscat /etc/shadow | sed "s|^pi:[^:]*:|pi:$hash:|" >"$root/etc/shadow"
fscat /etc/passwd | sed '/^pi:/s|:[^:]*$|:/bin/bash|' >"$root/etc/passwd"
grep -qF "pi:$hash:" "$root/etc/shadow" && grep -q '^pi:.*:/bin/bash$' "$root/etc/passwd" || fail "could not set the password of user pi"
if [ -n "$RPI_SSH_KEY" ]; then
	mkdir -p "$root/home/pi/.ssh"
	cp "$RPI_SSH_KEY" "$root/home/pi/.ssh/authorized_keys"
fi

# Write the files
links=(
	"/etc/systemd/system/multi-user.target.wants/signalk-server-go.service /etc/systemd/system/signalk-server-go.service"
	"/etc/systemd/system/multi-user.target.wants/mayara-server.service /etc/systemd/system/mayara-server.service"
	"/etc/systemd/system/multi-user.target.wants/dhcp-ethernet.service /etc/systemd/system/dhcp-ethernet.service"
	"/etc/systemd/system/multi-user.target.wants/ssh.service /usr/lib/systemd/system/ssh.service"
	"/etc/systemd/system/sysinit.target.wants/nftables.service /usr/lib/systemd/system/nftables.service"
	"/etc/systemd/system/getty.target.wants/getty@tty1.service /usr/lib/systemd/system/getty@.service"
)
{
	# No dialog for a new user on the first boot
	echo "rm /etc/systemd/system/multi-user.target.wants/userconfig.service"
	echo "rm /etc/ssh/sshd_config.d/rename_user.conf"
	(cd "$root" && find . -mindepth 1 -type d -printf 'mkdir "/%P"\n')
	(cd "$root" && find . -type f -printf '%P\n') | while IFS= read -r f; do
		mode=0100644
		case $f in
		etc/NetworkManager/system-connections/* | home/pi/.ssh/*) mode=0100600 ;;
		etc/shadow) mode=0100640 ;;
		opt/*/signalk-server-go | opt/*/mayara-server) mode=0100755 ;;
		esac
		printf 'rm "/%s"\nwrite "%s" "/%s"\nsif "/%s" mode %s\nsif "/%s" uid 0\nsif "/%s" gid 0\n' "$f" "$root/$f" "$f" "$f" $mode "$f" "$f"
	done
	echo "mkdir /etc/systemd/system/getty.target.wants"
	for l in "${links[@]}"; do
		echo "rm ${l% *}"
		echo "symlink ${l% *} ${l#* }"
	done
	echo "sif /etc/shadow gid 42"
	if [ -n "$RPI_SSH_KEY" ]; then
		for f in /home/pi/.ssh /home/pi/.ssh/authorized_keys; do
			printf 'sif %s uid 1000\nsif %s gid 1000\n' $f $f
		done
		echo "sif /home/pi/.ssh mode 040700"
	fi
} >"$work/commands"
debugfs -w -f "$work/commands" "$fs" >"$work/log" 2>&1 || fail "debugfs failed"

# debugfs does not report errors, so read everything back
mkdir "$work/check"
(cd "$root" && find . -mindepth 1 -type d -printf '%P\0') | (cd "$work/check" && xargs -0 mkdir -p)
(cd "$root" && find . -type f -printf '%P\n') | while IFS= read -r f; do
	printf 'dump "/%s" "%s"\n' "$f" "$work/check/$f"
done >"$work/commands"
debugfs -f "$work/commands" "$fs" >/dev/null 2>&1
diff -r "$root" "$work/check" >&2 || fail "the files in the image are not right"
for l in "${links[@]}"; do
	debugfs -R "stat ${l% *}" "$fs" 2>/dev/null | grep -qF "\"${l#* }\"" || fail "link ${l% *} is missing in the image"
done
! debugfs -R "ls /etc/systemd/system/multi-user.target.wants" "$fs" 2>/dev/null | grep -q userconfig || fail "could not switch off the user dialog"
e2fsck -fn "$fs" >/dev/null 2>&1 || fail "the file system in the image is damaged"

# Put the root partition back
truncate -s $(((start + size + extra) * 512)) "$img"
echo ", +" | sfdisk -q --no-reread -N 2 "$img" >/dev/null
dd if="$fs" of="$img" bs=4M oflag=seek_bytes seek=$((start * 512)) conv=notrunc status=none

mv "$img" "$IMAGE"
cat <<EOF
Created $IMAGE
  Signal K       http://$RPI_HOSTNAME.local:$SIGNALK_PORT
  WiFi           $WIFI_SSID, $WIFI_IP
  Cabled network $ETH_IP, DHCP from $DHCP_START to $DHCP_END
  Login          ssh pi@$RPI_HOSTNAME.local, from the cabled network only
EOF
