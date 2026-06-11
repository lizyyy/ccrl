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

## Android Permissions for Beacon Scanning

Apps that use this library need to declare the correct permissions in
`AndroidManifest.xml` **and** request them at runtime. The exact set depends on
your `targetSdkVersion` and whether you use foreground-service scanning. Getting
this wrong is the most common reason scanning silently fails.

### Manifest permissions

Add the following to your app's `AndroidManifest.xml`. The library's own
manifest already declares `BLUETOOTH`, `BLUETOOTH_ADMIN`, `ACCESS_COARSE_LOCATION`,
and `FOREGROUND_SERVICE_LOCATION`, but your app must supply the rest:

```xml
<!-- Required for all API levels -->
<uses-permission android:name="android.permission.BLUETOOTH" />
<uses-permission android:name="android.permission.BLUETOOTH_ADMIN" />

<!-- Location — at least one is required; FINE is mandatory when using
     foreground service scanning on targetSdk 34+ (see below) -->
<uses-permission android:name="android.permission.ACCESS_FINE_LOCATION" />
<uses-permission android:name="android.permission.ACCESS_COARSE_LOCATION" />

<!-- Required for background scanning on API 29+ -->
<uses-permission android:name="android.permission.ACCESS_BACKGROUND_LOCATION" />

<!-- Required on API 31+ (Android 12+).
     Do NOT add android:usesPermissionFlags="neverForLocation" — see below -->
<uses-permission android:name="android.permission.BLUETOOTH_SCAN" />
<uses-permission android:name="android.permission.BLUETOOTH_CONNECT" />

<!-- Required for foreground service scanning -->
<uses-permission android:name="android.permission.FOREGROUND_SERVICE" />
<uses-permission android:name="android.permission.FOREGROUND_SERVICE_LOCATION" />
```

### Runtime permissions

On Android 6.0 (API 23) and above you must also request permissions at runtime
before you begin scanning:

| API level | Permissions to request at runtime |
|-----------|-----------------------------------|
| 23 – 30   | `ACCESS_FINE_LOCATION` (or `ACCESS_COARSE_LOCATION`) |
| 29 – 30   | Above, plus `ACCESS_BACKGROUND_LOCATION` for background scanning |
| 31+ (Android 12+) | `BLUETOOTH_SCAN`, `BLUETOOTH_CONNECT`, plus location permissions above |

### Android 14 (targetSdk 34): foreground service requires `ACCESS_FINE_LOCATION`

Starting with Android 14 (API 34), the OS enforces that **`ACCESS_FINE_LOCATION`
must be granted at runtime _before_ starting a foreground service of type
`location`**. Because this library's `BeaconService` is declared with
`android:foregroundServiceType="location"`, your app will crash with a
`SecurityException` if you call `BeaconManager.enableForegroundServiceScanning()`
before the user grants `ACCESS_FINE_LOCATION`.

The library checks this explicitly in
`BeaconManager.verifyLocationPermissionGrantedForForegroundService()` and throws
a clear error. The fix is straightforward — request and confirm
`ACCESS_FINE_LOCATION` is granted **before** you bind to `BeaconManager`:

```java
// Example: request permission before enabling foreground service scanning
if (ContextCompat.checkSelfPermission(this, Manifest.permission.ACCESS_FINE_LOCATION)
        == PackageManager.PERMISSION_GRANTED) {
    beaconManager.enableForegroundServiceScanning(notification, NOTIFICATION_ID);
    beaconManager.bind(this);
} else {
    requestPermissions(new String[]{Manifest.permission.ACCESS_FINE_LOCATION},
            PERMISSION_REQUEST_CODE);
}
```

> **Note:** `ACCESS_COARSE_LOCATION` alone is **not** sufficient for foreground
> service scanning on targetSdk 34+. You must request `ACCESS_FINE_LOCATION`.

### The `neverForLocation` pitfall

On Android 12+ apps must declare `BLUETOOTH_SCAN`. Some companion libraries
(e.g., certain BLE utility SDKs) add this permission to their own manifest
**with the `neverForLocation` flag**:

```xml
<!-- BAD — this will be merged into your app's manifest and silently block
     beacon detection because the OS will not deliver BLE scan results that
     contain location data -->
<uses-permission android:name="android.permission.BLUETOOTH_SCAN"
    android:usesPermissionFlags="neverForLocation" />
```

Because of Android's manifest merger, this flag can appear in your final APK
even if you never wrote it yourself. The library's `PermissionsInspector`
detects this at startup and logs an error, but scanning will already be broken.

**How to fix it:**

1. Open Android Studio → *Merged Manifest* tab and search for `BLUETOOTH_SCAN`.
2. If `neverForLocation` is present, override it in your app's manifest:

```xml
<uses-permission android:name="android.permission.BLUETOOTH_SCAN"
    tools:remove="android:usesPermissionFlags" />
```

(Remember to add `xmlns:tools="http://schemas.android.com/tools"` to your
`<manifest>` tag.)

### Verifying with tests

Run the library's existing unit-test suite to make sure your environment is set
up correctly and no regressions have been introduced:

```bash
./gradlew test
# View results: open lib/build/reports/tests/testDebugUnitTest/index.html
```

The test suite uses Robolectric and does not require a physical device. Note
that Bluetooth and OS-level permission enforcement cannot be fully tested by
Robolectric — real-device testing is still recommended for permission flows.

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
