// Package control contains the deterministic fan-curve and safety policy.
package control

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jensrandarotne/ipmi-fan-control/internal/config"
	"github.com/jensrandarotne/ipmi-fan-control/internal/ipmi"
)

type state struct{ index, coolSamples int }
type Controller struct {
	curve      []config.CurveEntry
	hysteresis float64
	cooldown   int
	states     map[int]state
}

func New(curve []config.CurveEntry, hysteresis float64, cooldown int) *Controller {
	s := make(map[int]state)
	return &Controller{curve: curve, hysteresis: hysteresis, cooldown: cooldown, states: s}
}
func (c *Controller) band(temp float64) int {
	n := 0
	for i, e := range c.curve {
		if temp >= e.MinTemperature {
			n = i
		}
	}
	return n
}

// Desired returns a new command only when the bank must be changed.
func (c *Controller) Desired(bank int, temp float64) (uint8, bool) {
	target := c.band(temp)
	st, known := c.states[bank]
	if !known {
		c.states[bank] = state{index: target}
		return uint8(c.curve[target].FanValue), true
	}
	if target >= st.index {
		st.coolSamples = 0
		if target > st.index {
			st.index = target
			c.states[bank] = st
			return uint8(c.curve[target].FanValue), true
		}
		c.states[bank] = st
		return uint8(c.curve[st.index].FanValue), false
	}
	threshold := c.curve[st.index].MinTemperature - c.hysteresis
	if temp <= threshold {
		st.coolSamples++
	} else {
		st.coolSamples = 0
	}
	if st.coolSamples >= c.cooldown {
		st.index = target
		st.coolSamples = 0
		c.states[bank] = st
		return uint8(c.curve[target].FanValue), true
	}
	c.states[bank] = st
	return uint8(c.curve[st.index].FanValue), false
}
func (c *Controller) DesiredValue(temp float64) uint8 { return uint8(c.curve[c.band(temp)].FanValue) }

// Reset forgets commands issued before an external fail-safe action. The next
// successful poll will explicitly reapply each bank's curve value.
func (c *Controller) Reset() { c.states = make(map[int]state) }

type Service struct {
	Config   config.Config
	Reader   ipmi.SensorReader
	Setter   ipmi.FanSetter
	Control  *Controller
	failures int
	Log      *log.Logger
	Verbose  bool
}

func (s *Service) logger() *log.Logger {
	if s.Log != nil {
		return s.Log
	}
	return log.Default()
}
func (s *Service) verbosef(format string, args ...any) {
	if s.Verbose {
		s.logger().Printf(format, args...)
	}
}
func (s *Service) Poll(ctx context.Context) {
	started := time.Now()
	s.verbosef("temperature poll started")
	temps, err := s.Reader.ReadTemperatures(ctx)
	if err == nil {
		for _, b := range s.Config.Banks {
			if _, ok := temps[b.Sensor]; !ok {
				err = fmt.Errorf("required sensor %q unavailable", b.Sensor)
				break
			}
		}
	}
	if err != nil {
		s.failures++
		s.logger().Printf("temperature poll failed (%d/%d): %v", s.failures, s.Config.FailureLimit, err)
		if s.failures >= s.Config.FailureLimit {
			s.Emergency(ctx, "poll failure limit reached")
		}
		return
	}
	s.verbosef("temperature poll completed in %s with %d valid reading(s)", time.Since(started).Round(time.Millisecond), len(temps))
	if s.failures > 0 {
		s.logger().Printf("temperature polling recovered after %d failure(s)", s.failures)
	}
	s.failures = 0
	for _, a := range s.Config.AuxiliarySensors {
		if t, ok := temps[a.Sensor]; ok && t >= a.CriticalTemperature {
			s.Emergency(ctx, fmt.Sprintf("auxiliary sensor %s is %.1fC (critical %.1fC)", a.Sensor, t, a.CriticalTemperature))
			return
		} else if ok {
			s.verbosef("auxiliary sensor %q: %.1fC (critical %.1fC)", a.Sensor, t, a.CriticalTemperature)
		} else if !ok {
			s.logger().Printf("optional auxiliary sensor %q unavailable", a.Sensor)
		}
	}
	for _, b := range s.Config.Banks {
		t := temps[b.Sensor]
		s.verbosef("bank %d: sensor %q is %.1fC; curve target 0x%02X", b.ID, b.Sensor, t, s.Control.DesiredValue(t))
		if value, change := s.Control.Desired(b.ID, t); change {
			if err := s.set(ctx, b.ID, value, fmt.Sprintf("%s %.1fC", b.Sensor, t)); err != nil {
				s.Emergency(ctx, "fan command failed")
				return
			}
		} else {
			s.verbosef("bank %d: reasserting expected command 0x%02X", b.ID, value)
			if err := s.set(ctx, b.ID, value, fmt.Sprintf("reconcile %s %.1fC", b.Sensor, t)); err != nil {
				s.Emergency(ctx, "fan reconciliation command failed")
				return
			}
		}
	}
}
func (s *Service) Emergency(ctx context.Context, reason string) {
	s.logger().Printf("EMERGENCY: %s; setting all fan banks to 0xFF", reason)
	for _, b := range s.Config.Banks {
		_ = s.set(ctx, b.ID, 0xFF, "emergency")
	}
	s.Control.Reset()
}
func (s *Service) set(ctx context.Context, bank int, value uint8, reason string) error {
	s.logger().Printf("bank %d: command 0x%02X (%s)", bank, value, reason)
	if err := s.Setter.SetFan(ctx, bank, value); err != nil {
		s.logger().Printf("bank %d command 0x%02X failed: %v", bank, value, err)
		return err
	}
	return nil
}
