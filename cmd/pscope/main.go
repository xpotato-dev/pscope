package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

type statusView struct {
	Schema            string `json:"schema"`
	State             string `json:"state"`
	IssuanceAvailable bool   `json:"issuance_available"`
	EffectAvailable   bool   `json:"effect_available"`
}

func run(args []string, out, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "status" {
		fmt.Fprintln(stderr, "usage: pscope status")
		return 2
	}
	if err := json.NewEncoder(out).Encode(statusView{
		Schema: "permit.status.v1",
		State:  "not-configured",
	}); err != nil {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
