package org.altbeacon.beacon

import android.app.Notification
import android.os.Build
import org.altbeacon.beacon.distance.DistanceCalculatorFactory
import org.altbeacon.beacon.distance.ModelSpecificDistanceCalculatorFactory
import org.altbeacon.beacon.logging.LogManager
import org.altbeacon.beacon.service.RssiFilter
import org.altbeacon.beacon.service.RunningAverageRssiFilter
import org.altbeacon.beacon.simulator.BeaconSimulator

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

data class Settings(
    // not part of this api
    // ---------
    // BeaconParsers
    // rangingRegions
    // monitoringRegions
    // rangingNotifiers
    // monitoringNotifiers
    // nonBeaconScanCallback

    // not carried forward
    // -------------------
    // isAndroidLScanningDisabled()

    /**
     * Sets the log level on the library to debug (true) or info (false)
     * Default is false
     */
    val debug: Boolean? = null,

    /**
     * Determines if monitored regions are persisted to app shared preferences so if the app restarts,
     * the same regions are monitored.
     * Default is true
     */
    val regionStatePersistenceEnabled: Boolean? = null,
    /**
     * Determines if two beacons with the same identifiers but with different hardware MAC addresses
     * are treated as different beacons.
     * Default is false
     */
    val hardwareEqualityEnforced: Boolean? = null,
    /**
     * Defines the foreground and background Bluetooth scan and between-scan periods.
     * @see ScanPeriods
     */
    val scanPeriods: ScanPeriods? = null,
    /**
     * How many milliseconds to wait after seeing the last beacon in a region before marking it as exited.
     */
    val regionExitPeriodMillis: Int? = null,
    /**
     * When true, beacons that have been seen before will be grouped together with other recent
     * sightings of the same beacon to smooth out RSSI and distance estimates.
     * Default is true.
     */
    val useTrackingCache: Boolean? = null,
    /**
     * When [useTrackingCache] is true, this determines the maximum age in milliseconds of a
     * cached beacon sighting before it is discarded.
     * Default is 10000 (10 seconds).
     */
    val maxTrackingAgeMillis: Int? = null,
    /**
     * When true, the library will not check the AndroidManifest for required permissions and
     * services.  Useful for non-standard app configurations.
     * Default is false.
     */
    val manifestCheckingDisabled: Boolean? = null,
    /**
     * Sets a custom [BeaconSimulator] to feed synthetic beacon sightings to the library.
     * Set to [DisabledBeaconSimulator] or null to disable simulation.
     * Default is [DisabledBeaconSimulator].
     */
    val beaconSimulator: BeaconSimulator? = null,
    /**
     * Sets the [RssiFilter] implementation class used to smooth RSSI readings.
     * Default is [RunningAverageRssiFilter].
     */
    val rssiFilterClass: Class<*>? = null,
    /**
     * URL from which to download an updated distance model JSON file.
     * When empty, the remote model update is disabled and only the built-in model is used.
     * Default is "" (disabled).
     */
    val distanceModelUpdateUrl: String? = null,
    /**
     * Factory that creates [DistanceCalculator] instances used to estimate distance from RSSI.
     * Default is [ModelSpecificDistanceCalculatorFactory].
     */
    val distanceCalculatorFactory: DistanceCalculatorFactory? = null,
    /**
     * Determines the Android scanning mechanism used by the library.
     * @see ScanStrategy
     * @see JobServiceScanStrategy
     * @see BackgroundServiceScanStrategy
     * @see ForegroundServiceScanStrategy
     * @see IntentScanStrategy
     */
    val scanStrategy: ScanStrategy? = null,
    /**
     * When true, the library will request an extended scan time from the Android scheduler,
     * which may help detect beacons that transmit infrequently.
     * Default is false.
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
     * Java-facing builder for [Settings].  All setter methods are optional; any field not set
     * will remain unchanged when the resulting [Settings] is passed to
     * [BeaconManager.adjustSettings] or will revert to its default when passed to
     * [BeaconManager.replaceSettings].
     *
     * <p>Typical Java usage:
     * <pre>{@code
     * Settings settings = new Settings.Builder()
     *     .setDebug(true)
     *     .setScanPeriods(new Settings.ScanPeriods(1100, 0, 10000, 0))
     *     .build();
     * beaconManager.adjustSettings(settings);
     * }</pre>
     *
     * <p>Kotlin callers should prefer constructing [Settings] directly with named parameters.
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

        /**
         * Sets the library log level.  Pass `true` for debug-level logging, `false` for info-level.
         * @see Settings.debug
         */
        fun setDebug(debug: Boolean): Builder {
            this._debug = debug
            return this
        }
        /**
         * Sets the foreground and background scan periods.
         * @see Settings.scanPeriods
         */
        fun setScanPeriods(scanPeriods: ScanPeriods): Builder {
            this._scanPeriods = scanPeriods
            return this
        }
        /**
         * Sets the URL from which to download an updated distance-model JSON file.
         * Pass an empty string to disable remote model updates.
         * @see Settings.distanceModelUpdateUrl
         */
        fun setDistanceModelUpdateUrl(url: String): Builder {
            this._distanceModelUpdateUrl = url
            return this
        }
        /**
         * Sets the factory used to create [DistanceCalculator] instances.
         * @see Settings.distanceCalculatorFactory
         */
        fun setDistanceCalculatorFactory(factory: DistanceCalculatorFactory): Builder {
            this._distanceCalculatorFactory = factory
            return this
        }
        /**
         * Sets a custom [BeaconSimulator] for feeding synthetic beacon sightings.
         * @see Settings.beaconSimulator
         */
        fun setBeaconSimulator(beaconSimulator: BeaconSimulator): Builder {
            this._beaconSimulator = beaconSimulator
            return this
        }
        /**
         * Sets the scan strategy that determines the Android scanning mechanism.
         * @see Settings.scanStrategy
         * @see JobServiceScanStrategy
         * @see BackgroundServiceScanStrategy
         * @see ForegroundServiceScanStrategy
         * @see IntentScanStrategy
         */
        fun setScanStrategy(scanStrategy: ScanStrategy): Builder {
            this._scanStrategy = scanStrategy
            return this
        }
        /**
         * When `true`, requests extended scan time from the Android scheduler.
         * @see Settings.longScanForcingEnabled
         */
        fun setLongScanForcingEnabled(longScanForcingEnabled: Boolean): Builder {
            this._longScanForcingEnabled = longScanForcingEnabled
            return this
        }
        /**
         * Sets the [RssiFilter] implementation class used to smooth RSSI readings.
         * @see Settings.rssiFilterClass
         */
        fun setRssiFilterClass(rssiFilterClass: Class<*>): Builder {
            this._rssiFilterClass = rssiFilterClass
            return this
        }

        /**
         * Builds a [Settings] instance from the values set on this builder.
         */
        fun build(): Settings {
            return fromBuilder(this)
        }
    }

    data class ScanPeriods (
        val foregroundScanPeriodMillis: Long = 1100,
        val foregroundBetweenScanPeriodMillis: Long  = 0,
        val backgroundScanPeriodMillis: Long  = 30000,
        val backgroundBetweenScanPeriodMillis: Long  = 300000
    )
    interface ScanStrategy: Comparable<ScanStrategy> {
        fun clone(): ScanStrategy

        /**
         * Internal use only.
         */
        fun configure(beaconManager: BeaconManager)
    }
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

    class DisabledBeaconSimulator: BeaconSimulator {
        override fun getBeacons(): MutableList<Beacon> {
            return mutableListOf()
        }
    }
}

