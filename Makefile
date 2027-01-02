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
RPI_SSH_KEY?=
WIFI_COUNTRY?=NL
ETH_IP?=
SIGNALK_PORT?=3000
NMEA_PORT?=10110
SIGNALK_ARGS?=
SETUP_GPIO?=17
export RPI_SSH_KEY WIFI_COUNTRY ETH_IP SIGNALK_PORT NMEA_PORT SIGNALK_ARGS SETUP_GPIO MAYARA_VERSION RPI_OS_URL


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

# The Android app to configure a Raspberry Pi with the image, needs docker with buildx
.PHONY: setup-app
setup-app:
	docker build --output build setup-app

run: build
	./build/${BINARY_NAME} --port 3000 --mmsi 244810236 --file-source  samples/nemo-n2k.txt

debug: build
	./build/${BINARY_NAME} --mmsi 244810236 --debug  --file-source  samples/nemo-n2k.txt

# only the installed webapps are removed from static, charts are left alone
clean:
	go clean
	rm -f build/*
	rm -rf static/@signalk/freeboard-sk static/@mxtommy/kip
