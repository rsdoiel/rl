
# Roberts Lisp Machine Concept

## Summary

A single-user Lisp computing environment for Raspberry Pi 5, inspired by Symbolics-era Lisp machines.

The system uses a minimal Linux substrate for hardware enablement and recovery, while Lisp provides the complete user-facing environment: editor, shell, debugger, object system, UI, services, applications, and persistent interactive world.

The goal is not to emulate old Lisp-machine hardware exactly. It is to recreate its central experience: a live, inspectable, persistent, programmable computing environment.

## Core Principles

- Lisp is the primary and visible operating environment.
- Linux exists mainly for hardware support, isolation, booting, and recovery.
- The system boots directly into a Lisp image.
- The running Lisp world can be checkpointed and restored.
- Lisp code accesses hardware through stable, high-level APIs.
- Unix details remain implementation details whenever possible.
- Recovery remains available even if a saved Lisp image is damaged.

## Platform

Initial target:

| Component | Choice |
|---|---|
| Board | Raspberry Pi 5 |
| CPU | 64-bit ARM |
| Host substrate | Minimal ARM64 Linux |
| User environment | Single Lisp process and persistent image |
| Utility/recovery layer | BusyBox/initramfs |
| Storage | Read-only system image plus writable data partition |

## System Architecture

```text
Pi firmware
    ↓
Bootloader
    ↓
Linux kernel + Device Tree + initramfs
    ↓
Minimal init process
    ↓
Lisp runtime restores persistent world image
    ↓
Lisp desktop, editor, inspector, debugger, shell, applications
```

The Lisp runtime should be PID 1, or be launched immediately by PID 1 as the only normal user-facing program.

## Linux Substrate Responsibilities

Linux provides the parts of a modern system that are costly to reproduce:

- ARM64 boot and exception handling
- Virtual memory and memory protection
- Process scheduling
- Device drivers
- USB
- Wi-Fi and Ethernet
- Filesystems and storage
- Display and input hardware
- Audio
- Networking
- Power management
- Device-tree configuration
- Recovery and diagnostics

BusyBox provides a minimal emergency environment for:

- Mounting filesystems
- Checking storage
- Updating system images
- Network diagnostics
- Dropping into a recovery shell
- Restarting or selecting an alternate Lisp world image

## Lisp Responsibilities

Lisp owns the human-facing system:

- Graphical desktop or workspace
- Editor and development tools
- REPL
- Inspector
- Debugger
- Condition and restart system
- Object system
- Compiler and incremental compilation
- Task and service abstractions
- File and document interfaces
- Application framework
- Package management
- Persistent user world

The user should not normally need a Unix shell, desktop environment, login screen, or conventional application launcher.

## Boot Process

A minimal `/init` script mounts essential pseudo-filesystems and launches Lisp:

```sh
#!/bin/sh
mount -t proc proc /proc
mount -t sysfs sysfs /sys
mount -t devtmpfs devtmpfs /dev

exec /lisp/bin/lisp-machine --image /lisp/world.image
```

If the Lisp runtime exits unexpectedly, the init process should:

1. Attempt to restart from the newest known-good checkpoint.
2. Fall back to a clean base image if restoration fails.
3. Offer a BusyBox recovery shell when required.
4. Allow explicit reboot or poweroff.

## Persistent World Model

The defining feature is a durable live image.

The system periodically saves:

- Lisp heap
- Object graph
- Open workspaces
- Editor buffers
- Application state
- Command history
- User configuration
- Development environment state

User documents and external data should also be stored in normal filesystems rather than existing only inside the Lisp heap.

### Suggested Storage Layout

```text
/boot       Boot firmware, kernel, Device Tree
/system     Read-only base system image
/lisp       Lisp runtime and base world image
/data       User files, package cache, checkpoints
/recovery   Known-good fallback image and tools
```

A checkpoint should be written atomically:

1. Write a new image to a temporary path.
2. Verify its integrity.
3. Mark it as bootable.
4. Retain one or more older checkpoints.
5. Remove obsolete images only after a successful reboot.

## Hardware Access

Lisp should expose high-level APIs, with Linux-specific details isolated behind a narrow native bridge.

```lisp
(gpio:write :pin 17 :value 1)

(gpio:on-edge :pin 23 :rising
              (lambda (event)
                (format t "Button pressed: ~A~%" event)))

(i2c:transaction :bus 1
                 :address #x76
                 :write #(0 #xF7)
                 :read-length 8)

(spi:transfer :bus 0
              :chip-select 0
              :data #(1 2 3 4))

(serial:open :port :uart0 :baud 115200)

(pwm:set-duty-cycle :channel 0 :duty 0.5)
```

### Raspberry Pi Interfaces

