package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/gorilla/handlers"
	"github.com/gorilla/mux"
	"github.com/wdantuma/signalk-server-go/canboat"
	"github.com/wdantuma/signalk-server-go/converter/nmea0183"
	"github.com/wdantuma/signalk-server-go/converter/nmea2000"
	"github.com/wdantuma/signalk-server-go/radar"
	"github.com/wdantuma/signalk-server-go/setup"
	"github.com/wdantuma/signalk-server-go/signalkserver"
	"github.com/wdantuma/signalk-server-go/source"
	"github.com/wdantuma/signalk-server-go/source/ble"
	"github.com/wdantuma/signalk-server-go/source/mayara"
	"github.com/wdantuma/signalk-server-go/source/nmea0183/udp"
	"github.com/wdantuma/signalk-server-go/source/nmea2000/can"
)

type arrayFlag []string

func (s *arrayFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *arrayFlag) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Do stuff here
		log.Println(r.RequestURI)
		// Call the next handler, which can be another middleware in the chain, or the final handler.
		next.ServeHTTP(w, r)
	})
}

func main() {

	ctx := context.Background()
	cfg := tls.Config{}

	var listenPort int = 3000

	enableTls := flag.Bool("tls", false, "Enable tls")
	tlsCertFile := flag.String("tlscert", "", "Tls certificate file")
	tlsKeyFile := flag.String("tlskey", "", "Tls key file")
	serveWebApps := flag.Bool("webapps", true, "Serve webapps")
	version := flag.Bool("version", false, "Show version")
	port := flag.Int("port", listenPort, "Listen port")
	debug := flag.Bool("debug", false, "Enable debugging")
	staticPath := flag.String("webapp-path", "./static", "Path to webapps")
	chartsPath := flag.String("charts-path", "./static", "Path to the charts")
	mmsi := flag.String("mmsi", "", "Vessel MMSI")
	radarUrl := flag.String("radar", "", "Url of a mayara-server to serve the radar API from, e.g. http://127.0.0.1:6502")
	radarControl := flag.Bool("radar-control", false, "Allow clients to control the radar, e.g. switch it to transmit")
	setupMode := flag.Bool("setup", false, "Configure the network of a Raspberry Pi over Bluetooth and stop, exits with 3 when nobody did it in time")
	setupEthernet := flag.String("setup-ethernet", "", "Address of the cabled network to use in the setup when the WiFi does not use it, e.g. 192.168.1.1/24")
	setupButton := flag.Int("setup-button", -1, "With --setup, first wait until the button on this GPIO is held")
	var fileSources arrayFlag
	flag.Var(&fileSources, "file-source", "Path to candump file")
	var canSources arrayFlag
	flag.Var(&canSources, "can", "Source Can device")
	var udpSources arrayFlag
	flag.Var(&udpSources, "udp", "Source Udp device")
	var bleSources arrayFlag
	flag.Var(&bleSources, "ble", "Source Ble device")

	flag.Parse()

	listenPort = *port

	if *setupMode {
		options := setup.Options{Adapter: "hci0", Port: listenPort, Ethernet: *setupEthernet}
		var err error
		if *setupButton >= 0 {
			err = setup.RunButton(ctx, *setupButton, options)
		} else {
			err = setup.Run(ctx, options)
		}
		if errors.Is(err, setup.ErrExpired) {
			log.Print(err)
			os.Exit(3)
		} else if err != nil {
			log.Fatal(err)
		}
		return
	}

	if *tlsCertFile != "" && *tlsKeyFile != "" && *enableTls {
		cert, err := tls.LoadX509KeyPair("cert.pem", "key.pem")
		if err != nil {
			log.Fatal(err)
		}

		cfg.Certificates = append(cfg.Certificates, cert)
	}

	router := mux.NewRouter()
	router.Use((loggingMiddleware))
	router.Use(handlers.CORS(
		handlers.AllowCredentials(),
		handlers.AllowedHeaders([]string{"authorization", "content-type", "dpop"}),
		handlers.AllowedOriginValidator(func(_ string) bool {
			return true
		}),
	))

	signalkServer := signalkserver.NewSignalkServer()
	if *chartsPath != "" {
		signalkServer.SetChartsPath(*chartsPath)
	}
	if *debug {
		signalkServer.SetDebug(true)
		router.Use(loggingMiddleware)
	}
	if *mmsi != "" {
		signalkServer.SetMMSI(*mmsi)
	}

	if *radarUrl != "" {
		u, err := radar.ParseUrl(*radarUrl)
		if err != nil {
			log.Fatal(err)
		}
		signalkServer.SetRadar(u, *radarControl)
		mayaraSource, err := mayara.NewMayaraSource(u, signalkServer)
		if err != nil {
			log.Fatal(err)
		}
		signalkServer.AddSource(mayaraSource)
	}

	if *version {
		fmt.Printf("%s version : %s\n", signalkServer.GetName(), signalkServer.GetVersion())
		fmt.Printf("canboat version : %s\n", canboat.Version)
		fmt.Printf("signalk version : 2.0.0\n")
		return
	}

	n2kConverter, err := nmea2000.NewNmea2000ToSignalk(signalkServer)
	if err != nil {
		log.Fatal(err)
	}
	nmeaConverter, err := nmea0183.NewNmea0183ToSignalk(signalkServer)
	if err != nil {
		log.Fatal(err)
	}

	if len(fileSources) > 0 {
		for _, fs := range fileSources {
			fileSource, err := source.CreateFileSource(fs, n2kConverter, nmeaConverter)
			if err != nil {
				log.Fatal(err)
			} else {
				signalkServer.AddSource(fileSource)
			}
		}
	}

	if len(canSources) > 0 {
		for _, s := range canSources {
			canSource, err := can.NewCanSource(s, n2kConverter)
			if err != nil {
				log.Fatal(err)
			} else {
				signalkServer.AddSource(canSource)
			}
		}
	}

	if len(udpSources) > 0 {
		for _, s := range udpSources {
			udpSource, err := udp.NewUdpSource(s, nmeaConverter)
			if err != nil {
				log.Fatal(err)
			} else {
				signalkServer.AddSource(udpSource)
			}
		}
	}

	if len(bleSources) > 0 {
		for _, s := range bleSources {
			bleSource, err := ble.NewBleSource(s, signalkServer)
			if err != nil {
				log.Fatal(err)
			} else {
				signalkServer.AddSource(bleSource)
			}
		}
	}

	signalkServer.SetupServer(ctx, "", router)

	if *serveWebApps {
		fmt.Printf("Serving webapps from %s\n", *staticPath)
		// setup static file server at /@signalk
		fs := http.FileServer(http.Dir(*staticPath))
		router.PathPrefix("/@signalk").Handler(fs)
		router.PathPrefix("/@mxtommy").Handler(fs)
		router.Handle("/", http.RedirectHandler("/@mxtommy/kip", http.StatusSeeOther))
	}

	if *chartsPath != "" {
		fmt.Printf("Serving charts from %s\n", *chartsPath)
		fs := http.FileServer(http.Dir(*chartsPath))
		router.PathPrefix("/charts").Handler(fs)
	}

	// start listening
	fmt.Printf("Listening on :%d...\n", listenPort)
	server := http.Server{Addr: fmt.Sprintf(":%d", listenPort), Handler: router, TLSConfig: &cfg}
	if *enableTls {
		err := server.ListenAndServeTLS("", "")
		if err != nil {
			log.Fatal(err)
		}
	} else {
		err := server.ListenAndServe()
		if err != nil {
			log.Fatal(err)
		}
	}

	<-ctx.Done()
}
