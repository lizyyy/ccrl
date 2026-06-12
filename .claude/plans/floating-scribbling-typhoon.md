# Fix FileSource URI Construction Logic

## Context

`FileSource.initSource()` (line 127) builds a URI via:
```java
fileUri = URI.create(tableInfo.getFilePath() + SP + tableInfo.getFileName());
```
where `SP = File.separator`. This breaks in several scenarios:

| Scenario | Input | Result | Bug |
|---|---|---|---|
| `file://` URI | `file:///data` + `test.csv` | scheme=`"file"` → `UnsupportedOperationException` | Scheme not recognized |
| Trailing slash | `/data/` + `test.csv` | `/data//test.csv` — double slash in path | Sloppy path |
| HDFS trailing slash | `hdfs://nn:8020/data/` + `test.csv` | `hdfs://nn:8020/data//test.csv` | Sloppy path |
| Windows | `C:\data` + `test.csv` | `C:\data\test.csv` → `URI.create()` throws | Backslash invalid in URIs |

## Changes

### 1. `FileSourceConstant.java` — add `"file"` scheme constant

```java
public static final String FILE_FILE = "file";
```

### 2. `FileSource.java` — extract `buildFileUri()`, fix dispatch, fix separators

**a)** Add a `static` package-private helper:
```java
static URI buildFileUri(String filePath, String fileName) {
    String path = filePath.replaceAll("[/\\\\]+$", "");
    String name = fileName.replaceAll("^[/\\\\]+", "");
    return URI.create(path + "/" + name);
}
```
- Strips trailing `/`/`\` from filePath and leading `/`/`\` from fileName
- Always uses `/` (URI standard), not `File.separator`

**b)** Update `initSource()` line 127:
```java
fileUri = buildFileUri(tableInfo.getFilePath(), tableInfo.getFileName());
```

**c)** Add `"file"` scheme to `getInputStream()` switch:
```java
case FileSourceConstant.FILE_LOCAL:
case FileSourceConstant.FILE_FILE:
    return fromLocalFile(fileUri);
```

**d)** Fix `fromHdfsFile()` line 174 — replace `SP` with `/`:
```java
conf.addResource(new Path(confHome + "/hdfs-site.xml"));
```

**e)** Remove unused `SP` constant.

### 3. `FileSourceTest.java` — add tests for `buildFileUri()`

~10 test cases covering:
- Normal absolute path (`/home/user/data` + `test.csv`)
- Trailing slash on filePath (`/data/` + `test.csv`)
- Leading slash on fileName (`/data` + `/test.csv`)
- Both trailing + leading slash
- Relative path `.` (default) and `./`
- `file://` scheme with and without trailing slash
- `hdfs://` scheme with and without trailing slash
- Windows-style backslash path

## Files to Modify

| File | Action |
|---|---|
| `file/file-source/src/main/java/.../FileSourceConstant.java` | Add `FILE_FILE` constant |
| `file/file-source/src/main/java/.../FileSource.java` | Extract `buildFileUri()`, fix `getInputStream()`, fix `fromHdfsFile()`, remove `SP` |
| `file/file-source/src/test/java/.../FileSourceTest.java` | Add ~10 unit tests |

## Verification

```bash
cd file/file-source && mvn test -pl . -Dtest=FileSourceTest
```
