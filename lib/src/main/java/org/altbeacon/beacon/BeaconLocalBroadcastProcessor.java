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
 * Converts internal intents to notifier callbacks (same-process path).
 *
 * <p><b>Maintainer notes — callback chain role:</b></p>
 *
 * <p>This singleton {@link android.content.BroadcastReceiver} is the <b>same-process</b> entry
 * point for ranging/monitoring callbacks. It is registered by
 * {@link org.altbeacon.beacon.service.ScanJob} and by {@code BeaconService} when the service
 * shares the application process. Because local broadcast intents cannot cross process
 * boundaries, this class is <b>not</b> used when the scanner runs in a separate process —
 * see {@link BeaconIntentProcessor} for that path.</p>
 *
 * <h3>Position in the callback chain</h3>
 * <pre>
 * ScanHelper  →  Callback.call()  →  [same-process]  →  IntentHandler  (direct call)
 *
 * ScanJob / BeaconService (same process)
 *   → registers this processor
 *   → onReceive()  →  IntentHandler.convertIntentsToCallbacks()
 * </pre>
 *
 * <h3>Action strings</h3>
 * <ul>
 *   <li>{@link #RANGE_NOTIFICATION} — {@value #RANGE_NOTIFICATION}</li>
 *   <li>{@link #MONITOR_NOTIFICATION} — {@value #MONITOR_NOTIFICATION}</li>
 * </ul>
 * <p>These actions are used as intent-filter identifiers when the processor is registered as a
 * local broadcast receiver. The actual dispatch goes through {@link IntentHandler}.</p>
 *
 * <h3>Reference counting</h3>
 * <p>{@link #register()} increments an internal counter; {@link #unregister()} decrements it.
 * {@link #onReceive} only dispatches when the counter is &gt; 0, preventing callbacks from
 * firing after all consumers have unregistered. Both {@code BeaconService} and {@code ScanJob}
 * call {@code register()} during setup and {@code unregister()} during teardown.</p>
 *
 * <h3>Intent Scan Strategy</h3>
 * <p>When {@link org.altbeacon.beacon.service.IntentScanStrategyCoordinator} is active, the
 * coordinator sets {@code scannerInSameProcess = true}, so this processor (or direct
 * {@link IntentHandler} calls) is used instead of {@link BeaconIntentProcessor}.</p>
 *
 * <p>Internal library class — not part of the public API. Do not reference from application code.</p>
 *
 * @see BeaconIntentProcessor
 * @see IntentHandler
 * @hide
 */
public class BeaconLocalBroadcastProcessor {
    private static final String TAG = "BeaconLocalBroadcastProcessor";
    private static BeaconLocalBroadcastProcessor mInstance = null;

    public static final String RANGE_NOTIFICATION = "org.altbeacon.beacon.range_notification";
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