# Lynis OS Detection Logic Analysis

## Overview

Lynis performs OS detection in `include/osdetection`, which is sourced by the main `lynis` script at line 514:

```sh
SafePerms ${INCLUDEDIR}/osdetection
. ${INCLUDEDIR}/osdetection
```

The detection uses a `case $(uname)` statement as its primary branching mechanism, then drills down into distribution-specific files for finer granularity.

---

## 1. Primary Detection: `uname` Branching

The top-level `case` statement (`include/osdetection`, line 33) matches on `uname` output:

| `uname` value | Sets `OS=` | Target system |
|---|---|---|
| `AIX` | `AIX` | IBM AIX |
| `Darwin` | `macOS` | macOS / Mac OS X |
| `DragonFly` | `DragonFly` | DragonFly BSD |
| `FreeBSD` | `FreeBSD` | FreeBSD (+ TrueOS variant) |
| `HP-UX` | `HP-UX` | HP-UX |
| `Linux` | `Linux` | All Linux distros |
| `NetBSD` | `NetBSD` | NetBSD |
| `OpenBSD` | `OpenBSD` | OpenBSD |
| `SunOS` | `Solaris` | Solaris / illumos |
| `VMkernel` | `VMware` | VMware ESXi |
| `*` | exits with error | Unknown OS |

---

## 2. Per-OS Detection Logic

### 2.1 AIX (lines 36-45)

Straightforward: `uname` = `AIX` is sufficient.

- `OS_VERSION` = `$(oslevel)` (AIX-specific command)
- `HARDWARE` = `$(uname -M)` (machine model, unique to AIX)
- `FIND_BINARIES` = `whereis -b`

**Evidence**: `include/osdetection` lines 36-45.

### 2.2 macOS / Darwin (lines 48-93)

- Prefers `/usr/bin/sw_vers -productName` / `-productVersion` for accurate macOS version
- Contains a hard-coded lookup table mapping version numbers (10.0 through 26) to marketing names (Cheetah through Tahoe)
- Fallback: if `sw_vers` is unavailable, uses `uname -s -r` (returns Darwin version, not macOS version)
- Sets `HOMEDIRS="/Users"` (unique to macOS; all others use `/home`)

**Evidence**: `include/osdetection` lines 48-93.

### 2.3 BSD Variants

#### FreeBSD (lines 109-125)
- Checks `/etc/defaults/trueos` to detect TrueOS (FreeBSD-based)
- `FIND_BINARIES` = `whereis -q -a -b` (BSD-specific flags)
- `HOMEDIRS="/home /root"`
- `SYSCTL_READKEY="sysctl -n"`

#### DragonFly BSD (lines 96-106)
- Nearly identical to FreeBSD but `OS_NAME="DragonFly BSD"`

#### NetBSD (lines 769-778) / OpenBSD (lines 780-790)
- Simpler: just `uname -s -r` for fullname, `uname -v` for kernel version
- `FIND_BINARIES="whereis"` (no BSD-specific flags)

**Evidence**: `include/osdetection` lines 96-106, 109-125, 769-790.

### 2.4 Solaris / SunOS (lines 793-881)

The most complex non-Linux branch. Three-tier fallback:

1. **`/etc/os-release`** (modern): Parses `ID=` field for `solaris`, `omnios`, `tribblix`
2. **`uname -o` = `illumos`** (illumos derivatives): Greps `/etc/release` for OpenIndiana, OmniOS, SmartOS
3. **`/etc/release` text parsing** (legacy): Detects SchilliX, Oracle Solaris, Sun Solaris by reading first/last lines

Sets `OPENSOLARIS=0|1` flag and `OS_MODE` via `/usr/bin/isainfo -b` (32/64-bit).

**Evidence**: `include/osdetection` lines 793-881.

### 2.5 Linux (lines 140-766) -- The Largest Branch

Linux detection is a multi-layered waterfall:

#### Layer 1: `/etc/os-release` (lines 154-546)

The preferred modern method. Reads the `ID=` field and matches against ~60 distribution IDs in a `case` statement:

| `ID=` value | `LINUX_VERSION` | `OS_REDHAT_OR_CLONE` | Notes |
|---|---|---|---|
| `almalinux` | `AlmaLinux` | `1` | RHEL clone |
| `alpine` | `Alpine Linux` | - | Independent |
| `amzn` | `Amazon Linux` | `1` | RHEL-like |
| `arch` | `Arch Linux` | - | Rolling release |
| `centos` | `CentOS` | `1` | RHEL clone |
| `debian` | `Debian` | - | |
| `fedora` | `Fedora` | `1` | |
| `kali` | `Kali` | - | `LINUX_VERSION_LIKE="Debian"` |
| `linuxmint` | `Linux Mint` | - | `LINUX_VERSION_LIKE="Ubuntu"` |
| `ol` | `Oracle Linux` | `1` | RHEL clone |
| `opensuse-*` | various openSUSE | - | |
| `raspbian` | `Raspbian` | - | `LINUX_VERSION_LIKE="Debian"` |
| `rhel` / `redhat` | `RHEL` | `1` | |
| `rocky` | `Rocky Linux` | `1` | RHEL clone |
| `ubuntu` | `Ubuntu` | - | |

