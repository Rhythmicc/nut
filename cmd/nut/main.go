package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/Rhythmicc/nut/internal/cliui"
	"github.com/Rhythmicc/nut/internal/download"
	netinspect "github.com/Rhythmicc/nut/internal/inspect"
	fileserve "github.com/Rhythmicc/nut/internal/serve"
	"github.com/Rhythmicc/nut/internal/ui"
	"github.com/Rhythmicc/nut/internal/wifi"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "nut:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		if isInteractive(stdout) && term.IsTerminal(int(os.Stdin.Fd())) {
			return ui.RunLauncher(download.Config{})
		}
		printUsage(stderr)
		return errors.New("a command is required when not running in a terminal")
	}

	switch args[0] {
	case "help", "-h", "--help":
		printUsage(stdout)
		return nil
	case "version", "--version":
		fmt.Fprintln(stdout, version)
		return nil
	case "get":
		return runGet(args[1:], stdout, stderr, false)
	case "serve":
		return runServe(args[1:], stdout, stderr)
	case "inspect":
		return runInspect(args[1:], stdout, stderr, false)
	case "wifi":
		return runWiFi(args[1:], stdout, stderr, false)
	case "--json":
		if len(args) > 1 {
			switch args[1] {
			case "get":
				return runGet(args[2:], stdout, stderr, true)
			case "inspect":
				return runInspect(args[2:], stdout, stderr, true)
			case "wifi":
				return runWiFi(args[2:], stdout, stderr, true)
			}
		}
	}
	printUsage(stderr)
	return fmt.Errorf("unknown command %q", args[0])
}

func runServe(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("nut serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	directory := flags.String("dir", ".", "directory to serve")
	address := flags.String("addr", "127.0.0.1:8000", "listen address")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: nut serve [--dir PATH] [--addr HOST:PORT]")
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("nut serve does not accept positional arguments")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server, err := fileserve.Start(ctx, *address, *directory)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Serving %s at %s\n", server.Root(), server.URL())
	fmt.Fprintln(stdout, "Press ctrl-c to stop.")
	<-ctx.Done()
	shutdownContext, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return server.Stop(shutdownContext)
}

func runInspect(args []string, stdout, stderr io.Writer, forceJSON bool) error {
	flags := flag.NewFlagSet("nut inspect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOutput := flags.Bool("json", forceJSON, "print a machine-readable result")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("usage: nut inspect [--json] HOST_OR_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	result, err := netinspect.Run(ctx, flags.Arg(0))
	if err != nil {
		return err
	}
	if *jsonOutput {
		return json.NewEncoder(stdout).Encode(result)
	}
	fmt.Fprintf(stdout, "Target:    %s\n", result.Target)
	fmt.Fprintf(stdout, "Host:      %s\n", result.Host)
	fmt.Fprintf(stdout, "Addresses: %s\n", strings.Join(result.Addresses, ", "))
	fmt.Fprintf(stdout, "HTTP:      %s\n", result.HTTP.Status)
	fmt.Fprintf(stdout, "Final URL: %s\n", result.HTTP.URL)
	fmt.Fprintf(stdout, "Latency:   %s\n", result.HTTP.Duration.Round(time.Millisecond))
	if result.HTTP.TLSVersion != "" {
		fmt.Fprintf(stdout, "TLS:       %s %s\n", result.HTTP.TLSVersion, result.HTTP.TLSCipher)
	}
	return nil
}

func runWiFi(args []string, stdout, stderr io.Writer, forceJSON bool) error {
	flags := flag.NewFlagSet("nut wifi", flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOutput := flags.Bool("json", forceJSON, "print a machine-readable result")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: nut wifi [--json]")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	status, err := wifi.Scan(ctx)
	if err != nil {
		return err
	}
	if *jsonOutput {
		return json.NewEncoder(stdout).Encode(status)
	}
	fmt.Fprintf(stdout, "Interface: %s\n", status.Interface)
	if status.Current != nil {
		fmt.Fprintf(stdout, "Connected: %s\n", status.Current.Name)
		fmt.Fprintf(stdout, "Channel:   %s\n", status.Current.Channel)
		fmt.Fprintf(stdout, "Signal:    %s\n", status.Current.Signal)
	}
	fmt.Fprintf(stdout, "Nearby:    %d networks\n", len(status.Nearby))
	for _, network := range status.Nearby {
		fmt.Fprintf(stdout, "  %-28s %-22s %s\n", network.Name, network.Channel, network.Security)
	}
	return nil
}

func runGet(args []string, stdout, stderr io.Writer, forceJSON bool) error {
	flags := flag.NewFlagSet("nut get", flag.ContinueOnError)
	flags.SetOutput(stderr)
	directory := flags.String("dir", ".", "output directory")
	jobs := flags.Int("jobs", 3, "number of files downloaded concurrently")
	connections := flags.Int("connections", 4, "maximum connections per file")
	plain := flags.Bool("plain", false, "disable the interactive interface")
	jsonOutput := flags.Bool("json", forceJSON, "print a machine-readable result")
	flags.Usage = func() { printGetUsage(stderr) }
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *jobs < 1 {
		return errors.New("--jobs must be at least 1")
	}
	if *connections < 1 {
		return errors.New("--connections must be at least 1")
	}
	urls := flags.Args()
	if len(urls) == 0 {
		printGetUsage(stderr)
		return errors.New("at least one URL is required")
	}

	manager, err := download.NewManager(urls, download.Config{
		Directory:       *directory,
		FileConcurrency: *jobs,
		Connections:     *connections,
	})
	if err != nil {
		return err
	}
	var runErr error
	if !*jsonOutput && !*plain && isInteractive(stdout) && term.IsTerminal(int(os.Stdin.Fd())) {
		runErr = cliui.RunDownloads(context.Background(), manager, stdout)
	} else {
		runErr = manager.Run(context.Background())
	}
	snapshots := manager.Snapshots()
	if *jsonOutput {
		result := struct {
			OK    bool                `json:"ok"`
			Tasks []download.Snapshot `json:"tasks"`
		}{OK: runErr == nil, Tasks: snapshots}
		encoder := json.NewEncoder(stdout)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(result); err != nil {
			return fmt.Errorf("write JSON output: %w", err)
		}
	} else {
		for _, snapshot := range snapshots {
			if snapshot.Error != "" {
				fmt.Fprintf(stdout, "ERROR\t%s\t%s\n", snapshot.URL, snapshot.Error)
				continue
			}
			fmt.Fprintf(stdout, "DONE\t%s\t%s\t%d bytes\n", snapshot.URL, snapshot.Destination, snapshot.Downloaded)
		}
	}
	return runErr
}

func isInteractive(writer io.Writer) bool {
	file, ok := writer.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

func printUsage(writer io.Writer) {
	fmt.Fprintln(writer, strings.TrimSpace(`Network Utility Toolkit

Usage:
  nut                         open the interactive toolbox
  nut get [options] URL...    download one or more files
  nut serve [options]         serve a local directory over HTTP
  nut inspect HOST_OR_URL     inspect DNS, HTTP, and TLS metadata
  nut wifi                    show macOS Wi-Fi status and nearby networks
  nut version                 print the version

Run "nut COMMAND -h" for command options.`))
}

func printGetUsage(writer io.Writer) {
	fmt.Fprintln(writer, strings.TrimSpace(`Usage: nut get [options] URL...

Options:
  --dir PATH          output directory (default .)
  --jobs N            concurrent files (default 3)
  --connections N     connections per ranged file (default 4)
  --plain             stable line-oriented output, even in a terminal
  --json              machine-readable result`))
}
