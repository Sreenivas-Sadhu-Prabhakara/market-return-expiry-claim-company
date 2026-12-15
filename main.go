// Command market-return-expiry-claim-company is a register of market returns
// and the claims made against the principal companies whose stock came back.
//
// The problem it answers is the one every FMCG sub-stockist recognises: returns
// pile up in the godown in loose cartons, nobody writes the batch down, and by
// the time a claim reaches the company the window has closed and half the value
// is written off. So this tool logs each return at the outlet with its batch
// and the date printed on the pack, tells you whether that return can be proved
// at all, batches provable returns into a company-wise claim inside the window
// that company's own policy sets, prints the gate pass and the debit note, and
// then keeps counting the days until a credit note actually arrives.
//
// Two things it will not do:
//
//   - It will not let expired stock back into saleable inventory. A return
//     logged as expired is quarantined for destruction and there is no path
//     back, by correction or otherwise. That is a food-safety line, not an
//     accounting one.
//   - It will not invent a claim window, a settlement rate or a tax rate. Those
//     are one company's commercial policy and one invoice's figures. They are
//     typed in, they carry the document they were read from, and that source is
//     printed next to every deadline and every figure they produce.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, no link to any company
// portal or government system.
//
// No photograph is ever uploaded or stored. Each return carries a reference — a
// path or a note in the operator's own words — to where the photograph is kept.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./market-return-expiry-claim-company-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("market-return-expiry-claim-company: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Market return & expiry claim to company")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
