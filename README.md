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
$ make rpi-image RPI_HOSTNAME=myboat RPI_PASSWORD=<password> WIFI_SSID=<name> WIFI_PASSWORD=<password> WIFI_IP=192.168.8.0/24 MMSI=<mmsi number>
```

Write `build/signalk-server-go-rpi4.img` to an SD card, e.g. with Raspberry Pi Imager without its own settings, and point a browser on the WiFi at `http://myboat.local:3000`. The image has the WiFi password in it, so keep it private.

| Parameter | Default | |
|---|---|---|
| `RPI_HOSTNAME` | `signalk` | Name on both networks, without `.local` |
| `RPI_PASSWORD` | required | Password of user `pi` |
| `RPI_SSH_KEY` | | File with a public key for user `pi` |
| `WIFI_SSID` | required | Name of the WiFi network |
| `WIFI_PASSWORD` | | Empty for an open network. Make drops a space at the start, set it in the environment in that case |
| `WIFI_IP` | required | Network of the WiFi router, e.g. `192.168.8.0/24`. With the address of a host, e.g. `192.168.8.20/24`, the Raspberry Pi gets that fixed address instead of one from the router |
| `WIFI_COUNTRY` | `NL` | Country for the WiFi channels |
| `ETH_IP` | `192.168.1.1/24` | Address on the cabled network. When the WiFi uses that network the default is `192.168.2.1/24` or `10.10.10.1/24` |
| `MMSI` | | MMSI of the vessel |
| `SIGNALK_PORT` | `3000` | Port of signalk-server-go |
| `NMEA_PORT` | `10110` | UDP port with the NMEA 0183 sentences |
| `SIGNALK_ARGS` | | Extra arguments for signalk-server-go, e.g. `--radar-control` |

- Cabled network: a DHCP server for the upper half of the network (`.128` to `.254`), the lower half is for fixed addresses. There is no firewall. Make sure there is no other DHCP server.
- WiFi: only signalk-server-go can be reached, next to mDNS and ping. mayara-server and ssh are for the cabled network only.
- There is no routing between the two networks.

It needs `debugfs`, `e2fsck`, `resize2fs` (e2fsprogs), `sfdisk`, `xz`, `wget` and `openssl`, but no root.
