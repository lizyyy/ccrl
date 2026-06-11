package org.altbeacon.beacon

import androidx.lifecycle.MutableLiveData
import androidx.lifecycle.ViewModel

/**
 * LiveData-based observer target for a single monitored/ranged [Region].
 *
 * **Maintainer notes — relationship to notifier callbacks:**
 *
 * `RegionViewModel` is an alternative to implementing [MonitorNotifier] / [RangeNotifier].
 * [IntentHandler] posts to the LiveData fields in the same pass where it invokes notifier
 * callbacks, so observers and notifiers receive the same data in the same order.
 *
 * **Fields:**
 * - [regionState] — holds `MonitorNotifier.INSIDE` (1) or `MonitorNotifier.OUTSIDE` (0),
 *   posted after each monitoring transition.
 * - [rangedBeacons] — holds the latest `Collection<Beacon>` from the most recent ranging
 *   cycle, posted once per scan cycle.
 *
 * **Lifecycle:**
 * Instances are lazily created and cached by `BeaconManager.getRegionViewModel(region)` in a
 * `HashMap<Region, RegionViewModel>`. They survive configuration changes via the ViewModel
 * store but are NOT persisted across process death. The `isRegionViewModelInitialized(region)`
 * check in [IntentHandler] avoids creating a ViewModel just to post to it when no observer
 * has ever requested one.
 *
 * **Intent Scan Strategy:**
 * When `IntentScanStrategyCoordinator` is active, the same [IntentHandler] path is used,
 * so LiveData updates work identically.
 *
 * Internal class — not part of the public API.
 * @hide
 */
class RegionViewModel: ViewModel() {
    val regionState: MutableLiveData<Int> by lazy {
        MutableLiveData<Int>()
    }
    val rangedBeacons: MutableLiveData<Collection<Beacon>> by lazy {
        MutableLiveData<Collection<Beacon>>()
    }
}