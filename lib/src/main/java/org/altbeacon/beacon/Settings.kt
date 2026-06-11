package org.altbeacon.beacon

import android.app.Notification
import android.os.Build
import org.altbeacon.beacon.distance.DistanceCalculatorFactory
import org.altbeacon.beacon.distance.ModelSpecificDistanceCalculatorFactory
import org.altbeacon.beacon.logging.LogManager
import org.altbeacon.beacon.service.RssiFilter
import org.altbeacon.beacon.service.RunningAverageRssiFilter
import org.altbeacon.beacon.simulator.BeaconSimulator

/**
 * Immutable snapshot of all library settings with every field resolved to a concrete value.
 *
 * Obtain the current snapshot via [BeaconManager.getActiveSettings]. The returned object is a
 * copy; mutating it has no effect on the running library. To change settings, build a [Settings]
 * delta and pass it to [BeaconManager.adjustSettings] or [BeaconManager.replaceSettings].
 */
data class AppliedSettings (
    val debug: Boolean = Settings.Defaults.debug,
    val regionStatePersistenceEnabled: Boolean = Settings.Defaults.regionStatePeristenceEnabled,
    val hardwareEqualityEnforced: Boolean = Settings.Defaults.hardwareEqualityEnforced,
    val scanPeriods: Settings.ScanPeriods = Settings.Defaults.scanPeriods,
    val regionExitPeriodMillis: Int = Settings.Defaults.regionExitPeriodMillis,
    val useTrackingCache: Boolean = Settings.Defaults.useTrackingCache,
    val maxTrackingAgeMillis: Int = Settings.Defaults.maxTrackingAgeMillis,
    val manifestCheckingDisabled: Boolean = Settings.Defaults.manifestCheckingDisabled,
    val beaconSimulator: BeaconSimulator = Settings.Defaults.beaconSimulator,
    val rssiFilterImplClass: Class<*>? = Settings.Defaults.rssiFilterImplClass,
    val distanceModelUpdateUrl: String = Settings.Defaults.distanceModelUpdateUrl,
    val distanceCalculatorFactory: DistanceCalculatorFactory = Settings.Defaults.distanceCalculatorFactory,
    val scanStrategy: Settings.ScanStrategy = Settings.Defaults.scanStrategy.clone(),
    val longScanForcingEnabled: Boolean = Settings.Defaults.longScanForcingEnabled

    ) {
    companion object {
        /**
         * Makes a new settings object from the active settings, applying the non-null changes in the delta
         */
        fun fromDeltaSettings(settings: AppliedSettings, delta:Settings) : AppliedSettings {
            return AppliedSettings(scanPeriods = delta.scanPeriods ?: settings.scanPeriods, debug = delta.debug ?: settings.debug, regionStatePersistenceEnabled = delta.regionStatePersistenceEnabled ?: settings.regionStatePersistenceEnabled, useTrackingCache = delta.useTrackingCache ?: settings.useTrackingCache, hardwareEqualityEnforced = delta.hardwareEqualityEnforced ?: settings.hardwareEqualityEnforced,
                regionExitPeriodMillis = delta.regionExitPeriodMillis ?: settings.regionExitPeriodMillis, maxTrackingAgeMillis = delta.maxTrackingAgeMillis ?: settings.maxTrackingAgeMillis, manifestCheckingDisabled = delta.manifestCheckingDisabled ?: settings.manifestCheckingDisabled,
                beaconSimulator = delta.beaconSimulator ?: settings.beaconSimulator, rssiFilterImplClass = delta.rssiFilterClass ?: settings.rssiFilterImplClass, scanStrategy = delta.scanStrategy?.clone() ?: settings.scanStrategy, longScanForcingEnabled = delta.longScanForcingEnabled ?: settings.longScanForcingEnabled, distanceModelUpdateUrl = delta.distanceModelUpdateUrl ?: settings.distanceModelUpdateUrl,
                distanceCalculatorFactory = delta.distanceCalculatorFactory ?: settings.distanceCalculatorFactory)
        }
        fun withDefaultValues(): AppliedSettings {
            return AppliedSettings(scanPeriods = Settings.Defaults.scanPeriods, debug = Settings.Defaults.debug, regionStatePersistenceEnabled = Settings.Defaults.regionStatePeristenceEnabled, useTrackingCache = Settings.Defaults.useTrackingCache, hardwareEqualityEnforced = Settings.Defaults.hardwareEqualityEnforced,
                regionExitPeriodMillis = Settings.Defaults.regionExitPeriodMillis, maxTrackingAgeMillis = Settings.Defaults.maxTrackingAgeMillis, manifestCheckingDisabled = Settings.Defaults.manifestCheckingDisabled,
                beaconSimulator = Settings.Defaults.beaconSimulator, rssiFilterImplClass = Settings.Defaults.rssiFilterImplClass, scanStrategy = Settings.Defaults.scanStrategy.clone(), longScanForcingEnabled = Settings.Defaults.longScanForcingEnabled, distanceModelUpdateUrl = Settings.Defaults.distanceModelUpdateUrl,
                distanceCalculatorFactory = Settings.Defaults.distanceCalculatorFactory)
        }
        fun fromSettings(other: AppliedSettings) : AppliedSettings {
            return AppliedSettings(scanPeriods = other.scanPeriods, debug = other.debug, regionStatePersistenceEnabled = other.regionStatePersistenceEnabled, useTrackingCache = other.useTrackingCache, hardwareEqualityEnforced = other.hardwareEqualityEnforced,
                regionExitPeriodMillis = other.regionExitPeriodMillis, maxTrackingAgeMillis = other.maxTrackingAgeMillis, manifestCheckingDisabled = other.manifestCheckingDisabled,
                beaconSimulator = other.beaconSimulator, rssiFilterImplClass = other.rssiFilterImplClass, scanStrategy = other.scanStrategy.clone(), longScanForcingEnabled = other.longScanForcingEnabled, distanceModelUpdateUrl = other.distanceModelUpdateUrl, distanceCalculatorFactory = other.distanceCalculatorFactory)
        }
    }
}

