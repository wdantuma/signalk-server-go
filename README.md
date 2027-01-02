# signalk-server-go

> [!WARNING]
> **This is still work in progress.** That goes for the server, the Raspberry Pi image and the setup app. Only a part of Signal K, NMEA 2000 and NMEA 0183 is supported, there is no access control, and options and behaviour can change. Do not rely on it for navigation.

> [!IMPORTANT]
> **This server does not run Signal K plugins.** It is a separate server in Go, not the [Signal K server for Node.js](https://github.com/SignalK/signalk-server), so the plugins for that one can not be installed. Only webapps that run completely in the browser can be used, like KIP and Freeboard-SK, without the functions in them that need a plugin.

A [Signal K](https://signalk.org/specification/1.7.0/doc/) server in Go. It reads NMEA 2000 and NMEA 0183, serves the webapps [KIP](https://github.com/mxtommy/Kip) and [Freeboard-SK](https://github.com/SignalK/freeboard-sk), and shows the radar on the chart together with [mayara-server](https://github.com/MarineYachtRadar/mayara-server).

It runs on a PC, or on a Raspberry Pi 4 with a [ready to use image](#raspberry-pi-4-image) that is configured with an Android app.

![The demo dashboard of KIP](img/kip.png)

*The demo dashboard of KIP*

![Freeboard-SK with the radar on the chart](img/freeboard-radar.jpg)

*Freeboard-SK with AIS targets and the image of a HALO20+ radar, in the harbour of Makkum. Map © [OpenStreetMap](https://www.openstreetmap.org/copyright) contributors, sea marks © [OpenSeaMap](https://www.openseamap.org) contributors*

Both are made with a recording of the network on board.

## Get started

Go 1.26 or later is needed

```
$ make webapps
$ make build
$ ./build/signalk-server-go --mmsi 244810236 --file-source samples/nemo-n2k.txt
```

Point a browser at [http://localhost:3000/](http://localhost:3000/) for KIP, choose *Load Demo* for its demo dashboards. Freeboard-SK is at [http://localhost:3000/@signalk/freeboard-sk/](http://localhost:3000/@signalk/freeboard-sk/).

- `make webapps` installs the latest versions of the webapps. To get a specific version use e.g. `make webapps FREEBOARD_VERSION=3.6.2 KIP_VERSION=4.8.5`
- `make build` does not replace a server that is already in `build`, remove that first
- `make buildarm64` builds for 64-bit ARM, e.g. a Raspberry Pi with a 64-bit OS, and `make buildarm` for 32-bit ARMv7

## Sources

Every option can be used more than once, also together

| Option | Source |
|---|---|
| `--can can0` | NMEA 2000 from a CAN device with SocketCAN |
| `--udp :10110` | NMEA 0183 over UDP |
| `--file-source <file>` | Recording that is repeated: NMEA 2000 from candump or Actisense, or a pcap file with NMEA 0183 over UDP port 10110. There are some in [samples](samples) |
| `--ble hci0` | Bluetooth LE, only for one type of keel sensor |

Use `--mmsi <mmsi number>` for the MMSI of the vessel, so that its own AIS is not shown as another vessel.

A part of the [PGNs](converter/nmea2000/pgn) of [canboat](https://github.com/canboat/canboat) and many [NMEA 0183 sentences](converter/nmea0183/sentence) for navigation, wind, depth and AIS are supported.

## Radar

The [Signal K radar API](https://github.com/SignalK/signalk-server/blob/master/docs/develop/rest-api/radar_api.md) is served by forwarding to a mayara-server, which gets heading and position from this server

```
$ mayara-server -n ws:127.0.0.1:3000
$ ./build/signalk-server-go --udp :10110 --radar http://127.0.0.1:6502
```

Then switch on the radar in Freeboard-SK, with the button at the right.

- Changed radar settings, targets and radar alarms are received from mayara-server and published on the stream of this server.
- The radar is read only, unless `--radar-control` is given. There is no access control, so with that option everyone on the network can switch the radar to transmit.

To try it without a radar, use a recording with the radar in it for both

```
$ mayara-server -n ws:127.0.0.1:3000 --pcap samples/halo_and_0183.pcap --repeat
$ ./build/signalk-server-go --mmsi 244060807 --file-source samples/halo_and_0183.pcap --radar http://127.0.0.1:6502
```

## All options

```
Usage of ./build/signalk-server-go:
  -ble value
        Source Ble device
  -can value
        Source Can device
  -charts-path string
        Path to the charts (default "./static")
  -debug
        Enable debugging
  -file-source value
        Path to candump file
  -mmsi string
        Vessel MMSI
  -port int
        Listen port (default 3000)
  -radar string
        Url of a mayara-server to serve the radar API from, e.g. http://127.0.0.1:6502
  -radar-control
        Allow clients to control the radar, e.g. switch it to transmit
  -setup
        Configure the network of a Raspberry Pi over Bluetooth and stop, exits with 3 when nobody did it in time
  -setup-button int
        With --setup, first wait until the button on this GPIO is held (default -1)
  -setup-ethernet string
        Address of the cabled network to use in the setup when the WiFi does not use it, e.g. 192.168.1.1/24
  -tls
        Enable tls
  -tlscert string
        Tls certificate file
  -tlskey string
        Tls key file
  -udp value
        Source Udp device
  -version
        Show version
  -webapp-path string
        Path to webapps (default "./static")
  -webapps
        Serve webapps (default true)
```

The `--setup` options are for the [Raspberry Pi image](#raspberry-pi-4-image). They change the network, name and password of the computer, do not use them on a PC.

## Raspberry Pi 4 image

An SD card image with signalk-server-go, mayara-server and the webapps, for a Raspberry Pi 4 (2 GB) between the cabled network on board and the WiFi router

![The Raspberry Pi between the WiFi and the cabled network](img/network.svg)

```
$ make webapps
$ make rpi-image
$ make setup-app
```

`make rpi-image` needs `debugfs`, `e2fsck`, `resize2fs` (e2fsprogs), `sfdisk`, `xz` and `wget`, but no root.

Write `build/signalk-server-go-rpi4.img` to an SD card, e.g. with Raspberry Pi Imager without its own settings. Switch the Raspberry Pi on, set the name, WiFi and MMSI with the [setup app](#setup-app), and point a browser on the WiFi at `http://<name>.local:3000`. The same image can be used for any number of Raspberry Pis.

These optional parameters of `make rpi-image` are for what is not in the setup app, e.g. `make rpi-image WIFI_COUNTRY=DE`

| Parameter | Default | |
|---|---|---|
| `RPI_SSH_KEY` | | File with a public key for user `pi` |
| `WIFI_COUNTRY` | `NL` | Country for the WiFi channels |
| `ETH_IP` | | Address on the cabled network, e.g. `192.168.5.1/24`. Without it, or when the WiFi uses that network, the setup chooses one |
| `SIGNALK_PORT` | `3000` | Port of signalk-server-go |
| `NMEA_PORT` | `10110` | UDP port with the NMEA 0183 sentences |
| `SIGNALK_ARGS` | | Extra arguments for signalk-server-go, e.g. `--radar-control` |
| `SETUP_GPIO` | `17` | GPIO of an optional button for the [setup app](#setup-app), empty for no button |

- Cabled network: a DHCP server for the upper half of the network (`.128` to `.254`), the lower half is for fixed addresses. There is no firewall. Make sure there is no other DHCP server.
- WiFi: only signalk-server-go can be reached, next to mDNS and ping. mayara-server and ssh are for the cabled network only.
- There is no routing between the two networks.

### Setup app

After the first boot the Raspberry Pi waits until it has been configured over Bluetooth, with an Android app

![The setup app: check the light, name and MMSI, choose the WiFi, done](img/setup-app.png)

- `make setup-app` creates `build/signalk-setup.apk` for 64-bit ARM phones with Android 8 or later. It needs only docker with buildx, the first time it downloads several GB. Install it with `adb install build/signalk-setup.apk`, or open it on the phone.
- The setup is possible during 15 minutes after the Raspberry Pi is switched on, the green light is on during that time. When it is not done by then, switch it off and on again.
- The app finds the Raspberry Pi, and the green light blinks when it is connected. Check that before you enter a password.
- Then it asks for the name of the Raspberry Pi, the MMSI and a login password. Give every Raspberry Pi another name.
- The login password is optional, it is only for user `pi` with ssh or on the console. Without it, and without `RPI_SSH_KEY`, nobody can log in.
- Then it shows the WiFi networks the Raspberry Pi can see. Choose one and enter the password. WiFi with WEP or a user name (802.1X), and hidden networks, are not supported.
- When the WiFi is connected, the cabled network gets `ETH_IP`, or the first of `192.168.1.1/24`, `192.168.2.1/24` and `10.10.10.1/24` that does not overlap the WiFi. Then the DHCP server, mayara-server and signalk-server-go are started, and from then on at every boot.
- When it fails, e.g. with a wrong password, the Raspberry Pi keeps waiting and it can be tried again.
- To change it later, connect a button between GPIO 17 (pin 11) and ground (e.g. pin 9) and hold it for 3 seconds. That gives another 15 minutes. Until the new setup succeeds the old one stays in use.

The passwords are encrypted with AES-256-GCM, with keys from an X25519 key exchange, so someone who listens can not get them. Nothing proves that the other side is really your Raspberry Pi or your phone, that is what the limited time and the light are for.

The setup runs at boot as long as `/var/lib/signalk-setup/pending` exists, it is removed after a successful setup.
