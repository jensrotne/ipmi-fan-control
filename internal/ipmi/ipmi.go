// Package ipmi provides the narrow hardware boundary used by the daemon.
package ipmi

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type SensorReader interface {
	ReadTemperatures(context.Context) (map[string]float64, error)
}
type FanSetter interface {
	SetFan(context.Context, int, uint8) error
}

type Client struct {
	Path    string
	Timeout time.Duration
}

func (c Client) run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, c.Path, args...).CombinedOutput()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("ipmitool %s: %w", strings.Join(args, " "), ctx.Err())
	}
	if err != nil {
		return nil, fmt.Errorf("ipmitool %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func (c Client) ReadTemperatures(ctx context.Context) (map[string]float64, error) {
	out, err := c.run(ctx, "sdr", "type", "temperature")
	if err != nil {
		return nil, err
	}
	return ParseTemperatures(string(out))
}

func (c Client) SetFan(ctx context.Context, bank int, value uint8) error {
	args, err := FanCommandArgs(bank, value)
	if err != nil {
		return err
	}
	_, err = c.run(ctx, args...)
	return err
}

// FanCommandArgs returns the exact argument slice for an IBM x3650 M4 fan-bank command.
func FanCommandArgs(bank int, value uint8) ([]string, error) {
	if bank < 1 || bank > 255 {
		return nil, fmt.Errorf("invalid bank ID %d", bank)
	}
	return []string{"raw", "0x3a", "0x07", fmt.Sprintf("0x%02X", bank), fmt.Sprintf("0x%02X", value), "0x01"}, nil
}

var degrees = regexp.MustCompile(`(?i)^\s*(-?(?:\d+(?:\.\d*)?|\.\d+))\s+degrees\s+C\s*$`)

// ParseTemperatures parses the stable SDR temperature records emitted by ipmitool.
func ParseTemperatures(output string) (map[string]float64, error) {
	result := make(map[string]float64)
	for _, line := range strings.Split(output, "\n") {
		parts := strings.Split(line, "|")
		if len(parts) < 5 {
			continue
		}
		name, status, reading := strings.TrimSpace(parts[0]), strings.ToLower(strings.TrimSpace(parts[2])), strings.TrimSpace(parts[len(parts)-1])
		if name == "" || status != "ok" {
			continue
		}
		m := degrees.FindStringSubmatch(reading)
		if m == nil {
			continue
		}
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil || v < -40 || v > 150 {
			continue
		}
		result[name] = v
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no valid temperature readings in ipmitool output")
	}
	return result, nil
}
