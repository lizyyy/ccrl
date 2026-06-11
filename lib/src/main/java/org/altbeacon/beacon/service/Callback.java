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
package org.altbeacon.beacon.service;

import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.os.Bundle;

import org.altbeacon.beacon.BeaconIntentProcessor;
import org.altbeacon.beacon.BeaconManager;
import org.altbeacon.beacon.IntentHandler;
import org.altbeacon.beacon.logging.LogManager;

import java.io.IOException;
import java.io.Serializable;

/**
 * Entry point of the internal ranging/monitoring callback chain.
 *
 * <h3>Callback chain overview (maintainer note)</h3>
 * <pre>
 *   ScanHelper.processRangeData() / MonitoringStatus.updateNewlyInsideInRegionsContaining()
 *       │
 *       ▼
 *   Callback.call(context, dataName, data)
 *       │
 *       ├─ scanner in separate process ──▶ startService(Intent) ──▶ BeaconIntentProcessor
 *       │                                                                │
 *       │                                                                ▼
 *       │                                                        IntentHandler
 *       │                                                      .convertIntentsToCallbacks()
 *       │
 *       └─ scanner in same process ──▶ IntentHandler.convertIntentsToCallbacks()  (direct)
 * </pre>
 *
 * <h3>Bundle key contract</h3>
 * The {@code dataName} parameter is used as the intent extra key and must be one of:
 * <ul>
 *   <li>{@code "rangingData"}  – value is a {@link Bundle} produced by
 *       {@link RangingData#toBundle()}, containing keys {@code "region"}
 *       ({@link org.altbeacon.beacon.Region}) and {@code "beacons"}
 *       ({@code ArrayList<Beacon>}).</li>
 *   <li>{@code "monitoringData"} – value is a {@link Bundle} produced by
 *       {@link MonitoringData#toBundle()}, containing keys {@code "region"}
 *       ({@link org.altbeacon.beacon.Region}) and {@code "inside"} ({@code boolean}).</li>
 * </ul>
 *
 * <h3>Separate-process state synchronisation</h3>
 * When the scanner runs in a different process ({@link BeaconManager#isScannerInDifferentProcess()}
 * returns {@code true}), the intent is delivered to {@link BeaconIntentProcessor} via
 * {@link Context#startService(Intent)}. The target component is hard-coded to
 * {@code org.altbeacon.beacon.BeaconIntentProcessor}.  On the receiving side,
 * {@link IntentHandler} calls {@link MonitoringStatus#updateLocalState} to keep the
 * UI-process monitoring state in sync with the scanner process.
 *
 * <p>Internal library class. Do not use directly from outside the library.
 *
 * @hide
 */
public class Callback implements Serializable {
    private static final String TAG = "Callback";

    //TODO: Remove this constructor in favor of an empty one, as the package name is no longer needed
    public Callback(String intentPackageName) {
    }

    /**
     * Dispatches a ranging or monitoring result to the appropriate callback path.
     *
     * <p>If the scanner is running in a <b>separate process</b>, an explicit-component
     * {@link Intent} is sent to {@link BeaconIntentProcessor} via
     * {@link Context#startService(Intent)}.  Otherwise, {@link IntentHandler} is invoked
     * directly in the current process, which is the common path when using
     * {@code ScanJob} / {@code IntentScanStrategy}.
     *
     * @param context   application context used to resolve the target service component
     *                  and to obtain the {@link BeaconManager} singleton
     * @param dataName  intent extra key – must be {@code "rangingData"} or
     *                  {@code "monitoringData"}
     * @param data      bundle produced by {@link RangingData#toBundle()} or
     *                  {@link MonitoringData#toBundle()}
     * @return {@code true} if the cross-process service was started successfully;
     *         always {@code false} for the same-process path (callbacks are delivered
     *         synchronously)
     */
    public boolean call(Context context, String dataName, Bundle data) {
        boolean success = false;

        Intent intent = new Intent();
        intent.setComponent(new ComponentName(context.getPackageName(), "org.altbeacon.beacon.BeaconIntentProcessor"));
        intent.putExtra(dataName, data);
        BeaconManager beaconManager = BeaconManager.getInstanceForApplication(context);
        if (beaconManager.isScannerInDifferentProcess()) {
            LogManager.d(TAG, "attempting callback via global broadcast intent: %s",intent.getComponent());
            try {
                context.startService(intent);
                success = true;
            } catch (Exception e) {
                LogManager.e(
                        TAG,
                        "Failed attempting to start service: " + intent.getComponent().flattenToString(),
                        e
                );
            }
        }
        else {
            LogManager.d(TAG, "attempting callback via direct method call");
            new IntentHandler().convertIntentsToCallbacks(context, intent);
        }
        return success;
    }

    @SuppressWarnings("unused")
    private void readObject(java.io.ObjectInputStream in)
            throws IOException, ClassNotFoundException {
        in.defaultReadObject();
    }
}
