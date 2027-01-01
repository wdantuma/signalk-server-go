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