/**
 * A delta object describing which library settings to change. Fields left `null` represent
 * "no change" — only non-null values are applied.
 *
 * **Java usage** — build with [Settings.Builder]:
 * ```java
 * Settings delta = new Settings.Builder()
 *     .setDebug(true)
 *     .setScanPeriods(new Settings.ScanPeriods(1100, 0, 10000, 300000))
 *     .build();
 * beaconManager.adjustSettings(delta);
 * ```
 *
 * **Kotlin usage** — use named constructor parameters:
 * ```kotlin
 * val delta = Settings(debug = true, scanPeriods = Settings.ScanPeriods(
 *     backgroundScanPeriodMillis = 10000))
 * beaconManager.adjustSettings(delta)
 * ```
 *
 * Pass the resulting object to one of the [BeaconManager] methods to apply it:
 *
 * | Method | Unspecified fields | Restarts scan? |
 * |---|---|---|
 * | [BeaconManager.adjustSettings] | left unchanged | yes, if scan-affecting settings changed |
 * | [BeaconManager.replaceSettings] | revert to [Defaults] | yes, if scan-affecting settings changed |
 * | [BeaconManager.revertSettings] | all revert to [Defaults] | yes, if scan-affecting settings changed |
 *
 * All three methods apply changes as a single transaction. If the [ScanStrategy] changes, active
 * consumers are unbound and rebound automatically. Non-strategy changes (scan periods, debug,
 * etc.) are pushed to the running scan service via [BeaconManager.applySettings], which is called
 * internally — you do not need to call it yourself after using one of the methods above.
 *
 * @see AppliedSettings
 * @see BeaconManager.getActiveSettings
 */
