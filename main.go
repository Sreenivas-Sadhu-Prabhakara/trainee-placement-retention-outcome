// Command trainee-placement-retention-outcome keeps a skilling provider's
// placement and retention outcomes in one append-only register, and reports
// them honestly.
//
// The provider who runs this tool has a financial incentive to overstate its
// numbers, because placements drive scheme payments and the centre's standing.
// The tool is built against that incentive rather than for it:
//
//   - the register is append-only, so a placement cannot be quietly edited
//     after the fact; a correction is a new entry naming the one it replaces;
//   - a placement with no offer letter or employer confirmation attached is
//     shown as unverified and kept out of the headline figure;
//   - a retention check-in nobody answered is NOT a retention — "no response"
//     is its own count and stays in the denominator of the retained
//     percentage, so failing to reach somebody can never improve it;
//   - the tool sends nothing: check-in messages are prepared, with a wa.me or
//     sms: link to tap on the provider's own phone, and they count as sent only
//     when the provider says they were.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, and no link to NSDC,
// TESDA or any other system.
//
// No offer letter is ever uploaded or stored. Each piece of evidence carries a
// reference — a path or a note in the provider's own words — to where the
// document itself is kept.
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
	addr := flag.String("addr", "127.0.0.1:20281", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./trainee-placement-retention-outcome-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("trainee-placement-retention-outcome: %v", err)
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

	// Nothing about a trainee is ever logged — not a name, not a number, not an
	// id. The startup lines say where the tool is and where the file is, and
	// that is all this tool prints for the rest of its run.
	out := log.New(os.Stdout, "", 0)
	out.Printf("Trainee placement and retention outcome tracker")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
