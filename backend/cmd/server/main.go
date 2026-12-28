// Command server runs the market forecasting API, the twice-daily scheduler
// and serves the React UI. With a flag it does one job in the terminal
// instead; see -help.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/sodiq/financial-market/backend/internal/config"
)

func main() {
	getenv, err := config.DotEnv(os.LookupEnv, ".env", "../.env")
	if err == nil {
		err = run(context.Background(), os.Args, getenv, os.Stdout, os.Stderr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