Also sets `LINUX_VERSION_LIKE` for derivative distros (e.g., Kali is "like Debian", Linux Mint is "like Ubuntu").

#### Layer 2: Legacy release files (lines 548-757)

Fallback for systems without `/etc/os-release`. Checks files in this order:
- `/etc/alpine-release`
- `/etc/system-release` (Amazon)
- `/etc/arch-release`
- `/etc/debian_version` + `/etc/lsb-release` (Debian/Ubuntu)
- `/etc/redhat-release` (CentOS, Fedora, Oracle, Scientific, Red Hat)
- `/etc/slackware-version`, `/etc/SuSE-release`, `/etc/gentoo-release`, etc.

#### Layer 3: `lsb_release` override (lines 611-620)

Special handling for Linux Mint, which may initially be detected as Debian/Ubuntu:
```sh
if [ -x /usr/bin/lsb_release ]; then
    FIND=$(lsb_release --id | awk -F: '{ print $2 }' | awk '{ print $1 }')
    if [ "${FIND}" = "LinuxMint" ]; then ...
```

#### Final assembly (lines 760-765)
```sh
if [ ! "${LINUX_VERSION}" = "" -a "${OS_NAME}" = "Linux" ]; then
    OS_NAME="${LINUX_VERSION}"
fi
if [ "${OS_FULLNAME}" = "" ]; then OS_FULLNAME=$(uname -s -r); fi
```

**Evidence**: `include/osdetection` lines 140-766.

---

## 3. Key Variables Set

| Variable | Purpose | Example values |
|---|---|---|
| `OS` | Top-level OS family | `Linux`, `macOS`, `FreeBSD`, `Solaris`, `AIX` |
| `OS_NAME` | Human-readable distro name | `Debian`, `CentOS Linux`, `Ubuntu` |
| `OS_VERSION` | Major version | `12`, `9`, `22.04` |
| `OS_FULLNAME` | Pretty name | `Debian 12`, `Ubuntu 22.04.3 LTS` |
| `LINUX_VERSION` | Linux distro identifier | `Debian`, `Ubuntu`, `CentOS`, `Arch Linux` |
| `LINUX_VERSION_LIKE` | Parent distro family | `Debian`, `Ubuntu` |
| `OS_REDHAT_OR_CLONE` | Boolean flag | `0` or `1` |
| `OPENSOLARIS` | Boolean flag (Solaris only) | `0` or `1` |
| `HOMEDIRS` | Default home directory paths | `/home`, `/Users` |
| `HARDWARE` | CPU architecture | `x86_64`, `aarch64` |
| `FIND_BINARIES` | Binary search command | `whereis -b`, `whereis -q -a -b` |
| `SYSCTL_READKEY` | sysctl read command | `sysctl -n`, `""` |
| `OS_KERNELVERSION` | Kernel version (short) | `5.15.0`, `6.1` |

Initialized in `include/consts` lines 153-154, 216-220.

---

## 4. Post-Detection Actions (still in `osdetection`)

### 4.1 Echo binary adaptation (lines 916-951)

A second `case ${OS}` determines the correct `echo` command variant:

| OS | `ECHOCMD` | `ECHONB` (no newline) |
|---|---|---|
| AIX | `echo` | `printf` |
| DragonFly/FreeBSD/NetBSD | `echo -e` | `echo -n` |
| macOS | `echo` | `/bin/echo -n` |
| Solaris | `echo` | `/usr/ucb/echo -n` |
| Linux | `echo -e` (or `/bin/echo -e` for dash) | default |

### 4.2 BusyBox detection (lines 953-964)

Checks if `/bin/ps` symlinks to `/bin/busybox`.

### 4.3 QNAP detection (lines 968-971)

Checks for `/share/CACHEDEV1_DATA/.qpkg`.

### 4.4 End-of-Life (EOL) check (lines 973-1010)

Uses `OS_FULLNAME` to search `db/software-eol.db` for a matching EOL date:
```sh
EOL_TIMESTAMP=$(awk -v value="${FIND}" -F: '{if ($1=="os" && value ~ $2){print $4}}' ${DBDIR}/software-eol.db | head -n 1)
```

The EOL database format is: `os:<name pattern>:<date>:<epoch timestamp>:`

If the OS is past EOL, `EOL=1` and a warning is generated in `lynis` line 683:
```sh
ReportWarning "GEN-0010" "This version ${OS_VERSION} is marked end-of-life as of ${EOL_DATE}"
```