data class Settings(
    /**
     * Sets the log level on the library to debug (`true`) or info (`false`).
     * Default is `false`.
     */
    val debug: Boolean? = null,

    /**
     * Determines if monitored regions are persisted to app shared preferences so if the app
     * restarts, the same regions are monitored.
     * Default is `true`.
     */
    val regionStatePersistenceEnabled: Boolean? = null,
    /**
     * Determines if two beacons with the same identifiers but with different hardware MAC
     * addresses are treated as different beacons.
     * Default is `false`.
     */
    val hardwareEqualityEnforced: Boolean? = null,
    /**
     * Foreground and background scan-cycle durations and the pauses between them.
     * Default periods are defined in [ScanPeriods] (foreground: 1 100 ms on / 0 ms off;
     * background: 30 000 ms on / 300 000 ms off).
     *
     * **Note:** on Android 8+ with [JobServiceScanStrategy], a background between-scan period
     * shorter than 15 minutes has no practical effect because the OS limits scan scheduling.
     *
     * @see ScanPeriods
     */
    val scanPeriods: ScanPeriods? = null,
    /**
     * How many milliseconds to wait after seeing the last beacon in a region before marking it
     * as exited. Default is 30 000 ms.
     */
    val regionExitPeriodMillis: Int? = null,
    /**
     * Whether a tracking cache is used to avoid delivering duplicate beacon sightings within a
     * single scan cycle. Default is `true`.
     */
    val useTrackingCache: Boolean? = null,
    /**
     * Maximum age in milliseconds that a cached beacon tracking entry is considered valid.
     * Entries older than this are evicted regardless of scan cycle boundaries.
     * Default is 10 000 ms.
     */
    val maxTrackingAgeMillis: Int? = null,
    /**
     * When `true`, the library skips verifying that required permissions and services are
     * declared in the application manifest. Default is `false`.
     */
    val manifestCheckingDisabled: Boolean? = null,
    /**
     * Replaces the live Bluetooth scan source with a simulated one, useful for testing.
     * Set to an instance of [BeaconSimulator] to enable, or leave `null` / set to
     * [DisabledBeaconSimulator] to use real hardware.
     */
    val beaconSimulator: BeaconSimulator? = null,
    /**
     * The [RssiFilter] implementation class used to smooth received signal strength values
     * before distance estimation. Default is [RunningAverageRssiFilter].
     */
    val rssiFilterClass: Class<*>? = null,
    /**
     * URL from which the library downloads device-specific distance-calculation model
     * parameters. An empty string (the default) disables remote model updates.
     */
    val distanceModelUpdateUrl: String? = null,
    /**
     * Factory used to create the [DistanceCalculator][org.altbeacon.beacon.distance.DistanceCalculator]
     * instance. Default is [ModelSpecificDistanceCalculatorFactory][org.altbeacon.beacon.distance.ModelSpecificDistanceCalculatorFactory].
     */
    val distanceCalculatorFactory: DistanceCalculatorFactory? = null,
    /**
     * The strategy the library uses to schedule Bluetooth LE scans in the background.
     * Changing the strategy while consumers are bound causes an automatic unbind/rebind cycle.
     *
     * Available strategies:
     * - [JobServiceScanStrategy] — uses the Android [JobScheduler][android.app.job.JobScheduler] (default on Android 8+).
     * - [BackgroundServiceScanStrategy] — runs scans in a background service (default on Android 7 and below).
     * - [ForegroundServiceScanStrategy] — keeps a foreground service with a user-visible notification.
     * - [IntentScanStrategy] — receives scan results via [PendingIntent][android.app.PendingIntent].
     *
     * @see ScanStrategy
     */
    val scanStrategy: ScanStrategy? = null,
    /**
     * When `true`, forces the library to use longer scan windows even when the OS would
     * normally throttle them. Default is `false`.
     */
    val longScanForcingEnabled: Boolean? = null
    ) {
    companion object {
        fun fromSettings(other: Settings) : Settings {
             return Settings(scanPeriods = other.scanPeriods,
                 debug = other.debug,
                 regionStatePersistenceEnabled = other.regionStatePersistenceEnabled,
                 useTrackingCache = other.useTrackingCache,
                 hardwareEqualityEnforced = other.hardwareEqualityEnforced,
                 regionExitPeriodMillis = other.regionExitPeriodMillis,
                 maxTrackingAgeMillis = other.maxTrackingAgeMillis,
                 manifestCheckingDisabled = other.manifestCheckingDisabled,
                 beaconSimulator = other.beaconSimulator,
                 rssiFilterClass = other.rssiFilterClass,
                 scanStrategy = other.scanStrategy?.clone(),
                 longScanForcingEnabled = other.longScanForcingEnabled,
                 distanceModelUpdateUrl = other.distanceModelUpdateUrl,
                 distanceCalculatorFactory = other.distanceCalculatorFactory)
        }
        fun fromBuilder(builder: Builder) : Settings {
            return Settings(scanPeriods = builder._scanPeriods,
                debug = builder._debug, regionStatePersistenceEnabled = builder._regionStatePeristenceEnabled, useTrackingCache = builder._useTrackingCache, hardwareEqualityEnforced = builder._hardwareEqualityEnforced, regionExitPeriodMillis = builder._regionExitPeriodMillis,
                maxTrackingAgeMillis = builder._maxTrackingAgeMillis, manifestCheckingDisabled = builder._manifestCheckingDisabled, beaconSimulator = builder._beaconSimulator, rssiFilterClass = builder._rssiFilterClass, scanStrategy = builder._scanStrategy?.clone(), longScanForcingEnabled = builder._longScanForcingEnabled, distanceModelUpdateUrl = builder._distanceModelUpdateUrl,
                distanceCalculatorFactory = builder._distanceCalculatorFactory)
        }
    }
    /**
     * Default values for every setting. These are used when a field is not specified in a
     * [Settings] delta, or when [BeaconManager.revertSettings] is called.
     */
    object Defaults {
        const val debug = false
        val scanStrategy: ScanStrategy
        const val longScanForcingEnabled = false
        val scanPeriods = ScanPeriods()
        const val regionExitPeriodMillis = 30000
        const val useTrackingCache = true
        const val maxTrackingAgeMillis = 10000
        const val manifestCheckingDisabled = false
        val beaconSimulator = DisabledBeaconSimulator()
        val rssiFilterImplClass: Class<*> = RunningAverageRssiFilter::class.java
        const val regionStatePeristenceEnabled = true
        const val hardwareEqualityEnforced = false
        const val distanceModelUpdateUrl = "" // disabled
        val distanceCalculatorFactory = ModelSpecificDistanceCalculatorFactory()

        init{
            if (android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.O) {
                scanStrategy = JobServiceScanStrategy()
            }
            else {
                scanStrategy = BackgroundServiceScanStrategy()
            }
        }
    }

    /**
     * Java-friendly builder for constructing a [Settings] delta.
     *
     * Only call the setters for fields you want to change — unset fields remain `null` and will
     * be interpreted as "no change" by [BeaconManager.adjustSettings], or "revert to default" by
     * [BeaconManager.replaceSettings].
     *
     * Example:
     * ```java
     * Settings delta = new Settings.Builder()
     *     .setDebug(true)
     *     .setScanStrategy(new Settings.ForegroundServiceScanStrategy(notification, 1))
     *     .build();
     * beaconManager.adjustSettings(delta);
     * ```
     */
    class Builder {
        internal var _scanPeriods: ScanPeriods? = null
        internal var _debug: Boolean? = null
        internal var _regionStatePeristenceEnabled: Boolean? = null
        internal var _useTrackingCache: Boolean? = null
        internal var _hardwareEqualityEnforced: Boolean? = null
        internal var _regionExitPeriodMillis: Int? = null
        internal var _maxTrackingAgeMillis: Int? = null
        internal var _manifestCheckingDisabled: Boolean? = null
        internal var _beaconSimulator: BeaconSimulator? = null
        internal var _rssiFilterClass: Class<*>? = null
        internal var _distanceModelUpdateUrl: String? = null
        internal var _distanceCalculatorFactory: DistanceCalculatorFactory? = null
        internal var _scanStrategy: ScanStrategy? = null
        internal var _longScanForcingEnabled: Boolean? = null
        /** @see Settings.debug */
        fun setDebug(debug: Boolean): Builder {
            this._debug = debug
            return this
        }
        /** @see Settings.scanPeriods */
        fun setScanPeriods(scanPeriods: ScanPeriods): Builder {
            this._scanPeriods = scanPeriods
            return this
        }
        /** @see Settings.distanceModelUpdateUrl */
        fun setDistanceModelUpdateUrl(url: String): Builder {
            this._distanceModelUpdateUrl = url
            return this
        }
        /** @see Settings.distanceCalculatorFactory */
        fun setDistanceCalculatorFactory(factory: DistanceCalculatorFactory): Builder {
            this._distanceCalculatorFactory = factory
            return this
        }
        /** @see Settings.beaconSimulator */
        fun setBeaconSimulator(beaconSimulator: BeaconSimulator): Builder {
            this._beaconSimulator = beaconSimulator
            return this
        }
        /** @see Settings.scanStrategy */
        fun setScanStrategy(scanStrategy: ScanStrategy): Builder {
            this._scanStrategy = scanStrategy
            return this
        }
        /** @see Settings.longScanForcingEnabled */
        fun setLongScanForcingEnabled(longScanForcingEnabled: Boolean): Builder {
            this._longScanForcingEnabled = longScanForcingEnabled
            return this
        }
        /** @see Settings.rssiFilterClass */
        fun setRssiFilterClass(rssiFilterClass: Class<*>): Builder {
            this._rssiFilterClass = rssiFilterClass
            return this
        }
        fun build(): Settings {
            return fromBuilder(this)
        }
        // TODO: add all other setters
    }

    /**
     * Holds the four timing parameters that control Bluetooth LE scan duty-cycling.
     *
     * @property foregroundScanPeriodMillis duration of each scan cycle while the app is in the foreground (default 1 100 ms).
     * @property foregroundBetweenScanPeriodMillis pause between foreground scan cycles (default 0 ms — continuous).
     * @property backgroundScanPeriodMillis duration of each scan cycle while the app is in the background (default 30 000 ms).
     * @property backgroundBetweenScanPeriodMillis pause between background scan cycles (default 300 000 ms).
     */
    data class ScanPeriods (
        val foregroundScanPeriodMillis: Long = 1100,
        val foregroundBetweenScanPeriodMillis: Long  = 0,
        val backgroundScanPeriodMillis: Long  = 30000,
        val backgroundBetweenScanPeriodMillis: Long  = 300000
    )
    /**
     * Determines how the library schedules Bluetooth LE scans when the app moves to the
     * background. Changing the strategy on a running [BeaconManager] triggers an automatic
     * unbind/rebind cycle so the new strategy takes effect immediately.
     *
     * @see JobServiceScanStrategy
     * @see BackgroundServiceScanStrategy
     * @see ForegroundServiceScanStrategy
     * @see IntentScanStrategy
     */
    interface ScanStrategy: Comparable<ScanStrategy> {
        fun clone(): ScanStrategy

        /**
         * Internal use only.
         */
        fun configure(beaconManager: BeaconManager)
    }
    /**
     * Schedules scans through the Android [JobScheduler][android.app.job.JobScheduler].
     * This is the default strategy on Android 8+ (API 26+) and is the most battery-friendly
     * option, though the OS may delay background scans to ~15-minute intervals.
     *
     * @property immediateJobId job ID used for the immediate (foreground-triggered) scan job.
     * @property periodicJobId job ID used for the periodic background scan job.
     * @property jobPersistenceEnabled whether scheduled jobs survive a device reboot.
     */
    class JobServiceScanStrategy(val immediateJobId: Long = 208352939, val periodicJobId: Long = 208352940, val jobPersistenceEnabled: Boolean = true): ScanStrategy
        {
        override fun clone(): JobServiceScanStrategy {
            return JobServiceScanStrategy(this.immediateJobId, this.periodicJobId, this.jobPersistenceEnabled)
        }
            override fun equals(other: Any?): Boolean {
                val otherJobServiceScanStrategy =  other as? JobServiceScanStrategy
                if (otherJobServiceScanStrategy != null) {
                    return (this.immediateJobId == otherJobServiceScanStrategy.immediateJobId &&
                        this.periodicJobId == otherJobServiceScanStrategy.periodicJobId &&
                        this.jobPersistenceEnabled == otherJobServiceScanStrategy.jobPersistenceEnabled)
                }
                return false
            }

            override fun hashCode(): Int {
                return javaClass.hashCode()
            }

            override fun configure(beaconManager: BeaconManager) {
                beaconManager.setEnableScheduledScanJobs(true)
                beaconManager.setIntentScanningStrategyEnabled(false)
            }

            override fun compareTo(other: ScanStrategy): Int {
                return if (other is JobServiceScanStrategy) {
                    if (this.immediateJobId == other.immediateJobId &&
                        this.periodicJobId == other.periodicJobId &&
                        this.jobPersistenceEnabled == other.jobPersistenceEnabled) {
                        0
                    } else {
                        -1
                    }
                } else {
                    -1
                }
            }
        }
    /**
     * Runs scans in a plain background [Service][android.app.Service].
     * This is the default strategy on Android 7 and below. On Android 8+ the OS may kill
     * background services, so [JobServiceScanStrategy] or [ForegroundServiceScanStrategy] is
     * recommended instead.
     */
    class BackgroundServiceScanStrategy(): ScanStrategy
    {
        override fun clone(): BackgroundServiceScanStrategy {
            return BackgroundServiceScanStrategy()
        }
        override fun equals(other: Any?): Boolean {
            return other as? BackgroundServiceScanStrategy != null
        }

        override fun hashCode(): Int {
            return javaClass.hashCode()
        }
        override fun configure(beaconManager: BeaconManager) {
            beaconManager.setEnableScheduledScanJobs(false)
            beaconManager.setIntentScanningStrategyEnabled(false)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                LogManager.w(
                    "BackgroundServiceScanStrategy",
                    "Using the BackgroundService  scan strategy on Android 8+ may disable delivery of " +
                            "beacon callbacks in the background."
                )
            }
        }
        override fun compareTo(other: ScanStrategy): Int {
            return if (other is BackgroundServiceScanStrategy) {
                0
            } else {
                -1
            }
        }
    }
    /**
     * Keeps a foreground [Service][android.app.Service] with a persistent notification so scans
     * are not throttled by the OS. Use this when continuous beacon detection is required
     * regardless of whether the app is in the foreground.
     *
     * @property notification the [Notification][android.app.Notification] displayed while the service is running.
     * @property notificationId the ID passed to [Service.startForeground][android.app.Service.startForeground].
     */
    class ForegroundServiceScanStrategy(val notification: Notification, val notificationId: Int): ScanStrategy {
        var androidLScanningDisabled = true
        override fun clone(): ForegroundServiceScanStrategy {
           return ForegroundServiceScanStrategy(notification, notificationId)
        }
        override fun equals(other: Any?): Boolean {
            val otherForegroundServiceScanStrategy =  other as? ForegroundServiceScanStrategy
            if (otherForegroundServiceScanStrategy != null) {
                return (this.notificationId == otherForegroundServiceScanStrategy.notificationId &&
                        this.androidLScanningDisabled == otherForegroundServiceScanStrategy.androidLScanningDisabled)
            }
            return false
        }

        override fun hashCode(): Int {
            return javaClass.hashCode()
        }
        override fun configure(beaconManager: BeaconManager) {
            beaconManager.setEnableScheduledScanJobs(false)
            beaconManager.setIntentScanningStrategyEnabled(false)
            beaconManager.enableForegroundServiceScanning(notification, notificationId)
        }

        override fun compareTo(other: ScanStrategy): Int {
            return if (other is ForegroundServiceScanStrategy) {
                if (this.notificationId == other.notificationId &&
                    this.androidLScanningDisabled == other.androidLScanningDisabled) {
                    0
                } else {
                    -1
                }
            } else {
                -1
            }
        }
    }
    /**
     * Receives scan results via a [PendingIntent][android.app.PendingIntent] rather than keeping
     * a service alive. This can be more battery-efficient but delivers results less frequently.
     */
    class IntentScanStrategy: ScanStrategy {
        override fun clone(): IntentScanStrategy {
            return IntentScanStrategy()
        }
        override fun equals(other: Any?): Boolean {
            return other as? IntentScanStrategy != null
        }

        override fun hashCode(): Int {
            return javaClass.hashCode()
        }
        override fun configure(beaconManager: BeaconManager) {
            beaconManager.setEnableScheduledScanJobs(false)
            beaconManager.setIntentScanningStrategyEnabled(true)
        }

        override fun compareTo(other: ScanStrategy): Int {
            return if (other is IntentScanStrategy) {
                0
            } else {
                -1
            }
        }


    }

    /**
     * A no-op [BeaconSimulator] that returns an empty list. Used as the default value for
     * [Settings.beaconSimulator] to indicate that real Bluetooth hardware should be used.
     */
    class DisabledBeaconSimulator: BeaconSimulator {
        override fun getBeacons(): MutableList<Beacon> {
            return mutableListOf()
        }
    }
}

