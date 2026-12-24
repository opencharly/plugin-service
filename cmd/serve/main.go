// Command serve runs the plugin as a file of its own, on the descriptors core hands it (D-PROTO-2).
package main

import (
	service "github.com/opencharly/plugin-service"
	"github.com/opencharly/spec/transport"
)

func main() { transport.Serve(service.NewServer()) }
