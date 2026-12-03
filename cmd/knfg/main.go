// Command knfg manages kubeconfigs as named stores.
package main

import (
	"os"

	"github.com/alialjaffer/knfg/internal/knfg"
)

func main() {
	os.Exit(knfg.Main())
}
