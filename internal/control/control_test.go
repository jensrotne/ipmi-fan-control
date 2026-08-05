package control

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jensrandarotne/ipmi-fan-control/internal/config"
)

var curve = []config.CurveEntry{{MinTemperature: 0, FanValue: 0x12}, {MinTemperature: 40, FanValue: 0x30}, {MinTemperature: 45, FanValue: 0x35}}

func TestImmediateIncreasesAndHysteresis(t *testing.T) {
	c := New(curve, 3, 3)
	if v, ok := c.Desired(1, 39); !ok || v != 0x12 {
		t.Fatalf("initial %x %v", v, ok)
	}
	if v, ok := c.Desired(1, 40); !ok || v != 0x30 {
		t.Fatalf("rise %x %v", v, ok)
	}
	for i := 0; i < 3; i++ {
		if _, ok := c.Desired(1, 38); ok {
			t.Fatalf("should not lower at 38C")
		}
	}
	for i := 0; i < 2; i++ {
		if _, ok := c.Desired(1, 37); ok {
			t.Fatal("lowered too early")
		}
	}
	if v, ok := c.Desired(1, 37); !ok || v != 0x12 {
		t.Fatalf("lower %x %v", v, ok)
	}
}
func TestIncreaseCancelsPendingDecreaseAndBanksIndependent(t *testing.T) {
	c := New(curve, 3, 2)
	c.Desired(1, 40)
	c.Desired(2, 39)
	c.Desired(1, 37)
	if v, ok := c.Desired(1, 45); !ok || v != 0x35 {
		t.Fatalf("expected immediate multi-band rise: %x %v", v, ok)
	}
	if _, ok := c.Desired(2, 39); ok {
		t.Fatal("bank 2 unexpectedly changed")
	}
}

type fakeReader struct {
	temps map[string]float64
	err   error
}

func (r *fakeReader) ReadTemperatures(context.Context) (map[string]float64, error) {
	return r.temps, r.err
}

type call struct {
	bank  int
	value uint8
}
type fakeSetter struct {
	calls []call
	err   error
}

func (s *fakeSetter) SetFan(_ context.Context, b int, v uint8) error {
	s.calls = append(s.calls, call{b, v})
	return s.err
}
func testConfig() config.Config {
	return config.Config{PollInterval: time.Second, CommandTimeout: time.Second, CooldownSamples: 2, FailureLimit: 2, HysteresisCelsius: 3, Banks: []config.Bank{{ID: 1, Sensor: "CPU 1 Temp"}, {ID: 2, Sensor: "CPU 2 Temp"}}, Curve: curve}
}
func TestFailureLimitEmergencyAndRecovery(t *testing.T) {
	cfg := testConfig()
	r := &fakeReader{err: errors.New("timeout")}
	set := &fakeSetter{}
	s := &Service{Config: cfg, Reader: r, Setter: set, Control: New(curve, 3, 2)}
	s.Poll(context.Background())
	if len(set.calls) != 0 {
		t.Fatal("emergency too early")
	}
	s.Poll(context.Background())
	if len(set.calls) != 2 || set.calls[0].value != 0xff || set.calls[1].value != 0xff {
		t.Fatalf("calls=%#v", set.calls)
	}
	r.err = nil
	r.temps = map[string]float64{"CPU 1 Temp": 40, "CPU 2 Temp": 43}
	s.Poll(context.Background())
	if len(set.calls) != 4 || set.calls[2].value != 0x30 || set.calls[3].value != 0x30 {
		t.Fatalf("recovery calls=%#v", set.calls)
	}
}
func TestRecoveryReappliesCurveAfterEmergency(t *testing.T) {
	cfg := testConfig()
	r := &fakeReader{temps: map[string]float64{"CPU 1 Temp": 40, "CPU 2 Temp": 40}}
	set := &fakeSetter{}
	s := &Service{Config: cfg, Reader: r, Setter: set, Control: New(curve, 3, 2)}
	s.Poll(context.Background()) // Establish controller state at 0x12.
	set.calls = nil
	s.Emergency(context.Background(), "test")
	set.calls = nil
	s.Poll(context.Background())
	if len(set.calls) != 2 || set.calls[0].value != 0x30 || set.calls[1].value != 0x30 {
		t.Fatalf("calls=%#v", set.calls)
	}
}
func TestPollReassertsExpectedFanCommands(t *testing.T) {
	cfg := testConfig()
	r := &fakeReader{temps: map[string]float64{"CPU 1 Temp": 39, "CPU 2 Temp": 39}}
	set := &fakeSetter{}
	s := &Service{Config: cfg, Reader: r, Setter: set, Control: New(curve, 3, 2)}
	s.Poll(context.Background())
	s.Poll(context.Background())
	if len(set.calls) != 4 {
		t.Fatalf("calls=%#v", set.calls)
	}
	for _, c := range set.calls {
		if c.value != 0x12 {
			t.Fatalf("calls=%#v", set.calls)
		}
	}
}
func TestMissingRequiredAndAuxiliaryEmergency(t *testing.T) {
	cfg := testConfig()
	cfg.FailureLimit = 1
	r := &fakeReader{temps: map[string]float64{"CPU 1 Temp": 40}}
	set := &fakeSetter{}
	s := &Service{Config: cfg, Reader: r, Setter: set, Control: New(curve, 3, 2)}
	s.Poll(context.Background())
	if len(set.calls) != 2 {
		t.Fatal("missing required did not fail safe")
	}
	r.temps = map[string]float64{"CPU 1 Temp": 40, "CPU 2 Temp": 40, "PCH Temp": 80}
	cfg.AuxiliarySensors = []config.Auxiliary{{Sensor: "PCH Temp", CriticalTemperature: 80}}
	set.calls = nil
	s.Poll(context.Background())
	if len(set.calls) != 2 {
		t.Fatal("auxiliary limit did not fail safe")
	}
}
func TestCommandFailureTriggersEmergency(t *testing.T) {
	cfg := testConfig()
	r := &fakeReader{temps: map[string]float64{"CPU 1 Temp": 40, "CPU 2 Temp": 40}}
	set := &fakeSetter{err: errors.New("ipmitool failed")}
	s := &Service{Config: cfg, Reader: r, Setter: set, Control: New(curve, 3, 2)}
	s.Poll(context.Background())
	// First normal command fails, then both banks receive best-effort maximum commands.
	if len(set.calls) != 3 || set.calls[1].value != 0xff || set.calls[2].value != 0xff {
		t.Fatalf("calls=%#v", set.calls)
	}
}
