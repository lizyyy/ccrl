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

import android.app.IntentService;
import android.content.Intent;

import org.altbeacon.beacon.logging.LogManager;
import org.altbeacon.beacon.service.MonitoringData;
import org.altbeacon.beacon.service.MonitoringStatus;
import org.altbeacon.beacon.service.RangingData;

import java.util.Set;

/**
 * Converts internal intents to notifier callbacks.
 *
 * <p><b>Maintainer notes — callback chain role:</b></p>
 *
 * <p>This {@link IntentService} is the <b>cross-process entry point</b> for ranging/monitoring
 * callbacks when the BLE scanner runs in a different process from the application
 * (see {@code BeaconService} configured with {@code android:process}).
 * It is NOT used when scanning happens in the same process — see
 * {@link BeaconLocalBroadcastProcessor} for that path.</p>
 *
 * <h3>Position in the callback chain</h3>
 * <pre>
 * ScanHelper  →  Callback.call()
 *                  ├─ [cross-process] → context.startService(intent)
 *                  │                      → BeaconIntentProcessor.onHandleIntent()
 *                  │                         → IntentHandler.convertIntentsToCallbacks()
 *                  │                            → MonitorNotifier / RangeNotifier
 *                  │                            → RegionViewModel LiveData
 *                  │                            → MonitoringStatus.updateLocalState()
 *                  │
 *                  └─ [same-process]  → IntentHandler.convertIntentsToCallbacks()  (direct)
 * </pre>
 *
 * <h3>Bundle keys carried by the intent</h3>
 * <ul>
 *   <li>{@code "monitoringData"} — {@link android.os.Bundle} deserialized by
 *       {@link org.altbeacon.beacon.service.MonitoringData#fromBundle(Bundle)}</li>
 *   <li>{@code "rangingData"} — {@link android.os.Bundle} deserialized by
 *       {@link org.altbeacon.beacon.service.RangingData#fromBundle(Bundle)}</li>
 * </ul>
 *
 * <p>Exactly one of these keys is present per intent. Both are set by
 * {@link org.altbeacon.beacon.service.Callback#call(android.content.Context, String, Bundle)}.</p>
 *
 * <h3>Intent Scan Strategy</h3>
 * <p>When {@link org.altbeacon.beacon.service.IntentScanStrategyCoordinator} is active, scanning
 * always runs in the same process, so this class is <b>not</b> involved — callbacks flow through
 * {@link IntentHandler} directly.</p>
 *
 * <p>Internal library class — not part of the public API. Do not reference from application code.</p>
 *
 * @see BeaconLocalBroadcastProcessor
 * @see IntentHandler
 * @hide
 */
public class BeaconIntentProcessor extends IntentService {
    private static final String TAG = "BeaconIntentProcessor";

    public BeaconIntentProcessor() {
        super("BeaconIntentProcessor");
    }

    @Override
    protected void onHandleIntent(Intent intent) {
        new IntentHandler().convertIntentsToCallbacks(this.getApplicationContext(), intent);
    }
}
