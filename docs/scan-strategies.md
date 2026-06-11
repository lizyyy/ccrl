# Scan Strategy Guide for Java App Developers

This document explains how to choose the right scan strategy in the AltBeacon Android Beacon Library, and clarifies the timing constraints around key configuration methods.

## Scan Strategy vs. Scan Period — Two Independent Concepts

These are often confused. They control different things.

### Scan Period (When and How Long)

Scan periods define **the duration and interval** of BLE scan cycles. They are strategy-agnostic — the same values apply regardless of which scan strategy you choose.

```java
Settings settings = new Settings.Builder()
    .setScanPeriods(new Settings.ScanPeriods(
        1100,    // foregroundScanPeriodMillis — scan for 1.1s in foreground
        0,       // foregroundBetweenScanPeriodMillis — no pause between foreground scans
        10000,   // backgroundScanPeriodMillis — scan for 10s in background
        0        // backgroundBetweenScanPeriodMillis — no pause between background scans
    ))
    .build();
beaconManager.adjustSettings(settings);
```

- **Foreground periods** apply while your app is in the foreground.
- **Background periods** apply while your app is in the background.
- Scan period changes take effect immediately without unbinding consumers.

### Scan Strategy (How Scanning is Performed)

Scan strategy defines **which Android mechanism** performs the BLE scan. It determines the underlying OS integration — `JobScheduler`, bound `Service`, foreground `Service`, or hardware scan filter intents.

```java
Settings settings = new Settings.Builder()
    .setScanStrategy(new Settings.ForegroundServiceScanStrategy(notification, notificationId))
    .build();
beaconManager.adjustSettings(settings);
```

- Strategy changes require **unbinding and rebinding** all consumers.
- The strategy is set once before binding; changing it mid-session triggers a full rebind cycle.

## The Four Scan Strategies

### 1. JobServiceScanStrategy (Default on Android 8+)

```java
new Settings.JobServiceScanStrategy(
    208352939,  // immediateJobId — must match AndroidManifest.xml
    208352940,  // periodicJobId — must match AndroidManifest.xml
    true        // jobPersistenceEnabled — survive device reboot
)
```

**When to use:**
- Your app targets Android 8.0 (API 26) or above.
- You need reliable background scanning without a persistent notification.
- You accept the ~15-minute minimum interval for periodic background scans (enforced by `JobScheduler` on Android 8+).
- This is the **default strategy on Android 8+**. If you do nothing, this is what you get.

**How it works:** Uses Android's `JobScheduler` API to schedule scan jobs via `ScanJob` (an `android.app.job.JobService`). The system batches and optimizes job execution. No foreground service or notification is needed.

**Manifest requirement:** Your `AndroidManifest.xml` must declare `ScanJob` with matching job IDs:

```xml
<service android:name="org.altbeacon.beacon.service.ScanJob"
    android:permission="android.permission.BIND_JOB_SERVICE">
    <meta-data android:name="immediateScanJobId" android:value="208352939" />
    <meta-data android:name="periodicScanJobId" android:value="208352940" />
</service>
```

### 2. BackgroundServiceScanStrategy (Default below Android 8)

```java
new Settings.BackgroundServiceScanStrategy()
```

**When to use:**
- Your app targets Android versions below 8.0 (API < 26).
- You need a simple bound service for scanning.
- You understand that on Android 8+, the system will kill background services, so beacon callbacks may stop in the background.

**Warning:** On Android 8+, this strategy logs a warning:

> "Using the BackgroundService scan strategy on Android 8+ may disable delivery of beacon callbacks in the background."

This is the **default strategy on Android versions below 8.0**.

**How it works:** Uses a standard bound `BeaconService` (an Android `Service`). The service stays alive while consumers are bound. On Android 8+, background execution limits may cause the system to stop the service.

### 3. ForegroundServiceScanStrategy

```java
Notification notification = new NotificationCompat.Builder(context, "channel_id")
    .setContentTitle("Scanning for beacons")
    .setSmallIcon(R.drawable.ic_scan)
    .build();

new Settings.ForegroundServiceScanStrategy(notification, 1)  // notification, notificationId
```

**When to use:**
- You need **continuous, reliable scanning** even when the app is in the background on Android 8+.
- You are willing to show a persistent notification to the user.
- Common for kiosk apps, inventory tracking, or any app that scans 24/7.

**How it works:** Calls `enableForegroundServiceScanning()` internally, which starts `BeaconService` as a foreground service via `startForegroundService()`. The persistent notification is required by Android. On Android Q+, the service runs with `FOREGROUND_SERVICE_TYPE_LOCATION`.

