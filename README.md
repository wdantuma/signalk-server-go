# signalk-server-go

Start of a [signal K](https://signalk.org/specification/1.7.0/doc/) server implemented in go 

First only a n2k can source will be implemented with a subset of [canboat](https://github.com/canboat/canboat) supported PGN's 


## Dependencies

go 1.20

## Get started

### signalk-server-go

Get the webapps [Freeboard-sk](https://github.com/SignalK/freeboard-sk) and [KIP](https://github.com/mxtommy/Kip)

```
$ make webapps
```
This installs the latest versions, to get a specific version use e.g. `make webapps FREEBOARD_VERSION=3.6.2 KIP_VERSION=4.8.5`

They are served at `/@signalk/freeboard-sk/` and `/@mxtommy/kip/`

```
$ make build
```
or
```
$ make buildarm
```
For a ARMv6 target

or
```
$ make buildarm64
```
For a 64-bit ARM target, e.g. a Raspberry Pi with a 64-bit OS

Run the server
```
$ ./build/signalk-server-go --file-source samples/nemo-n2k.txt
```

Point a browser at [http://localhost:3000/](https://localhost:3000/)

![Screenshot](img/screenshot.jpg)


For live data with a can device with socketcan support

```
./build//signalk-server-go --source can0
```

If you have an AIS connected to the N2K network

```
./build/signalk-server-go --mmsi <mmsi number> --source can0
```

Radar

The [Signal K radar API](https://github.com/SignalK/signalk-server/blob/master/docs/develop/rest-api/radar_api.md) is served by forwarding to a [mayara-server](https://github.com/MarineYachtRadar/mayara-server), which gets heading and position from this server

```
mayara-server -n ws:127.0.0.1:3000
./build/signalk-server-go --radar http://127.0.0.1:6502
```

Changed radar settings, targets and radar alarms are received from mayara-server and published on the stream of this server

The radar is read only, unless `--radar-control` is given. There is no access control, so with that option everyone on the network can switch the radar to transmit

More options

```
$ build/signalk-server-go --help
Usage of build/signalk-server-go:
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
  -source value
        Source Can device
  -tls
        Enable tls
  -tlscert string
        Tls certificate file
  -tlskey string
        Tls key file
  -version
        Show version
  -webapp-path string
        Path to webapps (default "./static")
  -webapps
        Serve webapps (default true)
```


## Raspberry Pi 4 image

Create an SD card image with signalk-server-go, [mayara-server](https://github.com/MarineYachtRadar/mayara-server) and the webapps, for a Raspberry Pi 4 (2 GB) between the cabled network on board and the WiFi router

```
 radar ------------+
                   |
 NMEA 0183 (UDP) --+-- eth0 Raspberry Pi wlan0 -- WiFi router -- phones, tablets
```

```
$ make webapps
$ make rpi-image
$ make setup-app
```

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

The image needs `debugfs`, `e2fsck`, `resize2fs` (e2fsprogs), `sfdisk`, `xz` and `wget`, but no root.
