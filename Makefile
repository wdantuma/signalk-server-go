VERSION=0.0.1
BINARY_NAME=signalk-server-go
FREEBOARD_PACKAGE=@signalk/freeboard-sk
FREEBOARD_VERSION=latest
KIP_PACKAGE=@mxtommy/kip
KIP_VERSION=latest
CANBOARD_VERSION=5.0.1
MAYARA_VERSION=3.21.1
RPI_OS_URL=https://downloads.raspberrypi.com/raspios_lite_arm64/images/raspios_lite_arm64-2026-12-24/2026-12-24-raspios-trixie-arm64-lite.img.xz

# Parameters of the Raspberry Pi image, see the README
RPI_HOSTNAME?=signalk
RPI_PASSWORD?=
RPI_SSH_KEY?=
WIFI_SSID?=
WIFI_PASSWORD?=
WIFI_COUNTRY?=NL
WIFI_IP?=
ETH_IP?=
MMSI?=
SIGNALK_PORT?=3000
NMEA_PORT?=10110
SIGNALK_ARGS?=
export RPI_HOSTNAME RPI_SSH_KEY WIFI_COUNTRY WIFI_IP ETH_IP MMSI SIGNALK_PORT NMEA_PORT SIGNALK_ARGS MAYARA_VERSION RPI_OS_URL
# $(value) so that a $ in a name or password is not expanded
override export WIFI_SSID := $(value WIFI_SSID)
override export WIFI_PASSWORD := $(value WIFI_PASSWORD)
override export RPI_PASSWORD := $(value RPI_PASSWORD)


# url of the package on npm, $(1) package, $(2) version or a tag like latest
tarball_url=$$(wget -qO - https://registry.npmjs.org/$(1)/$(2) | grep -o '"tarball":"[^"]*"' | cut -d '"' -f 4)

.PHONY: webapps
webapps:
	mkdir -p static/${FREEBOARD_PACKAGE} && wget -nv "$(call tarball_url,${FREEBOARD_PACKAGE},${FREEBOARD_VERSION})" -O -|tar -xz -C static/${FREEBOARD_PACKAGE} --strip-components 2 package/public
	mkdir -p static/${KIP_PACKAGE} && wget -nv "$(call tarball_url,${KIP_PACKAGE},${KIP_VERSION})" -O -|tar -xz -C static/${KIP_PACKAGE} --strip-components 2 package/public

build/${BINARY_NAME}: 
	GOARCH=amd64 GOOS=linux go build -o build/${BINARY_NAME} -ldflags="-X 'github.com/wdantuma/signalk-server-go/signalkserver.Version=${VERSION}'" ./cmd/signalk-server-go


build: build/${BINARY_NAME}

buildarm:
	GOARCH=arm GOOS=linux go build -o build/${BINARY_NAME}-arm -ldflags="-X 'github.com/wdantuma/signalk-server-go/signalkserver.Version=${VERSION}'" ./cmd/signalk-server-go

buildarm64:
	GOARCH=arm64 GOOS=linux go build -o build/${BINARY_NAME}-arm64 -ldflags="-X 'github.com/wdantuma/signalk-server-go/signalkserver.Version=${VERSION}'" ./cmd/signalk-server-go

.PHONY: rpi-image
rpi-image: buildarm64
	IMAGE=build/${BINARY_NAME}-rpi4.img ./rpi/build-image.sh

run: build
	./build/${BINARY_NAME} --port 3000 --mmsi 244810236 --file-source  samples/nemo-n2k.txt

debug: build
	./build/${BINARY_NAME} --mmsi 244810236 --debug  --file-source  samples/nemo-n2k.txt

# only the installed webapps are removed from static, charts are left alone
clean:
	go clean
	rm -f build/*
	rm -rf static/@signalk/freeboard-sk static/@mxtommy/kip
