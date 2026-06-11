package org.altbeacon.beacon;

import android.content.Context;
import android.content.Intent;

import org.altbeacon.beacon.logging.LogManager;
import org.altbeacon.beacon.service.MonitoringData;
import org.altbeacon.beacon.service.MonitoringStatus;
import org.altbeacon.beacon.service.RangingData;

import java.util.Set;

/**
 * Converts internal intents for ranging/monitoring to notifier callbacks.
 *
 * <p><b>Maintainer notes — central dispatcher:</b></p>
 *
 * <p>This is the single point where serialized intent extras are unpacked and fan-out to all
 * registered {@link MonitorNotifier}s, {@link RangeNotifier}s, and {@link RegionViewModel}
 * LiveData observers. It is called from both delivery paths:</p>
 * <ul>
 *   <li><b>Cross-process</b>: {@link BeaconIntentProcessor#onHandleIntent} → here</li>
 *   <li><b>Same-process</b>: {@link BeaconLocalBroadcastProcessor#onReceive} or
 *       {@link org.altbeacon.beacon.service.Callback#call} → here (direct)</li>
 * </ul>
 *
 * <h3>Bundle keys (top-level intent extras)</h3>
 * <table>
 *   <tr><th>Key</th><th>Type</th><th>Deserialized by</th></tr>
 *   <tr>
 *     <td>{@code "monitoringData"}</td>
 *     <td>{@link android.os.Bundle}</td>
 *     <td>{@link org.altbeacon.beacon.service.MonitoringData#fromBundle(android.os.Bundle)}</td>
 *   </tr>
 *   <tr>
 *     <td>{@code "rangingData"}</td>
 *     <td>{@link android.os.Bundle}</td>
 *     <td>{@link org.altbeacon.beacon.service.RangingData#fromBundle(android.os.Bundle)}</td>
 *   </tr>
 * </table>
 * <p>These keys are <b>string literals</b> (no named constants) — set by
 * {@link org.altbeacon.beacon.service.Callback#call(android.content.Context, String, android.os.Bundle)}
 * where the {@code dataName} parameter is one of these two strings.
 * If you rename them, update both {@code Callback.call()} and this class.</p>
 *
 * <h3>Call order — monitoring</h3>
 * <ol>
 *   <li>For each registered {@link MonitorNotifier}:
 *     <ol type="a">
 *       <li>{@code didDetermineStateForRegion(state, region)}</li>
 *       <li>{@link org.altbeacon.beacon.service.MonitoringStatus#updateLocalState} —
 *           keeps the client-process copy of {@code MonitoringStatus} in sync
 *           when the scanner runs in a separate process</li>
 *       <li>{@code didEnterRegion(region)} or {@code didExitRegion(region)}</li>
 *     </ol>
 *   </li>
 *   <li>If a {@link RegionViewModel} exists for this region →
 *       {@code regionState.postValue(state)}</li>
 * </ol>
 *
 * <h3>Call order — ranging</h3>
 * <ol>
 *   <li>For each registered {@link RangeNotifier}:
 *       {@code didRangeBeaconsInRegion(beacons, region)}</li>
 *   <li>If a {@code dataRequestNotifier} is set on {@link BeaconManager}:
 *       {@code didRangeBeaconsInRegion(beacons, region)}</li>
 *   <li>If a {@link RegionViewModel} exists for this region →
 *       {@code rangedBeacons.postValue(beacons)}</li>
 * </ol>
 *
 * <h3>Separate scanner process state sync</h3>
 * <p>When the scanner lives in a different process, its {@code MonitoringStatus} singleton is
 * updated by the scan pipeline, but the <b>client process</b> has its own {@code MonitoringStatus}
 * instance that knows nothing about those transitions. The
 * {@code MonitoringStatus.updateLocalState(region, state)} call inside the monitoring loop
 * bridges that gap — it writes the inside/outside state into the local map so that
 * {@code MonitoringStatus.stateOf(region)} returns correct results in the client process.
 * Without this call, the client would think every region is OUTSIDE until the next cold start.</p>
 *
 * <p>Internal library class — not part of the public API. Do not reference from application code.</p>
 *
 * @see BeaconIntentProcessor
 * @see BeaconLocalBroadcastProcessor
 * @hide
 */
public class IntentHandler {
    private static final String TAG = IntentHandler.class.getSimpleName();
    public void convertIntentsToCallbacks(Context context, Intent intent) {
        MonitoringData monitoringData = null;
        RangingData rangingData = null;

        if (intent != null && intent.getExtras() != null) {
            if (intent.getExtras().getBundle("monitoringData") != null) {
                monitoringData = MonitoringData.fromBundle(intent.getExtras().getBundle("monitoringData"));
            }
            if (intent.getExtras().getBundle("rangingData") != null) {
                rangingData = RangingData.fromBundle(intent.getExtras().getBundle("rangingData"));
            }
        }

        if (rangingData != null) {
            LogManager.d(TAG, "got ranging data");
            if (rangingData.getBeacons() == null) {
                LogManager.w(TAG, "Ranging data has a null beacons collection");
            }
            Set<RangeNotifier> notifiers = BeaconManager.getInstanceForApplication(context).getRangingNotifiers();
            java.util.Collection<Beacon> beacons = rangingData.getBeacons();
            if (notifiers != null) {
                for(RangeNotifier notifier : notifiers){
                    notifier.didRangeBeaconsInRegion(beacons, rangingData.getRegion());
                }
            }
            else {
                LogManager.d(TAG, "but ranging notifier is null, so we're dropping it.");
            }
            RangeNotifier dataNotifier = BeaconManager.getInstanceForApplication(context).getDataRequestNotifier();
            if (dataNotifier != null) {
                dataNotifier.didRangeBeaconsInRegion(beacons, rangingData.getRegion());
            }
            if (BeaconManager.getInstanceForApplication(context).isRegionViewModelInitialized(rangingData.getRegion())) {
                RegionViewModel regionViewModel = BeaconManager.getInstanceForApplication(context).getRegionViewModel(rangingData.getRegion());
                regionViewModel.getRangedBeacons().postValue(rangingData.getBeacons());
            }
        }

        if (monitoringData != null) {
            LogManager.d(TAG, "got monitoring data");
            Set<MonitorNotifier> notifiers = BeaconManager.getInstanceForApplication(context).getMonitoringNotifiers();
            Region region = monitoringData.getRegion();
            Integer state = monitoringData.isInside() ? MonitorNotifier.INSIDE :
                    MonitorNotifier.OUTSIDE;
            if (notifiers != null) {
                for(MonitorNotifier notifier : notifiers) {
                    LogManager.d(TAG, "Calling monitoring notifier: %s", notifier);
                    notifier.didDetermineStateForRegion(state, region);
                    // In case the beacon scanner is running in a separate process, the monitoring
                    // status in this process  will not have been updated yet as a result of this
                    // region state change.  We make a call here to keep it in sync.
                    MonitoringStatus.getInstanceForApplication(context).updateLocalState(region, state);
                    if (monitoringData.isInside()) {
                        notifier.didEnterRegion(monitoringData.getRegion());
                    } else {
                        notifier.didExitRegion(monitoringData.getRegion());
                    }
                }
            }
            if (BeaconManager.getInstanceForApplication(context).isRegionViewModelInitialized(monitoringData.getRegion())) {
                RegionViewModel regionViewModel = BeaconManager.getInstanceForApplication(context).getRegionViewModel(monitoringData.getRegion());
                regionViewModel.getRegionState().postValue(state);
            }

        }

    }
}