**Requirements:**
- You must declare the `FOREGROUND_SERVICE` permission in your manifest.
- On Android 10+, you also need `FOREGROUND_SERVICE_LOCATION`.
- You must provide a valid `Notification` and a unique notification ID.

### 4. IntentScanStrategy

```java
new Settings.IntentScanStrategy()
```

**When to use:**
- You need **battery-efficient background scanning** on Android 8+.
- You only need to detect beacon region enter/exit events, not continuous ranging.
- You want to avoid a foreground service and notification entirely.
- Your beacons have stable identifiers that can be expressed as hardware scan filters.

**How it works:** Uses Android 8+'s hardware scan filter mechanism. The BLE controller delivers scan results via `PendingIntent` even when your app process is not running. The `IntentScanStrategyCoordinator` manages the lifecycle, including backup scans and failover detection.

**Limitations:**
- Ranging (continuous RSSI updates) is not supported in the background — only region enter/exit.
- Hardware scan filter slots are limited (typically 10-30 per device).
- If the strategy fails (e.g., filters exhausted), it may failover to `JobServiceScanStrategy`.

## Timing Constraints for Configuration Methods

Both `setEnableScheduledScanJobs()` and `enableForegroundServiceScanning()` have strict timing requirements. **They must be called before any beacon consumers are bound** (i.e., before `startRanging()` or `startMonitoring()`).

### setEnableScheduledScanJobs(boolean)

```java
// CORRECT — called before binding
beaconManager.setEnableScheduledScanJobs(true);
beaconManager.startMonitoring(region);  // binding happens here

// WRONG — throws IllegalStateException
beaconManager.startMonitoring(region);
beaconManager.setEnableScheduledScanJobs(true);  // IllegalStateException!
```

- **Must be called before** `startRanging()` or `startMonitoring()`.
- Calling it after consumers are bound throws `IllegalStateException("Method must be called before starting ranging or monitoring")`.
- Only effective on Android 5.0+ (API 21). On older versions, it silently does nothing.
- You normally do not call this directly — the scan strategy's `configure()` method handles it.

### enableForegroundServiceScanning(Notification, int)

```java
// CORRECT — called before binding
Notification notification = buildNotification();
beaconManager.enableForegroundServiceScanning(notification, 1);
beaconManager.startMonitoring(region);

// WRONG — throws IllegalStateException
beaconManager.startMonitoring(region);
beaconManager.enableForegroundServiceScanning(notification, 1);  // IllegalStateException!
```

- **Must be called before** `startRanging()` or `startMonitoring()`.
- Calling it after consumers are bound throws `IllegalStateException("May not be called after consumers are already bound.")`.
- Passing a null notification throws `NullPointerException`.
- Internally calls `setEnableScheduledScanJobs(false)` to disable the job scheduler.
- You normally do not call this directly — use `ForegroundServiceScanStrategy` instead.

### The Recommended Approach: Use Settings

Do not call `setEnableScheduledScanJobs()` or `enableForegroundServiceScanning()` directly. Instead, configure everything through `Settings` before binding:

```java
// Build your settings with the desired strategy and periods
Settings settings = new Settings.Builder()
    .setScanStrategy(new Settings.ForegroundServiceScanStrategy(notification, 1))
    .setScanPeriods(new Settings.ScanPeriods(1100, 0, 10000, 0))
    .setLongScanForcingEnabled(true)
    .build();

// Apply settings BEFORE starting ranging/monitoring
beaconManager.adjustSettings(settings);

// Now it's safe to bind consumers
beaconManager.startMonitoring(region);
```

If you change the scan strategy after consumers are already bound, the library automatically unbinds and rebinds them. However, this causes a brief interruption in scanning.

## Decision Matrix

| Requirement | Recommended Strategy |
|---|---|
| Default behavior, Android 8+ | `JobServiceScanStrategy` (default) |
| Default behavior, below Android 8 | `BackgroundServiceScanStrategy` (default) |
| Continuous reliable scanning, Android 8+ | `ForegroundServiceScanStrategy` |
| Battery-efficient background enter/exit only | `IntentScanStrategy` |
| No notification, periodic background scans | `JobServiceScanStrategy` |
| Simple foreground-only scanning | `BackgroundServiceScanStrategy` |

## Android 12+ Foreground Service Restrictions

On Android 12+ (API 31), `startForegroundService()` may throw `ServiceStartNotAllowedException` when the app is in the background. The library handles this by falling back to `JobServiceScanStrategy` automatically. You can manually retry after a qualifying event (e.g., user brings the app to the foreground) by calling `BeaconManager.retryForegroundServiceScanning()`.
