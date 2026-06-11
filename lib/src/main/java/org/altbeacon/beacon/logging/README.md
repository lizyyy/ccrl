# Logging in the Android Beacon Library

## TL;DR — Which API Should I Use?

| Goal | API | One-liner |
|------|-----|-----------|
| Turn on all debug logs | `BeaconManager.setDebug(true)` | Recommended for most developers |
| Turn off debug logs (default) | `BeaconManager.setDebug(false)` | Restores info-level logging |
| Set via Settings object | `Settings(debug = true)` | Declarative, bundled with other settings |
| Choose a specific built-in level | `LogManager.setLogger(Loggers.warningLogger())` | Fine-grained control |
| Plug in your own logger | `LogManager.setLogger(new MyLogger())` | Custom destinations (Crashlytics, file, etc.) |
| Silence the library completely | `LogManager.setLogger(Loggers.empty())` | Zero log output |

## Architecture Overview

```
Settings.debug ──► BeaconManager.setDebug(boolean)
                        │
                        ├──► LogManager.setLogger(...)              ← which levels are emitted
                        └──► LogManager.setVerboseLoggingEnabled(…) ← performance guard flag

Library code ──► LogManager.d(TAG, "msg %s", arg)
                        │
                        └──► delegates to active Logger implementation
```

There are **two independent controls**:

1. **`LogManager.setLogger(Logger)`** — Determines *which log levels* reach output (Logcat / your custom destination).
2. **`LogManager.setVerboseLoggingEnabled(boolean)`** — A **performance guard flag**. Hot-path scanning code wraps expensive string-building in `if (LogManager.isVerboseLoggingEnabled())`. This does *not* filter log levels — it just prevents building costly strings when nobody will read them.

`BeaconManager.setDebug(boolean)` keeps both in sync automatically and is the recommended entry point for most apps.

## Quick Start

### Option 1 — Simple toggle (recommended)

```java
// In your Application.onCreate() or Activity
BeaconManager.setDebug(true);   // verbose + debug + info + warn + error
BeaconManager.setDebug(false);  // info + warn + error (default)
```

### Option 2 — Via Settings (Kotlin)

```kotlin
val settings = Settings(debug = true)
beaconManager.adjustSettings(settings)
```

### Option 3 — Via Settings.Builder (Java)

```java
Settings settings = new Settings.Builder()
    .setDebug(true)
    .build();
beaconManager.adjustSettings(settings);
```

## Built-in Logger Implementations

Obtain via `Loggers.*()` factory methods — each returns a singleton.

| Factory method | Class | v | d | i | w | e |
|---|---|---|---|---|---|---|
| `Loggers.verboseLogger()` | `VerboseAndroidLogger` | Y | Y | Y | Y | Y |
| `Loggers.infoLogger()` | `InfoAndroidLogger` | - | - | Y | Y | Y |
| `Loggers.warningLogger()` | `WarningAndroidLogger` | - | - | - | Y | Y |
| `Loggers.empty()` | `EmptyLogger` | - | - | - | - | - |
| `Loggers.apiTrackingLogger()` | `ApiTrackingLogger` | Y | Y | Y | Y | Y |

> `ApiTrackingLogger` additionally records every message starting with `"API"` into a timestamped list accessible via `getApiCalls()` / `clearApiCalls()`.

### Default

Out of the box the library uses `Loggers.infoLogger()` with `verboseLoggingEnabled = false`.

## Writing a Custom Logger

Implement the `Logger` interface (10 methods: v/d/i/w/e, each with and without `Throwable`):

```java
import org.altbeacon.beacon.logging.Logger;

public class CrashlyticsLogger implements Logger {

    @Override public void v(String tag, String message, Object... args) {
        // Verbose: usually a no-op in production
    }
    @Override public void v(Throwable t, String tag, String message, Object... args) { }

    @Override public void d(String tag, String message, Object... args) {
        // Debug: also usually a no-op in production
    }
    @Override public void d(Throwable t, String tag, String message, Object... args) { }

    @Override public void i(String tag, String message, Object... args) {
        FirebaseCrashlytics.getInstance().log(format(message, args));
    }
    @Override public void i(Throwable t, String tag, String message, Object... args) {
        FirebaseCrashlytics.getInstance().log(format(message, args));
    }

    @Override public void w(String tag, String message, Object... args) {
        FirebaseCrashlytics.getInstance().log("WARN: " + format(message, args));
    }
    @Override public void w(Throwable t, String tag, String message, Object... args) {
        FirebaseCrashlytics.getInstance().recordException(t);
    }

    @Override public void e(String tag, String message, Object... args) {
        FirebaseCrashlytics.getInstance().log("ERROR: " + format(message, args));
    }
    @Override public void e(Throwable t, String tag, String message, Object... args) {
        FirebaseCrashlytics.getInstance().recordException(t);
    }

    private String format(String message, Object... args) {
        return args.length == 0 ? message : String.format(message, args);
    }
}
```

Register it at startup:

```java
LogManager.setLogger(new CrashlyticsLogger());
LogManager.setVerboseLoggingEnabled(true);  // set true if you want guarded messages too
```

## Important Notes

1. **Always pair `setLogger` and `setVerboseLoggingEnabled` when calling them directly.**
   If you set `Loggers.verboseLogger()` but forget `setVerboseLoggingEnabled(true)`, you will see v/d/i/w/e output but miss some detail messages from scanning hot paths (e.g. in `BeaconParser`, `ScanHelper`) that are guarded by `isVerboseLoggingEnabled()`. Using `BeaconManager.setDebug(true)` avoids this pitfall by setting both.

2. **`setVerboseLoggingEnabled` is NOT a log-level filter.**
   It is a performance optimization flag. ~25 call sites in hot-path code use `if (LogManager.isVerboseLoggingEnabled())` to skip expensive string construction. The actual level filtering is done entirely by the `Logger` implementation.

3. **`LogManager.setLogger(null)` throws `NullPointerException`.**
   To silence logging, use `Loggers.empty()` instead of `null`.

4. **Loggers are singletons.**
   `Loggers.verboseLogger()` always returns the same instance. Safe to compare with `==`.

5. **Thread safety.**
   `setLogger` and `setVerboseLoggingEnabled` write to static fields without synchronization. Set them once at app startup (e.g. in `Application.onCreate()`) before beacon scanning begins, and avoid changing them from background threads.

6. **`Settings.debug` vs `BeaconManager.setDebug()`.**
   `Settings(debug = true)` internally calls `BeaconManager.setDebug(true)` when the settings are applied. The effect is identical; `Settings` is useful when you want to configure debug logging together with other library settings in a single call.

## API Decision Flowchart

```
Do you need a custom log destination (file, Crashlytics, etc.)?
  ├─ YES → implement Logger, call LogManager.setLogger() + setVerboseLoggingEnabled()
  └─ NO
       ├─ Do you need a specific built-in level (e.g. warnings only)?
       │    └─ YES → LogManager.setLogger(Loggers.warningLogger())
       └─ NO
            ├─ Are you already using Settings for other config?
            │    └─ YES → Settings(debug = true/false)
            └─ NO → BeaconManager.setDebug(true/false)   ← start here
```