**Evidence**: `include/osdetection` lines 973-1010, `lynis` lines 678-686, `db/software-eol.db`.

---

## 5. How OS Variables Affect Test Filtering

### 5.1 The `Register()` function (`include/functions` lines 2605-2790)

Every test calls `Register` with metadata. The function applies a cascade of skip conditions:

1. **Profile-based skip** (line 2706): `TEST_SKIP_ALWAYS` list
2. **Skip-tests list** (line 2713): `SKIP_TESTS` from profile
3. **Test whitelist** (line 2719): `TESTS_TO_PERFORM`
4. **Weight filter** (line 2725-2726): Heavy/Medium test intensity
5. **OS filter** (lines 2729-2738): **Key mechanism** --
6. **Category filter** (line 2741)
7. **Platform/hardware filter** (lines 2746-2754)
8. **Package manager filter** (line 2757)
9. **Prerequisites** (line 2760): `PREQS_MET`
10. **Root-only filter** (line 2763)

### 5.2 The `--os` filter (the critical OS-based test gating)

```sh
# Test if our OS is the same as the requested OS (can be multiple values)
if [ ${SKIPTEST} -eq 0 -a -n "${TEST_NEED_OS}" ]; then
    HASMATCH=0
    for I in ${TEST_NEED_OS}; do
        if [ "${I}" = "${OS}" ]; then HASMATCH=1; fi
    done
    if [ ${HASMATCH} -eq 0 ]; then
        SKIPTEST=1; SKIPREASON="Incorrect guest OS (${TEST_NEED_OS} only)"
    fi
fi
```

This compares the `--os` argument of each test against the detected `${OS}` variable. If there's no match, the test is skipped.

**Evidence**: `include/functions` lines 2729-2738.

### 5.3 Examples of OS-specific test declarations

From `include/tests_firewalls`:

| Test ID | `--os` flag | Description |
|---|---|---|
| `FIRE-4502` | `Linux` | iptables kernel module |
| `FIRE-4518` | (none) | pf firewall (BSD/macOS) |
| `FIRE-4526` | `Solaris` | ipf status |
| `FIRE-4530` | `FreeBSD` | IPFW status |
| `FIRE-4532` | `macOS` | macOS Application Firewall |
| `FIRE-4534` | `macOS` | macOS outbound firewalls |
| `FIRE-4536` | `Linux` | nftables status |

Tests without `--os` run on all platforms (unless skipped by `PREQS_MET`).

**Evidence**: `include/tests_firewalls` lines 40, 242, 368, 386, 418, 440, 508.

### 5.4 `PREQS_MET` as a secondary OS-aware filter

Tests also use `PREQS_MET` to gate on OS-derived conditions before registering:

```sh
# From include/tests_boot_services lines 740-747:
if [ "${LINUX_VERSION}" = "Debian" ] || [ "${LINUX_VERSION}" = "Ubuntu" ] ||
       [ "${LINUX_VERSION_LIKE}" = "Debian" ] || [ "${LINUX_VERSION_LIKE}" = "Ubuntu" ]; then
    PREQS_MET="YES"
else
    PREQS_MET="NO"
fi
Register --test-no BOOT-5180 --os Linux --preqs-met ${PREQS_MET} ...
```

This two-layer approach (OS filter + PREQS_MET) allows tests to be:
1. First gated on broad OS family (`--os Linux`)
2. Then gated on specific distro family (`LINUX_VERSION` / `LINUX_VERSION_LIKE`)

### 5.5 `OS_REDHAT_OR_CLONE` usage

Used in specific tests to gate RHEL-family behavior:

```sh
# include/tests_logging line 602:
if [ ${OS_REDHAT_OR_CLONE} -eq 1 ]; then
    # RHEL-specific log check
```

### 5.6 `OPENSOLARIS` usage

Set to `1` for illumos-based Solaris derivatives (OmniOS, OpenIndiana, SmartOS, Tribblix). Used to gate tests that only apply to OpenSolaris vs Oracle Solaris.

---

## 6. How OS Variables Affect the Report

### 6.1 Report file output (`lynis` lines 561-567)

```sh
Report "os=${OS}"
Report "os_name=${OS_NAME}"
Report "os_fullname=${OS_FULLNAME}"
Report "os_version=${OS_VERSION}"
if [ "${OS}" = "Linux" ]; then Report "linux_version=${LINUX_VERSION}"; fi
if [ -n "${OS_KERNELVERSION}" ]; then Report "os_kernel_version=${OS_KERNELVERSION}"; fi
if [ -n "${OS_KERNELVERSION_FULL}" ]; then Report "os_kernel_version_full=${OS_KERNELVERSION_FULL}"; fi
```

### 6.2 EOL warnings in report (`lynis` lines 678-686)

