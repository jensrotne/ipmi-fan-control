# IPMI fan control

`ipmi-fan-control` is a local, fail-safe fan controller for the IBM System x3650 M4. It polls `ipmitool sdr type temperature`, controls the two CPU fan banks independently, raises speed immediately, and uses hysteresis plus consecutive cool samples before lowering speed.

It uses local `/dev/ipmi0`; no IMM credentials or shell command construction are involved. A polling failure never becomes `0C`: after `failure_limit` consecutive invalid polls, both banks are commanded to `0xFF`. Auxiliary sensors are optional but can independently trigger the same maximum-fan response.

## Build and test

```sh
make test
make vet
make build
make check-config
make dry-run
```

Run `make help` to list available targets. `check-config` and `dry-run` use
`config.example.yaml` by default; supply another file with
`make check-config CONFIG=/path/to/config.yaml`. `make build` writes the
binary to `bin/ipmi-fan-control`, which is ignored by Git.

For operational detail while testing or troubleshooting, add `--verbose`. It
logs each poll's duration, controlled-sensor readings, curve targets, and
command reconciliation:

```sh
bin/ipmi-fan-control --config config.example.yaml --dry-run --verbose
```

`--dry-run` reads and validates live sensors but never sends a raw fan command. Logs intentionally show command values such as `0x30`, not percentages: their relationship to physical speed is hardware-specific and non-linear.

## Install on Proxmox/Debian

```sh
sudo apt install ipmitool
printf '%s\n' ipmi_si ipmi_devintf | sudo tee /etc/modules-load.d/ipmi.conf
sudo modprobe ipmi_si
sudo modprobe ipmi_devintf
test -c /dev/ipmi0
sudo install -Dm0755 bin/ipmi-fan-control /usr/local/sbin/ipmi-fan-control
sudo install -Dm0644 config.example.yaml /etc/ipmi-fan-control/config.yaml
sudo install -Dm0644 systemd/ipmi-fan-control.service /etc/systemd/system/ipmi-fan-control.service
sudo /usr/local/sbin/ipmi-fan-control --config /etc/ipmi-fan-control/config.yaml --check-config
sudo systemctl daemon-reload
sudo systemctl enable --now ipmi-fan-control
```

The unit checks `/dev/ipmi0` directly at startup. This avoids relying on a
`dev-ipmi0.device` systemd unit, which may remain inactive despite a working
local IPMI device.

Watch operation with `journalctl -u ipmi-fan-control -f`. Before enabling real control, run dry-run and confirm `CPU 1 Temp` and `CPU 2 Temp` appear in its normal `ipmitool` output.

The sample curve reproduces the thresholds and command values from the original [x3650 M5 controller script](https://github.com/Nammurg/ipmi_fan_control/blob/main/lenovo_x3650_m5_ipmi_fan_control.sh): `0x12` below 40°C, then `0x30`, `0x35`, `0x3A`, `0x40`, `0x50`, `0x60`, `0x70`, `0x80`, `0x90`, `0xA0`, and `0xFF` at 5°C steps through 90°C. Its 40-second polling interval and zero hysteresis with one-sample cooldown preserve the script's cadence and immediate upshift/downshift behavior; this controller applies a fresh reading immediately instead of retaining the script's 10-second post-read delay. Tune it conservatively and validate temperatures under load. To add an auxiliary safeguard after verifying the component limit on this exact system:

Every successful poll reasserts the expected command for each bank, including
when its temperature band did not change. This reconciles the BMC setting if it
has discarded an earlier override, as observed on these systems. The standard
IPMI SDR interface reports fan tachometer RPM rather than the configured raw
command value, so an RPM-to-command calibration is required before treating a
tachometer reading as a command-value mismatch.

```yaml
auxiliary_sensors:
  - sensor: "PCH Temp"
    critical_temperature: 80
```

The process attempts to send `0xFF` to all configured banks on SIGINT/SIGTERM, and systemd repeats the two hardware-bank commands in `ExecStopPost`. Neither mechanism can run after `kill -9`, power loss, kernel failure, or a frozen process; retain the BMC's own thermal protections and do not rely on this daemon as the only thermal safeguard.
