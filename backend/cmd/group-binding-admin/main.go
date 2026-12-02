// Command group-binding-admin inspects and manages Authorization nominations
// for LINE group resource binding using operator IAM.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/963sup/line-mini-app-bot/internal/business/authorization/composition"
)

func main() {
	if err := composition.RunGroupBindingAdmin(flag.CommandLine, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
