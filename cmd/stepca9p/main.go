package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/scott/stepca-9p/stepca9p"
)

func main() {
	listenAddr := flag.String("l", "0.0.0.0:5641", "9P listen address")
	authDomain := flag.String("auth-dom", "", "Auth domain for dp9ik auth (required with -auth-pass)")
	authUser := flag.String("auth-user", "", "Auth user for dp9ik auth (required with -auth-pass)")
	authPass := flag.String("auth-pass", "", "Auth password for dp9ik auth")
	flag.Parse()

	opts := []stepca9p.NamespaceOption{
		stepca9p.WithExecutor(stepca9p.NewStepcaExecutor("/usr/local/bin/step-ca-hsm")),
	}

	if *authPass != "" {
		if *authDomain == "" || *authUser == "" {
			log.Fatal("-auth-pass requires -auth-dom and -auth-user")
		}
		opts = append(opts, stepca9p.With9FrontAuth(*authDomain, *authUser, *authPass))
		log.Printf("Auth enabled for %s@%s", *authUser, *authDomain)
	}

	ns := stepca9p.NewNs(opts...)

	server, err := stepca9p.Listen(ns, *listenAddr)
	if err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}

	fmt.Printf("Step CA 9P Server listening on %s\n", server.Addr())
	fmt.Printf("  /ctl      - Write step commands\n")
	fmt.Printf("  /data     - Read command output\n")
	fmt.Printf("  /status   - Command status\n\n")
	fmt.Printf("  Examples:\n")
	fmt.Printf("    echo 'port' > /ctl                          # get server port\n")
	fmt.Printf("    echo '/usr/local/bin/step-ca-hsm --help' > /ctl\n")
	fmt.Printf("    echo 'cat /etc/hostname' > /ctl             # any shell command\n")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	errChan := make(chan error, 1)
	go func() { errChan <- server.Wait() }()

	select {
	case sig := <-sigChan:
		fmt.Printf("\nReceived signal %v, shutting down...\n", sig)
		server.Close()
	case err := <-errChan:
		if err != nil {
			log.Printf("Server exited with error: %v", err)
		}
	}
}
