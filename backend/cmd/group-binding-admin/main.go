// Command group-binding-admin inspects and manages Authorization nominations
// for LINE group resource binding using operator IAM.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/963sup/line-mini-app-bot/internal/business/authorization/adapter/cli"
)

func main() {
	if err := cli.RunGroupBindingAdmin(flag.CommandLine, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
