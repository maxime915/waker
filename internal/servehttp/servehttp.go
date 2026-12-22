// Package servehttp implements the serve-http verb: an HTTP server that sends
// magic packets on demand.
package servehttp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/maxime915/waker/pkg/waker"
)

type VerbArguments struct {
	BindingAddress string `goptions:"--bind, description='Binding address & port for the HTTP server'"`
	Verbose        bool   `goptions:"-v, --verbose, description='Print server information on startup'"`
	Killable       bool   `goptions:"--killable, description='Creates a /kill route to terminate the server'"`
	Target         string `goptions:"-t, --target, obligatory, description='A comma-separated list of MAC addresses to wake up'"`
	Broadcast      string `goptions:"--broadcast, description='Broadcast address & port to send the packet'"`
}

func wakerFn(target, broadcast string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Println("host:", r.Host, "url:", r.URL.String(), "waking target:", target)

		err := waker.SendPacketTo(target, broadcast)
		if err != nil {
			log.Println(err)
			w.WriteHeader(http.StatusInternalServerError)
			_, err := fmt.Fprintln(w, "500 - Error while sending magic packet (see logs)")
			if err != nil {
				log.Println(err)
			}
		} else {
			w.WriteHeader(http.StatusOK)
			_, err := fmt.Fprintln(w, "200 - Magic packet sent")
			if err != nil {
				log.Println(err)
			}
		}
	}
}

func badRequest(w http.ResponseWriter, r *http.Request) {
	log.Println("bad request", "host:", r.Host, "url:", r.URL.String())
	w.WriteHeader(http.StatusBadRequest)
	_, err := fmt.Fprintln(w, "400 - Default route unsupported : more than one target possible")
	if err != nil {
		log.Println(err)
	}
}

// parseTargets splits a comma-separated list of MAC addresses and returns
// them in canonical form (lower case, colon separated).
func parseTargets(list string) ([]string, error) {
	var targets []string
	var invalid []string
	for _, entry := range strings.Split(list, ",") {
		address, err := waker.ParseMAC(strings.TrimSpace(entry))
		if err != nil {
			invalid = append(invalid, fmt.Sprintf("%q", entry))
			continue
		}
		targets = append(targets, address.String())
	}
	if len(invalid) > 0 {
		return nil, fmt.Errorf("invalid MAC address(es): %s", strings.Join(invalid, ", "))
	}
	return targets, nil
}

// newMux builds the HTTP routes. targets must be in canonical form (see
// parseTargets). stop is called on an authorized /kill and may be called
// several times.
func newMux(targets []string, broadcast string, killable bool, stop func()) *http.ServeMux {
	mux := http.NewServeMux()

	// default route : OK if only 1 target only
	if len(targets) == 1 {
		mux.HandleFunc("/wake", wakerFn(targets[0], broadcast))
	} else {
		mux.HandleFunc("/wake", badRequest)
	}

	// one handler per target, keyed by canonical MAC so that any notation
	// accepted by net.ParseMAC reaches the right target
	handlers := make(map[string]http.HandlerFunc, len(targets))
	for _, target := range targets {
		handlers[target] = wakerFn(target, broadcast)
	}
	mux.HandleFunc("/wake/", func(w http.ResponseWriter, r *http.Request) {
		address, err := waker.ParseMAC(strings.TrimPrefix(r.URL.Path, "/wake/"))
		if err == nil {
			if handler, ok := handlers[address.String()]; ok {
				handler(w, r)
				return
			}
		}
		notImplemented(w, r)
	})

	mux.HandleFunc("/kill", func(w http.ResponseWriter, r *http.Request) {
		log.Println("kill-request", "host:", r.Host, "url:", r.URL.String(), "killable:", killable)
		if killable {
			w.WriteHeader(http.StatusOK)
			_, err := fmt.Fprintln(w, "200 - shutting down")
			if err != nil {
				log.Println(err)
			}
			stop()
		} else {
			w.WriteHeader(http.StatusBadRequest)
			_, err := fmt.Fprintln(w, "400 - server cannot be killed remotely")
			if err != nil {
				log.Println(err)
			}
		}
	})

	mux.HandleFunc("/", notImplemented)

	return mux
}

func notImplemented(w http.ResponseWriter, r *http.Request) {
	log.Println("bad request", r.URL.String())
	w.WriteHeader(http.StatusBadRequest)
	_, err := fmt.Fprintln(w, "400 - bad request: this route is not implemented")
	if err != nil {
		log.Println(err)
	}
}

func (va VerbArguments) Execute() {
	targets, err := parseTargets(va.Target)
	if err != nil {
		log.Fatalf("waker will not start: %v", err)
	}

	listener, err := net.Listen("tcp", va.BindingAddress)
	if err != nil {
		log.Fatal(err)
	}

	if va.Verbose {
		fmt.Println("waker is running, killable:", va.Killable)
		fmt.Println("\tTCP socket", listener.Addr())
		fmt.Println("\ttarget list", targets)
		fmt.Println("\tbroadcast", va.Broadcast)
	}

	done := make(chan struct{})
	var closeOnce sync.Once
	stop := func() { closeOnce.Do(func() { close(done) }) }

	server := &http.Server{
		Handler:           newMux(targets, va.Broadcast, va.Killable, stop),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		err := server.Serve(listener)
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-done:
	case sig := <-signals:
		log.Println("received", sig, "- shutting down")
	}

	// let in-flight requests (including /kill's response) finish
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Println("shutdown:", err)
	}
}
