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

## How to build this Library

**Requires Java 17.** The library sets `sourceCompatibility`, `targetCompatibility`, and Kotlin
`jvmTarget` to 17. If your default JDK is not 17, point `JAVA_HOME` at a 17 installation or add
Android Studio's bundled JBR to the front of your `PATH`:

    export PATH=/Applications/Android\ Studio.app/Contents/jbr/Contents/Home/bin:$PATH

This project uses an Android Studio / Gradle build system (Gradle 8.13, AGP 8.2.2).

Key Gradle build targets:

    ./gradlew test     # run unit tests (results: lib/build/reports/tests/testDebugUnitTest/index.html)
    ./gradlew build    # development build
    ./gradlew release  # release build
    ./gradlew dokkaHtml # generate API docs (see "API Documentation" below)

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

## Publishing to Maven Central

The following instructions are for project maintainers.

### Prerequisites

| Requirement | Detail |
|---|---|
| **Java 17** | `sourceCompatibility`, `targetCompatibility`, and Kotlin `jvmTarget` are all set to 17. Verify with `java -version`. If needed: `export PATH=/Applications/Android\ Studio.app/Contents/jbr/Contents/Home/bin:$PATH` |
| **GPG key** | A GPG signing key published to a key server (e.g. `keys.openpgp.org`) |
| **Sonatype token** | Token-based credentials generated at https://central.sonatype.com |
| **vanniktech plugin** | Already declared in `lib/build.gradle` (`com.vanniktech.maven.publish` 0.35.0). See https://github.com/vanniktech/gradle-maven-publish-plugin for reference |

### How version numbers are determined

The build derives its version at configuration time via `git describe --tags` (see
`build.gradle`). This means:

- The version equals the most recent annotated or lightweight git tag reachable from HEAD
  (e.g. `2.21.2`). If the current commit is *after* a tag, git appends a suffix like
  `2.21.2-3-g4a1b2c3`.
- If no tags exist or git is unavailable, the version falls back to `"adhoc"`.
- Passing **`-Psnapshot`** on the command line appends `-SNAPSHOT` to whatever version string
  git returns (e.g. `2.21.2-SNAPSHOT`).

Always confirm the resolved version before publishing:

    ./gradlew properties | grep '^version:'

### Credentials setup

Add the following to **`~/.gradle/gradle.properties`** (never commit real values):

    mavenCentralUsername=<token-username from central.sonatype.com>
    mavenCentralPassword=<token-password from central.sonatype.com>
    signing.keyId=<last 8 hex chars of your GPG key ID>
    signing.password=<passphrase for the GPG key>
    signing.secretKeyRingFile=<absolute path to your exported .gpg keyring file>

### Pre-release local verification

Run these checks **before** tagging or uploading:

    # 1. Confirm Java 17 is active
    java -version

    # 2. Run unit tests
    ./gradlew testRelease

    # 3. Run lint
    ./gradlew lint

    # 4. Verify the version that will be published
    ./gradlew properties | grep '^version:'

    # 5. Dry-run: build the artifacts locally without uploading
    ./gradlew publishToMavenLocal
    # Inspect the output under ~/.m2/repository/org/altbeacon/android-beacon-library/

### Release workflow

    # 1. Tag the release commit
    git tag <version>          # e.g. git tag 2.22.0
    git push --tags

    # 2. Build, sign, and upload to Maven Central
    ./gradlew publishToMavenCentral

    # 3. Look for this log line to confirm the upload completed:
    #    "Skipping deployment validation!"

    # 4. Go to https://central.sonatype.com/publishing/deployments
    #    Verify the staging deployment, then hit Publish.
    #    Monitor at https://repo1.maven.org/maven2/org/altbeacon/android-beacon-library/

### Publishing a SNAPSHOT

To publish a snapshot build (e.g. for pre-release testing):

    ./gradlew publishToMavenCentral -Psnapshot

This appends `-SNAPSHOT` to the git-derived version (e.g. `2.22.0-SNAPSHOT`).

## API Documentation (Dokka)

HTML API docs are generated by [Dokka](https://github.com/Kotlin/dokka) with the
**kotlin-as-java** plugin, so Kotlin sources appear as their Java-equivalent signatures
in the output. Both are declared in `lib/build.gradle`:

```groovy
id("org.jetbrains.dokka") version "1.5.0"                     // plugin
dokkaHtmlPlugin("org.jetbrains.dokka:kotlin-as-java-plugin:1.5.0") // dependency
```

### Generating docs locally

    ./gradlew dokkaHtml

Output is written to:

    lib/build/dokka/html/

Open `lib/build/dokka/html/index.html` in a browser to review.
