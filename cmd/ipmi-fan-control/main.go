package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jensrandarotne/ipmi-fan-control/internal/config"
	"github.com/jensrandarotne/ipmi-fan-control/internal/control"
	"github.com/jensrandarotne/ipmi-fan-control/internal/ipmi"
)

const version = "0.1.0"

type drySetter struct{}

func (drySetter) SetFan(_ context.Context, bank int, value uint8) error {
	log.Printf("dry-run: would set bank %d to 0x%02X", bank, value)
	return nil
}

func main() {
	configPath := flag.String("config", "/etc/ipmi-fan-control/config.yaml", "configuration file")
	dryRun := flag.Bool("dry-run", false, "read sensors but do not change fan speeds")
	check := flag.Bool("check-config", false, "validate configuration and exit")
	verbose := flag.Bool("verbose", false, "log temperature readings and control decisions")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Printf("configuration error: %v", err)
		os.Exit(2)
	}
	if *check {
		fmt.Printf("configuration %s is valid\n", *configPath)
		return
	}
	client := ipmi.Client{Path: cfg.IPMIToolPath, Timeout: cfg.CommandTimeout}
	var setter ipmi.FanSetter = client
	if *dryRun {
		setter = drySetter{}
		log.Printf("dry-run enabled: no fan commands will be sent")
	}
	svc := &control.Service{Config: cfg, Reader: client, Setter: setter, Control: control.New(cfg.Curve, cfg.HysteresisCelsius, cfg.CooldownSamples), Verbose: *verbose}
	if !*dryRun {
		defer func() {
			if recovered := recover(); recovered != nil {
				cleanup, cancel := context.WithTimeout(context.Background(), cfg.CommandTimeout*time.Duration(len(cfg.Banks)))
				svc.Emergency(cleanup, fmt.Sprintf("unrecoverable panic: %v", recovered))
				cancel()
				panic(recovered)
			}
		}()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	svc.Poll(ctx)
	ticker := time.NewTicker(cfg.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			if !*dryRun {
				cleanup, cancel := context.WithTimeout(context.Background(), cfg.CommandTimeout*time.Duration(len(cfg.Banks)))
				svc.Emergency(cleanup, "shutdown signal")
				cancel()
			}
			return
		case <-ticker.C:
			svc.Poll(ctx)
		}
	}
}