| Interface | Typical Linux mechanism |
|---|---|
| GPIO | GPIO character device interface, `libgpiod` |
| I²C | `/dev/i2c-*` and I²C ioctls |
| SPI | `/dev/spidev*` |
| UART | `/dev/tty*` |
| PWM | Linux PWM framework |
| Audio | ALSA or PipeWire-equivalent minimal layer |
| Display | DRM/KMS or framebuffer |
| Input | `evdev` |
| Networking | Sockets and network configuration services |

Use Device Tree and overlays for pin multiplexing and attached peripherals.

## Hardware Safety

GPIO pins are 3.3 V logic and are not 5 V tolerant.

Do not directly connect pins to:

- 5 V logic signals
- Motors
- Relays
- High-current LEDs
- Inductive loads
- Unknown external circuits

Use level shifters, transistors, MOSFETs, relay modules, optoisolators, flyback diodes, and dedicated driver boards as appropriate.

## Real-Time Constraints

Ordinary Lisp code running on Linux should not be used for cycle-accurate bit-banging.

For precise timing:

- Prefer hardware PWM.
- Prefer I²C, SPI, and UART controllers.
- Use DMA-capable hardware facilities where available.
- Use a dedicated microcontroller for strict real-time tasks.
- Consider an RP2040 as a companion processor for deterministic GPIO control.

The Lisp machine can communicate with an RP2040 over USB, UART, SPI, or I²C.

## Runtime Design

The runtime should include:

| Area | Desired capability |
|---|---|
| Object representation | 64-bit tagged values |
| Garbage collection | Precise, generational, low-pause collector |
| Compilation | ARM64 native compiler or JIT |
| Debugging | Inspector, stack debugger, restart system |
| Concurrency | Lisp-level tasks, event loop, message passing |
| Persistence | Heap/world-image checkpointing |
| FFI | Small C or Rust bridge to Linux facilities |

A practical starting runtime is an existing ARM64 Common Lisp implementation, with custom image construction and native libraries for hardware access.

## Native Bridge

A small C or Rust library should provide:

- GPIO operations and edge events
- I²C and SPI transactions
- UART configuration
- Display and input integration
- Audio access
- Network and TLS primitives
- Filesystem watch events
- System power/reboot functions
- Device discovery

This bridge should be intentionally narrow. Lisp APIs should not expose raw Linux file descriptors, ioctls, or device-specific behavior as the primary programming model.

## Development Phases

### Phase 1: Lisp Appliance

- Boot a minimal Linux image.
- Start Lisp automatically.
- Remove conventional desktop and login workflows.
- Build a custom Lisp image with editor, REPL, debugger, and inspector.
- Add persistent checkpoint and restore behavior.

### Phase 2: Native Lisp Workspace

- Add a Lisp-native window/workspace system.
- Add document and file-browser interfaces.
- Build package and application management.
- Hide routine Linux administration behind Lisp tools.

### Phase 3: Hardware APIs

- Add GPIO, I²C, SPI, UART, and PWM libraries.
- Add Device Tree configuration tooling.
- Add event-driven hardware abstractions.
- Document safe electrical interfaces.

### Phase 4: Resilience and Recovery

- Add multiple bootable Lisp images.
- Add automatic rollback after failed startup.
- Add a recovery UI and BusyBox maintenance path.
- Add image signing or integrity verification.

### Phase 5: Deeper Lisp-Machine Features

- Persistent graphical objects and workspaces.
- Hypertextual source browsing.
- Integrated documentation.
- System-wide inspector support.
- Live patching and upgrade tools.
- Lisp-native services and messaging.

## Non-Goals

Initial versions should not attempt to:

- Replace all Linux drivers.
- Recreate Symbolics hardware instructions.
- Support arbitrary multi-user Unix workflows.
- Provide hard real-time behavior from normal Lisp tasks.
- Hide every Linux concept before a usable system exists.
- Support all Raspberry Pi accessories immediately.

## Recommended Initial Implementation

1. Build a minimal ARM64 Linux image for Raspberry Pi 5.
2. Include BusyBox and a small initramfs.
3. Configure automatic startup of a Common Lisp runtime.
4. Build and restore a custom Lisp world image.
5. Store checkpoints and user data on a writable partition.
6. Implement a small C or Rust hardware bridge.
7. Expose GPIO, I²C, SPI, UART, and PWM as Lisp libraries.
8. Add a Lisp-native workspace and recovery interface.

## Success Criterion

A successful early version behaves like this:

1. Power on the Raspberry Pi.
2. It boots straight into a Lisp workspace.
3. The user resumes their previous session.
4. They can edit and compile Lisp code live.
5. They can inspect and modify running objects.
6. They can control GPIO-connected hardware from Lisp.
7. If something fails, the system can restart a known-good Lisp world or enter a minimal recovery mode.

## Guiding Idea

The project is a modern Lisp machine built from commodity hardware:

- Linux supplies reliable access to contemporary devices.
- Lisp supplies the computing experience.
- The persistent world replaces the conventional “launch applications, edit files, quit applications” model.
- The system remains small enough for one person to understand, modify, and own.
