// SPDX-License-Identifier: Apache-2.0
// Create a loopback-only development identity without printing secrets.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"time"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func save(name string, data []byte, mode os.FileMode) {
	f, err := os.OpenFile("deploy/local/"+name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	check(err)
	_, err = f.Write(data)
	check(err)
	check(f.Close())
}
func main() {
	check(os.Mkdir("deploy/local", 0700))
	check(os.Mkdir("deploy/local/tls", 0755))
	check(os.Mkdir("deploy/local/config", 0755))
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	check(err)
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"}, DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	check(err)
	private, err := x509.MarshalECPrivateKey(key)
	check(err)
	save("tls/tls.key", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: private}), 0644)
	save("tls/tls.crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0644)
	token := []byte(rand.Text())
	save("token.txt", token, 0600)
	save("config/catalog.json", []byte(fmt.Sprintf(`{"principals":{"developer":{"tokenSha256":"%x"}},"namespaces":{"test":{"publishers":["developer"],"readers":["developer"]}},"entries":[]}`, sha256.Sum256(token))), 0644)
	save("client.json", []byte(`{"registries":[{"name":"local","url":"https://127.0.0.1:18444","ca":"deploy/local/tls/tls.crt","tokenEnv":"SYSPI_LOCAL_TOKEN","defaultPublish":true}]}`), 0600)
}
