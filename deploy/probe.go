// SPDX-License-Identifier: Apache-2.0
// Container health probe for the local TLS listener.
package main

import (
	"net"
	"os"
	"time"
)

func main() {
	c, err := net.DialTimeout("tcp", "127.0.0.1:8443", 2*time.Second)
	if err != nil {
		os.Exit(1)
	}
	c.Close()
}
