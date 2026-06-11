package org.altbeacon.beacon;

import android.content.Context;
import android.content.Intent;

import org.altbeacon.beacon.logging.LogManager;
import org.altbeacon.beacon.service.MonitoringData;
import org.altbeacon.beacon.service.MonitoringStatus;
import org.altbeacon.beacon.service.RangingData;

import java.util.Set;

/**
 * Core dispatcher that deserialises internal ranging/monitoring intents and fans
 * them out to registered notifiers and {@link RegionViewModel} LiveData.
 *
 * <h3>Callback chain position</h3>
 * This class sits at the <b>centre</b> of the internal callback chain.  It is
 * invoked from three call sites:
 * <ol>
 *   <li>{@link org.altbeacon.beacon.service.Callback#call} – direct call when
 *       the scanner runs in the <b>same process</b>.</li>
 *   <li>{@link BeaconIntentProcessor#onHandleIntent} – when the scanner runs in
 *       a <b>separate process</b> (the intent is delivered cross-process via
 *       {@code Context.startService()}).</li>
 *   <li>{@link BeaconLocalBroadcastProcessor#onReceive} – when using
 *       {@code ScanJob} in the same process (intent delivered via local broadcast).</li>
 * </ol>
 *
 * <h3>Intent extras / bundle key contract</h3>
 * The incoming {@link Intent} carries <b>at most one</b> of the following top-level
 * extra keys per invocation:
 * <table border="1" cellpadding="4">
 *   <tr><th>Extra key</th><th>Value type</th><th>Inner bundle keys</th></tr>
 *   <tr>
 *     <td>{@code "rangingData"}</td>
 *     <td>{@link android.os.Bundle} from {@link org.altbeacon.beacon.service.RangingData#toBundle()}</td>
 *     <td>{@code "region"} ({@link Region}), {@code "beacons"} ({@code ArrayList<Beacon>})</td>
 *   </tr>
 *   <tr>
 *     <td>{@code "monitoringData"}</td>
 *     <td>{@link android.os.Bundle} from {@link org.altbeacon.beacon.service.MonitoringData#toBundle()}</td>
 *     <td>{@code "region"} ({@link Region}), {@code "inside"} ({@code boolean})</td>
 *   </tr>
 * </table>
 *
 * <h3>Callback dispatch order</h3>
 * <b>Ranging path ({@code "rangingData"}):</b>
 * <ol>
 *   <li>All {@link RangeNotifier}s registered via
 *       {@link BeaconManager#addRangeNotifier} –
 *       {@link RangeNotifier#didRangeBeaconsInRegion} is called.</li>
 *   <li>The single data-request notifier (if set) –
 *       {@link BeaconManager#getDataRequestNotifier()}.</li>
 *   <li>{@link RegionViewModel#getRangedBeacons()} {@code .postValue()} –
 *       only if the ViewModel for this region has been initialised.</li>
 * </ol>
 *
 * <b>Monitoring path ({@code "monitoringData"}):</b>
 * <ol>
 *   <li>For <em>each</em> {@link MonitorNotifier} registered via
 *       {@link BeaconManager#addMonitorNotifier}:
 *       <ol type="a">
 *         <li>{@link MonitorNotifier#didDetermineStateForRegion} (always).</li>
 *         <li>{@link MonitoringStatus#updateLocalState} – syncs the UI-process
 *             monitoring state with the scanner process (critical for the
 *             separate-process case; harmless in the same-process case).</li>
 *         <li>{@link MonitorNotifier#didEnterRegion} <em>or</em>
 *             {@link MonitorNotifier#didExitRegion} depending on state.</li>
 *       </ol>
 *   </li>
 *   <li>{@link RegionViewModel#getRegionState()} {@code .postValue()} –
 *       only if the ViewModel for this region has been initialised.</li>
 * </ol>
 *
 * <h3>Separate-process state synchronisation</h3>
 * When the beacon scanner runs in a different process, the
 * {@link MonitoringStatus} singleton in the UI process will not have been
 * updated by the scanner.  The explicit {@code updateLocalState()} call in
 * the monitoring path above ensures the UI-process copy stays consistent.
 * Without this, observers querying {@code MonitoringStatus} directly (rather
 * than through notifiers) would see stale region states.
 *
 * <p>Internal library class.  Do not use directly from outside the library.
 *
 * @hide
 */

public class IntentHandler {
    private static final String TAG = IntentHandler.class.getSimpleName();

    /**
     * Deserialises the ranging/monitoring bundle from {@code intent} extras
     * and dispatches to all registered notifiers and ViewModels.
     *
     * <p>See the class-level Javadoc for the full bundle key contract and
     * callback dispatch order.
     *
     * @param context used to obtain the {@link BeaconManager} singleton and
     *                the {@link MonitoringStatus} for cross-process sync
     * @param intent  the internal intent carrying either a {@code "rangingData"}
     *                or {@code "monitoringData"} bundle extra
     */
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
