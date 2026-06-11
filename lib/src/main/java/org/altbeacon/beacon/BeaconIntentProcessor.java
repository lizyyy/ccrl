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
 * Separate-process leg of the internal callback chain.
 *
 * <h3>Callback chain position</h3>
 * <pre>
 *   Callback.call()                        (scanner process)
 *       │  Context.startService(intent)
 *       ▼
 *   BeaconIntentProcessor.onHandleIntent() (UI / app process)
 *       │
 *       ▼
 *   IntentHandler.convertIntentsToCallbacks()
 *       │
 *       ├──▶ RangeNotifier / MonitorNotifier callbacks
 *       └──▶ RegionViewModel LiveData postValue()
 * </pre>
 *
 * <h3>When this class is used</h3>
 * Only when {@link BeaconManager#isScannerInDifferentProcess()} returns {@code true}
 * (i.e. the app has configured {@code BeaconService} to run in its own process via
 * the manifest {@code android:process} attribute).  In the same-process case,
 * {@link org.altbeacon.beacon.service.Callback} calls {@link IntentHandler} directly.
 *
 * <p>This class is <b>not</b> used with {@code ScanJob}; see
 * {@link BeaconLocalBroadcastProcessor} for that path.  {@code IntentService} cannot
 * reliably be started from the background on Android O+, which is why {@code ScanJob}
 * uses local broadcasts instead.
 *
 * <h3>Intent extras</h3>
 * The received {@link Intent} carries exactly one of:
 * <ul>
 *   <li>{@code "rangingData"} – a {@link android.os.Bundle} produced by
 *       {@link RangingData#toBundle()} (keys: {@code "region"}, {@code "beacons"}).</li>
 *   <li>{@code "monitoringData"} – a {@link android.os.Bundle} produced by
 *       {@link MonitoringData#toBundle()} (keys: {@code "region"}, {@code "inside"}).</li>
 * </ul>
 *
 * <h3>State synchronisation</h3>
 * Because this service runs in the UI process while the scanner runs in a
 * separate process, {@link IntentHandler} calls
 * {@link MonitoringStatus#updateLocalState} to keep the UI-process monitoring
 * state consistent with what the scanner has observed.
 *
 * <p>Internal library class.  Do not use directly from outside the library.
 *
 * @see IntentHandler
 * @see BeaconLocalBroadcastProcessor
 * @see org.altbeacon.beacon.service.Callback
 * @hide
 */
public class BeaconIntentProcessor extends IntentService {
    private static final String TAG = "BeaconIntentProcessor";

    public BeaconIntentProcessor() {
        super("BeaconIntentProcessor");
    }

    /**
     * Delegates the incoming intent to {@link IntentHandler#convertIntentsToCallbacks}.
     *
     * <p>Called on a worker thread by the {@code IntentService} infrastructure.
     * The intent is the same one constructed by
     * {@link org.altbeacon.beacon.service.Callback#call} in the scanner process.
     */
    @Override
    protected void onHandleIntent(Intent intent) {
        new IntentHandler().convertIntentsToCallbacks(this.getApplicationContext(), intent);
    }
}
