package org.altbeacon.beacon

import androidx.lifecycle.MutableLiveData
import androidx.lifecycle.ViewModel

/**
 * Terminal node of the internal callback chain, exposing ranging and monitoring
 * results as observable [MutableLiveData] properties.
 *
 * ## Callback chain position
 * ```
 * IntentHandler.convertIntentsToCallbacks()
 *     │
 *     ├──▶ RangeNotifier / MonitorNotifier  (imperative callbacks)
 *     │
 *     └──▶ RegionViewModel                  (reactive / LiveData)
 *              ├─ rangedBeacons.postValue()    ← from "rangingData" bundle
 *              └─ regionState.postValue()      ← from "monitoringData" bundle
 * ```
 *
 * [IntentHandler] only calls `postValue()` on these LiveData objects when the
 * ViewModel for the corresponding [Region] has already been initialised via
 * [BeaconManager.getRegionViewModel].  This avoids creating ViewModels that
 * nobody observes.
 *
 * ## Threading
 * Updates are delivered via [MutableLiveData.postValue], so they are safe to
 * call from the `IntentService` worker thread ([BeaconIntentProcessor]) or
 * from the scan callback thread.  Observers receive values on the main thread.
 *
 * Internal library class.  Do not use directly from outside the library.
 *
 * @see IntentHandler
 * @see BeaconManager.getRegionViewModel
 */
class RegionViewModel: ViewModel() {
    /**
     * The latest monitoring state for this region.
     *
     * Values correspond to [MonitorNotifier.INSIDE] (`1`) and
     * [MonitorNotifier.OUTSIDE] (`0`).  Updated by [IntentHandler] when a
     * `"monitoringData"` bundle is processed.
     */
    val regionState: MutableLiveData<Int> by lazy {
        MutableLiveData<Int>()
    }

    /**
     * The collection of [Beacon]s detected in this region during the most
     * recent scan cycle.
     *
     * Updated by [IntentHandler] when a `"rangingData"` bundle is processed.
     * The collection may be empty if no beacons matched the region in the
     * last cycle.
     */
    val rangedBeacons: MutableLiveData<Collection<Beacon>> by lazy {
        MutableLiveData<Collection<Beacon>>()
    }
}