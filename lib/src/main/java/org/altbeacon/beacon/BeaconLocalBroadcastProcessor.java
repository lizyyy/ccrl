/**
 * Radius Networks, Inc.
 * http://www.radiusnetworks.com
 *
 * @author David G. Young
 *
 * Licensed to the Apache Software Foundation (ASF) under one
 * or more contributor license agreements.  See the NOTICE file
 * distributed with this work for additional information
 * regarding copyright ownership.  The ASF licenses this file
 * to you under the Apache License, Version 2.0 (the
 * "License"); you may not use this file except in compliance
 * with the License.  You may obtain a copy of the License at
 *
 *   http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing,
 * software distributed under the License is distributed on an
 * "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
 * KIND, either express or implied.  See the License for the
 * specific language governing permissions and limitations
 * under the License.
 */
package org.altbeacon.beacon;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import androidx.annotation.NonNull;

import org.altbeacon.beacon.logging.LogManager;

/**
 * Same-process leg of the internal callback chain, used with {@code ScanJob}
 * and {@code IntentScanStrategy}.
 *
 * <h3>Callback chain position</h3>
 * <pre>
 *   ScanJobScheduler / IntentScanStrategyCoordinator
 *       │  (local broadcast or direct call)
 *       ▼
 *   BeaconLocalBroadcastProcessor.onReceive()
 *       │
 *       ▼
 *   IntentHandler.convertIntentsToCallbacks()
 *       │
 *       ├──▶ RangeNotifier / MonitorNotifier callbacks
 *       └──▶ RegionViewModel LiveData postValue()
 * </pre>
 *
 * <h3>When this class is used</h3>
 * When the scanner runs in the <b>same process</b> as the app and scanning is
 * performed through {@code ScanJob} (Android O+ default) or
 * {@code IntentScanStrategy}.  Unlike {@link BeaconIntentProcessor}, local
 * broadcasts work under Android O+ background restrictions.
 *
 * <p>This class is <b>not</b> used when the scanner runs in a separate process,
 * because {@code LocalBroadcastManager} cannot deliver across process boundaries.
 * See {@link BeaconIntentProcessor} for the separate-process path.
 *
 * <h3>Notification action constants</h3>
 * <ul>
 *   <li>{@link #RANGE_NOTIFICATION} ({@value #RANGE_NOTIFICATION}) – broadcast action
 *       carrying a {@code "rangingData"} bundle extra.</li>
 *   <li>{@link #MONITOR_NOTIFICATION} ({@value #MONITOR_NOTIFICATION}) – broadcast action
 *       carrying a {@code "monitoringData"} bundle extra.</li>
 * </ul>
 *
 * <h3>Reference counting</h3>
 * {@link #register()} / {@link #unregister()} maintain a {@code registerCallCount}.
 * {@link #onReceive} only forwards to {@link IntentHandler} when
 * {@code registerCallCount > 0}, preventing callbacks from being delivered after
 * all consumers have unregistered.
 *
 * <p>Internal library class.  Do not use directly from outside the library.
 *
 * @see IntentHandler
 * @see BeaconIntentProcessor
 * @hide
 */
public class BeaconLocalBroadcastProcessor {
    private static final String TAG = "BeaconLocalBroadcastProcessor";
    private static BeaconLocalBroadcastProcessor mInstance = null;

    /**
     * Broadcast action for ranging results.
     * Intent extras: {@code "rangingData"} → {@link android.os.Bundle} from
     * {@link org.altbeacon.beacon.service.RangingData#toBundle()} (keys:
     * {@code "region"}, {@code "beacons"}).
     */
    public static final String RANGE_NOTIFICATION = "org.altbeacon.beacon.range_notification";

    /**
     * Broadcast action for monitoring results.
     * Intent extras: {@code "monitoringData"} → {@link android.os.Bundle} from
     * {@link org.altbeacon.beacon.service.MonitoringData#toBundle()} (keys:
     * {@code "region"}, {@code "inside"}).
     */
    public static final String MONITOR_NOTIFICATION = "org.altbeacon.beacon.monitor_notification";

    public static synchronized BeaconLocalBroadcastProcessor getInstance(Context context) {
        if (mInstance == null) {
            mInstance = new BeaconLocalBroadcastProcessor(context);
        }
        return mInstance;
    }

    @NonNull
    private Context mContext;
    private BeaconLocalBroadcastProcessor() {

    }
    private BeaconLocalBroadcastProcessor(Context context) {
        mContext = context;

    }

    int registerCallCount = 0;
    public void register() {
        registerCallCount += 1;
        LogManager.d(TAG, "Register calls: global="+registerCallCount);
        unregister();
    }

    public void unregister() {
        registerCallCount -= 1;
    }


    public void onReceive(Context context, Intent intent) {
        if (registerCallCount > 0) {
            new IntentHandler().convertIntentsToCallbacks(context, intent);
        }
    }
}