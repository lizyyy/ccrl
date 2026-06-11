Android Beacon Library
=======================

[![Build Status](https://circleci.com/gh/AltBeacon/android-beacon-library.png?circle-token=4e11fb0dccaa8b98bc67fdbe38b179e4a7d07c27)](https://circleci.com/gh/AltBeacon/android-beacon-library)

An Android library providing APIs to interact with beacons.  Please visit the
[project website](http://altbeacon.github.io/android-beacon-library/) for how to use this library.

**IMPORTANT:  By default, this library will only detect beacons meeting the AltBeacon specification.**

If you want this library to work with proprietary or custom beacons, see the [BeaconParser](http://altbeacon.github.io/android-beacon-library/javadoc/org/altbeacon/beacon/BeaconParser.html) class.

## What does this library do?

It allows Android devices to use beacons much like iOS devices do.  An app can request to get notifications when one
or more beacons appear or disappear.  An app can also request to get a ranging update from one or more beacons
at a frequency of approximately 1Hz.

## Documentation

The [project website](http://altbeacon.github.io/android-beacon-library/) has [full documentation](http://altbeacon.github.io/android-beacon-library/documentation.html) 

## Downloads

### Binary

You may [download binary releases here.](http://altbeacon.github.io/android-beacon-library/download.html)

### Maven

Add Maven Central to your build file's list of repositories.

```groovy
repositories {
   mavenCentral()
}
```

to use the Maven Central Repository

```groovy
dependencies {
    ...
    implementation 'org.altbeacon:android-beacon-library:${altbeacon.version}'
    ...
}
```

replacing `${altbeacon.version}` with the version you wish to use.

## Permissions & Manifest Configuration for App Developers

This library ships its own `AndroidManifest.xml` with the minimum permissions
the **library itself** needs (legacy `BLUETOOTH` / `BLUETOOTH_ADMIN`,
`FOREGROUND_SERVICE_LOCATION`, `ACCESS_COARSE_LOCATION`, and
`foregroundServiceType="location"` on `BeaconService`).
Your **host app** must declare the remaining permissions that depend on
`targetSdkVersion` and the scanning strategy you choose.

### 1. Required manifest permissions by target SDK

| Permission | When required | Notes |
|---|---|---|
| `BLUETOOTH` / `BLUETOOTH_ADMIN` | Always | Already declared by the library; merged into your app. |
| `ACCESS_FINE_LOCATION` | Always | Needed at runtime for BLE scanning on all supported Android versions. **Mandatory** for foreground-service scanning on Android 14+. |
| `ACCESS_COARSE_LOCATION` | Optional | Accepted as a fallback by the scanner on Android < 12, but `ACCESS_FINE_LOCATION` is strongly recommended. |
| `BLUETOOTH_SCAN` | `targetSdk >= 31` | Required for BLE scanning on Android 12+. **Do NOT add `android:neverForLocation="true"`** (see pitfall below). |
| `BLUETOOTH_CONNECT` | `targetSdk >= 31` | Required to read the remote device name (`Beacon.getBluetoothName()`). |
| `FOREGROUND_SERVICE_LOCATION` | `targetSdk >= 34` | Already declared by the library. Required by Android 14 to start a foreground service with `foregroundServiceType="location"`. |
| `ACCESS_BACKGROUND_LOCATION` | Only if scanning while the app is in the background **without** a foreground service | Not needed when using `enableForegroundServiceScanning(...)`. |

A typical app manifest targeting SDK 34+ looks like this:

```xml
<manifest xmlns:android="http://schemas.android.com/apk/res/android">

    <!-- Legacy Bluetooth (merged from the library, listed here for clarity) -->
    <uses-permission android:name="android.permission.BLUETOOTH" />
    <uses-permission android:name="android.permission.BLUETOOTH_ADMIN" />

    <!-- Android 12+ Bluetooth runtime permissions -->
    <uses-permission android:name="android.permission.BLUETOOTH_SCAN" />
    <!--
        IMPORTANT: Do NOT add android:usesPermissionFlags="neverForLocation"
        to BLUETOOTH_SCAN. See the pitfall section below.
    -->
    <uses-permission android:name="android.permission.BLUETOOTH_CONNECT" />

    <!-- Location — ACCESS_FINE_LOCATION is mandatory for foreground service scanning on Android 14+ -->
    <uses-permission android:name="android.permission.ACCESS_FINE_LOCATION" />
    <uses-permission android:name="android.permission.ACCESS_COARSE_LOCATION" />

    <!-- Foreground service location type (merged from the library) -->
    <uses-permission android:name="android.permission.FOREGROUND_SERVICE_LOCATION" />

    <application ...>
        ...
    </application>
</manifest>
```

### 2. The `neverForLocation` pitfall on `BLUETOOTH_SCAN`

Android 12 introduced the `BLUETOOTH_SCAN` permission with an optional
`android:usesPermissionFlags="neverForLocation"` flag. When this flag is
present, the OS asserts that your app will never derive location from
Bluetooth scan results. **Beacon ranging inherently treats BLE signals as
proximity/location data**, so the library's `PermissionsInspector` treats the
flag as a fatal misconfiguration and logs:

> *"The neverForLocation permission flag is attached to BLUETOOTH_SCAN
> permission in AndroidManifest.xml. This will block detection of bluetooth
> beacons."*

**How it sneaks in:** a third-party library you depend on may declare

```xml
<uses-permission android:name="android.permission.BLUETOOTH_SCAN"
    android:usesPermissionFlags="neverForLocation" />
```

and the Android manifest merger will carry that flag into your final APK even
if you never wrote it yourself. To diagnose:

1. Open Android Studio → **Merged Manifest** tab (bottom of the editor).
2. Search for `BLUETOOTH_SCAN` and check whether `neverForLocation` appears.
3. If it does, override it in your own manifest:

```xml
<uses-permission android:name="android.permission.BLUETOOTH_SCAN"
    tools:replace="android:usesPermissionFlags" />
```

### 3. Android 14 (API 34) foreground-service scanning

Starting with Android 14, the OS enforces that **`ACCESS_FINE_LOCATION` must
be granted at runtime** before any app can start a foreground service whose
type includes `location`. The library checks this explicitly in
`BeaconManager.verifyLocationPermissionGrantedForForegroundService()` and
throws a `SecurityException` if the permission has not been granted when both
the device SDK and your app's `targetSdkVersion` are 34 or higher.

The call chain is:

```
enableForegroundServiceScanning(notification, id)
  → bind() → startForegroundService()
    → verifyLocationPermissionGrantedForForegroundService()   // throws if not granted
    → BeaconService.startForegroundIfConfigured()
      → startForeground(id, notification,
            ServiceInfo.FOREGROUND_SERVICE_TYPE_LOCATION)
```

If you see this crash:

```
java.lang.SecurityException: Foreground service may not be enabled until
after user grants Manifest.permission.ACCESS_FINE_LOCATION when target
SdkVersion is set to SDK 34 or above.
```

it means you called `enableForegroundServiceScanning(...)` **before** the user
granted `ACCESS_FINE_LOCATION`. Fix the order — request the permission first.

### 4. Runtime permission request order

Request runtime permissions **before** calling
`enableForegroundServiceScanning(...)` or binding to `BeaconManager`. The
recommended order on Android 12+ (API 31+) is:

```java
// Step 1 — Request location first (needed for BLE scan results)
requestPermissions(new String[]{
    Manifest.permission.ACCESS_FINE_LOCATION,
    Manifest.permission.ACCESS_COARSE_LOCATION
}, LOCATION_REQUEST_CODE);

// Step 2 — In the permission callback, request Bluetooth permissions
//          (Android 12+ only)
@Override
public void onRequestPermissionsResult(int requestCode, ...) {
    if (requestCode == LOCATION_REQUEST_CODE && allGranted(grantResults)) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            requestPermissions(new String[]{
                Manifest.permission.BLUETOOTH_SCAN,
                Manifest.permission.BLUETOOTH_CONNECT
            }, BLUETOOTH_REQUEST_CODE);
        } else {
            startBeaconScanning();
        }
    }
    if (requestCode == BLUETOOTH_REQUEST_CODE && allGranted(grantResults)) {
        startBeaconScanning();
    }
}

// Step 3 — Now it is safe to enable the foreground service
private void startBeaconScanning() {
    Notification notification = buildForegroundNotification();
    BeaconManager.getInstanceForApplication(this)
        .enableForegroundServiceScanning(notification, NOTIFICATION_ID);
    // ... bind, start ranging / monitoring
}
```

> **Note:** On Android 13+ you also need `POST_NOTIFICATIONS` for the
> foreground-service notification to appear. Request it alongside or before
> the permissions above.

### 5. Quick checklist

Before filing a "scanning doesn't work" issue, verify:

- [ ] `ACCESS_FINE_LOCATION` is declared **and** granted at runtime.
- [ ] `BLUETOOTH_SCAN` is declared **without** `neverForLocation` (check the
      merged manifest).
- [ ] `FOREGROUND_SERVICE_LOCATION` is present (merged from the library).
- [ ] On Android 14+: `ACCESS_FINE_LOCATION` is granted **before**
      `enableForegroundServiceScanning(...)`.
- [ ] The notification passed to `enableForegroundServiceScanning(...)` is
      non-null and includes a valid icon.
- [ ] `POST_NOTIFICATIONS` is granted on Android 13+ so the notification is
      actually shown.

### 6. Verifying with `./gradlew test`

The library's unit tests exercise the permission-inspection logic and the
foreground-service verification path:

```bash
./gradlew test
# View results:
open lib/build/reports/tests/testDebugUnitTest/index.html
```

These tests confirm that `PermissionsInspector` correctly identifies missing
or misconfigured permissions. They do **not** replace on-device testing of the
runtime permission flow — always verify the full grant/deny UX on a real
device or emulator running your target API level.

## How to build this Library

This project uses an AndroidStudio/gradle build system and is known working with Android Studio Flamingo | 2022.2.1 Patch 1 and Gradle 8.0

Key Gradle build targets:

    ./gradlew test # run unit tests. To see results: `open lib/build/reports/tests/testDebugUnitTest/index.html`
    ./gradlew build # development build
    ./gradlew release # release build

## License

    Licensed under the Apache License, Version 2.0 (the "License");
    you may not use this file except in compliance with the License.
    You may obtain a copy of the License at

        http://www.apache.org/licenses/LICENSE-2.0

    Unless required by applicable law or agreed to in writing, software
    distributed under the License is distributed on an "AS IS" BASIS,
    WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
    See the License for the specific language governing permissions and
    limitations under the License.

This software is available under the Apache License 2.0, allowing you to use the library in your applications.

If you want to help with the open source project, contact david@radiusnetworks.com

## Publishing to Maven

The following instructions are for project administrators.

1. Prerequisites: https://github.com/vanniktech/gradle-maven-publish-plugin

2. Configure your  ~/.gradle/gradle.properties with:

        mavenCentralUsername=<actually the token generated on central.sonatype.com>
        mavenCentralPassword=<the password to go with the above token>
        signing.keyId=<my GPG signing key id>
        signing.password=<passphrase associated with the GPG signing key>
        signing.secretKeyRingFile=<file path on the local machine to the signing key file XXXX.gpg>

3. Run the build and upload

        git tag <version>
        git push --tags 
        ./gradlew publishToMavenCentral

4. Verify you see this line, the only real indication artifact upload happened:

        Skipping deployment validation!
        
5. Go to this URL  https://central.sonatype.com/publishing/deployments, verify you see the new release, and hit the Publish button.  Keep refeshing until it is published, or check at  https://repo1.maven.org/maven2/org/altbeacon/android-beacon-library/ to see that the new release shows up.

Note:  you must have Java 17 to build the project.  If that is not the version on the path, and you have Android Studio installed, you may be able to add it to the path with:

`export PATH=/Applications/Android\ Studio.app/Contents/jbr/Contents/Home/bin:$PATH`
