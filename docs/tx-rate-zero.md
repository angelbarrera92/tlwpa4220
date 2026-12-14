# Powerline TX rate reads 0 (firmware investigation)

## TL;DR

On some firmware revisions the TL-WPA4220 reports `tx_rate` as `0` in the
powerline API even though the link still passes traffic. The value is reported
by the device itself (the API answers `"success": true` with `"tx_rate": "0"`),
so the exporter cannot invent a real rate, and there is no newer official
firmware that fixes it. Treat it as a device/firmware limitation and monitor the
per-adapter maximum of TX and RX instead of `tx` alone.

## Symptom

`powerline_device_tx_rate` reads `0` while the adapter is online and its peer is
reachable. `powerline_device_rx_rate` keeps reporting normally.

## Evidence (measured 2026-12-13, exporter v0.2.1)

- The raw API (`admin/powerline?form=plc_device`, `operation=load`) returns the
  zero itself:

  ```json
  {
    "timeout": false,
    "success": true,
    "data": [
      {
        "device_mac": "98-48-27-45-CC-EE",
        "rx_rate": "64",
        "tx_rate": "0",
        "status": "on"
      }
    ]
  }
  ```

- A flood ping of 1000 packets to a host behind the powerline segment returned
  1000/1000 replies (0% loss, RTT 6-69 ms). During the flood `rx_rate` moved
  (64 -> 53 -> 44) while `tx_rate` stayed `0`.
- Prometheus history (30 days): `tx_rate` reported 18-26 Mbit/s until
  2026-12-12 19:48; from 20:48 onward it has been `0` (a link renegotiation
  happened around then). `rx_rate` stayed within 44-82 Mbit/s.
- Rebooting the local adapter through `admin/reboot.json` brings it back in
  ~30 s but `tx_rate` is still `0`.

## What the exporter does about it

- It publishes the device value as-is in `powerline_device_tx_rate`.
- On an API failure it keeps the last good values and sets
  `scrape_success{endpoint="powerline"} = 0` (see the `PlcScrapeFailed` alert).
- It cannot synthesise a TX rate. Consumers that want "link speed regardless of
  direction" should compute the element-wise maximum per `mac`/`instance`:

  ```promql
  (powerline_device_tx_rate > powerline_device_rx_rate or powerline_device_rx_rate)
  ```

  PromQL has no two-argument `max(a, b)`; the `a > b or b` form yields
  `max(a, b)` while preserving the original label sets.

## Device and firmware

- Model: TL-WPA4220 v3.0 (`/data/lan.json` reports `model: TL-WPA8630`; the page
  title is TL-WPA4220).
- Web/UI firmware: `3.0.3 Build 20171011`. This is the latest official release
  for v3 - TP-Link only publishes `TL-WPA4220KIT(EU)_V3_171011` (2017-10-11).
- PLC chip: Qualcomm **QCA7420**, chip firmware
  `MAC-QCA7420-1.3.1.2141-00-20160428` (read from
  `admin/powerline?form=plc_local` -> `fver`).
- The `rx_rate`/`tx_rate` values come from the chip's HomePlug AV "Get Network
  Info" management response; the device daemon (`plcd`) only forwards them.

## Unofficial community firmware (not recommended on v3)

- Origin: TP-Link Home Network Community forum, Powerline Adapters, thread
  _"Firmware for TL-WPA4XXX, TP-PA4XXX AV500/AV600 adapters QCA7420-1.5.0.0026"_,
  posted 2020-04-19 by user **PowerlineFW**.
- File: `FW-QCA7420-1.5.0.0026-02-CS-20200114.nvm`, hosted on **Mega.nz**. The
  poster calls it "official public available firmware", but it is **not** on
  TP-Link's Download Center, and the thread is locked by moderation.
- It is an `.nvm` for the QCA7420 chip (newer than the 1.3.1 above), installed
  via the tpPLC utility or `open-plc-utils` (`plctool`) **together with the
  device's own PIB** (which carries the MAC and keys).
- Risk: the same thread reports **bricking V3 adapters** (recovery needs a
  "softloader"; error `0x71`), while V1/V1.2 units updated fine. This unit is a
  v3 and its peer is not reachable for remote recovery, so flashing it is not
  advised.

## GPL source availability

- TP-Link publishes a GPL tarball:
  `https://static.tp-link.com/resources/gpl/wpa4220v3_eu_GPL.tar.gz` (~231 MB,
  dated 2017-08-23).
- It contains only the **MediaTek MT76xx CPU side**: Linux 2.6.36, busybox,
  dropbear, iptables, wireless_tools, the squashfs/lzma tooling, and two
  proprietary apps as source (`msgcenter`, `syslog`).
- It does **not** contain the PLC stack: `/usr/bin/plc` and `/usr/bin/plcd` ship
  as **precompiled MIPS32 little-endian ELF** (not stripped, with debug info),
  and there is no HomePlug/QCA7420 source (`homeplug` matches: 0).
- Relevant symbols inside `plcd`, if it is ever analysed:
  - `plcGetNwInfoData` (0x42d94c) builds the `rx_rate`/`tx_rate` JSON.
  - `hpGetNwInfoFromQCA` (0x406694) reads the chip's HomePlug AV NW_INFO.
- The QCA7420 `.nvm` firmware itself is proprietary and has no source; the TX
  reporting lives there.

## Decompilation (if ever pursued)

- Feasible tooling: Ghidra, radare2/Cutter, capstone, or `binutils-mipsel` (the
  host `objdump` on a normal Linux box does not target MIPS).
- Purpose: determine whether `plcd` reads the correct NW_INFO field (a fixable
  parse bug - although fixing it means patching the binary/squashfs and
  reflashing the whole firmware) or whether the chip genuinely reports `0`
  (no source path).
- Legal note (EU): owning the hardware does not transfer the software
  copyright. Directive 2009/24/EC lets a lawful user observe, study or test the
  program (Art. 5(3)) and decompile **for interoperability** (Art. 6). Private
  analysis of one's own device, without distribution or circumventing
  protection measures, is low practical risk; redistributing decompiled code or
  a patched firmware is infringement. This is not legal advice.

## Recommended actions

- Try a **physical power-cycle of both units** (~30 s unplugged) or a factory
  reset plus re-pair to force a clean renegotiation. Rebooting the local unit
  through the API alone does not help.
- Do **not** flash the community QCA7420 `.nvm` on a v3 unit (brick risk; the
  peer cannot be recovered remotely).
- Keep monitoring on `max(tx, rx)`; the link was verified at 0% packet loss.

## References

- TP-Link download center (TL-WPA4220 v3): <https://www.tp-link.com/en/support/download/tl-wpa4220/v3/>
- GPL tarball: <https://static.tp-link.com/resources/gpl/wpa4220v3_eu_GPL.tar.gz>
- Community firmware thread: <https://community.tp-link.com/us/home/forum/topic/204238>
- open-plc-utils: <https://github.com/qca/open-plc-utils>