```sh
if [ ${EOL} -eq 1 ]; then
    ReportWarning "GEN-0010" "This version ${OS_VERSION} is marked end-of-life as of ${EOL_DATE}"
```

### 6.3 Hardening index (`include/report` line 334)

The hardening index (`HPINDEX`) is calculated from all tests that ran. Since OS detection determines which tests run, it indirectly shapes the hardening score.

### 6.4 HostID generation (`include/functions` lines 945-1029)

Uses `case "${OS}"` to select the MAC address extraction method per platform (AIX uses `entstat`, FreeBSD/DragonFly use `ifconfig`, Linux uses `/sys/class/net` or `ip`, etc.).

---

## 7. Summary: Flow Diagram

```
uname
  |
  v
case $(uname) --> OS, basic OS_NAME, OS_VERSION
  |
  +--> Linux? --> /etc/os-release? --> ID= --> LINUX_VERSION, OS_REDHAT_OR_CLONE, LINUX_VERSION_LIKE
  |                |
  |                +--> Fallback: /etc/*-release files
  |                +--> Override: lsb_release for Linux Mint
  |
  +--> Darwin? --> /usr/bin/sw_vers? --> version table --> macOS name
  |
  +--> SunOS? --> /etc/os-release? --> illumos? --> /etc/release text
  |
  +--> BSD? --> simple uname parsing
  |
  +--> AIX? --> oslevel
  |
  v
Post-detection: echo binary, BusyBox, QNAP, EOL check
  |
  v
Variables used by:
  - Register() --os filter (skip tests not matching OS)
  - PREQS_MET (distro-specific prerequisites)
  - OS_REDHAT_OR_CLONE (RHEL-family test gates)
  - LINUX_VERSION / LINUX_VERSION_LIKE (distro-aware test logic)
  - Report file (os=, os_name=, os_fullname=, linux_version=)
  - EOL warning (GEN-0010)
  - HostID generation (platform-specific MAC address extraction)
```

---

## 8. Commands for Local Verification

### Reproduce OS detection on your machine:

```sh
# Step 1: See what uname returns (the primary branch selector)
uname

# Step 2: Run Lynis and check the report file
./lynis audit system
cat /var/log/lynis-report.dat | grep -E '^os=|^os_name=|^os_fullname=|^os_version=|^linux_version='

# Step 3: Verify /etc/os-release parsing manually
cat /etc/os-release
awk -F= '/^PRETTY_NAME=/ {print substr($2,2,length($2)-2)}' /etc/os-release
grep "^ID=" /etc/os-release | awk -F= '{print $2}' | tr -d '"'

# Step 4: Check EOL database for your OS
grep -i "your_os_name" db/software-eol.db

# Step 5: See which tests would be skipped due to OS mismatch
./lynis audit system --quick 2>/dev/null
grep "Incorrect guest OS" /var/log/lynis.log

# Step 6: On macOS, verify sw_vers
sw_vers -productName
sw_vers -productVersion

# Step 7: Verify the full detection without running a full scan
# (source the file in a subshell to see variables)
sh -c 'OS=""; . ./include/osdetection; echo "OS=$OS OS_NAME=$OS_NAME LINUX_VERSION=$LINUX_VERSION"'
```

### Trace test filtering:

```sh
# Count tests skipped due to OS mismatch
grep -c "Incorrect guest OS" /var/log/lynis.log

# List all tests that require a specific OS
grep -r '\-\-os Linux' include/tests_* | wc -l
grep -r '\-\-os macOS' include/tests_*
grep -r '\-\-os FreeBSD' include/tests_*
grep -r '\-\-os Solaris' include/tests_*

# See LINUX_VERSION-based PREQS_MET gating
grep -n 'LINUX_VERSION.*PREQS\|LINUX_VERSION_LIKE.*PREQS' include/tests_*
```

---

## Key Files Referenced

| File | Role |
|---|---|
| `include/osdetection` | Primary OS detection logic (1015 lines) |
| `include/consts` | Variable initialization (lines 153-154, 216-220) |
| `include/functions` | `Register()` function with `--os` filter (lines 2605-2790) |
| `include/report` | Report output and hardening index |
| `lynis` | Main script: sources osdetection (line 514), writes report (lines 561-567), EOL warning (lines 678-686) |
| `db/software-eol.db` | EOL date database (pattern-matched against `OS_FULLNAME`) |
| `include/tests_firewalls` | Firewall tests with OS-specific `--os` flags |
| `include/tests_boot_services` | Boot tests using `LINUX_VERSION`/`LINUX_VERSION_LIKE` for PREQS_MET |
| `include/tests_ports_packages` | Package manager tests gated on `LINUX_VERSION` |
| `include/tests_logging` | Logging tests using `OS_REDHAT_OR_CLONE` |
| `include/tests_networking` | BSD-specific networking tests (NETW-3014) |
