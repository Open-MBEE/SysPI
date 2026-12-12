// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Open-MBEE/SysPI/internal/registry"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := flag.String("listen", "127.0.0.1:8443", "HTTPS listen address")
	catalog := flag.String("catalog", "", "registry catalog JSON")
	root := flag.String("storage", "", "directory containing the published KPARs")
	cert := flag.String("tls-cert", "", "server certificate PEM")
	key := flag.String("tls-key", "", "server private key PEM")
	ca := flag.String("client-ca", "", "optional CA PEM for client certificates")
	flag.Parse()
	if *catalog == "" || *root == "" || *cert == "" || *key == "" || flag.NArg() != 0 {
		return fmt.Errorf("-catalog, -storage, -tls-cert and -tls-key are required")
	}
	file, err := os.Open(*catalog)
	if err != nil {
		return err
	}
	defer file.Close()
	var config registry.Config
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return err
	}
	handler, err := registry.New(*root, config)
	if err != nil {
		return err
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if *ca != "" {
		pem, err := os.ReadFile(*ca)
		if err != nil {
			return err
		}
		tlsConfig.ClientCAs = x509.NewCertPool()
		if !tlsConfig.ClientCAs.AppendCertsFromPEM(pem) {
			return fmt.Errorf("invalid client CA certificate PEM")
		}
		tlsConfig.ClientAuth = tls.VerifyClientCertIfGiven
	}
	server := &http.Server{Addr: *addr, Handler: handler, TLSConfig: tlsConfig,
		ReadTimeout: 5 * time.Minute, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, WriteTimeout: 5 * time.Minute}
	return server.ListenAndServeTLS(*cert, *key)
}
