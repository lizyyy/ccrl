# Storage::Log 的两个实现：SimpleFileLog 与 SegmentedLog 对比说明

> **写给维护者**：本文梳理 LogCabin 中 `Storage::SimpleFileLog` 和 `Storage::SegmentedLog`
> 在文件布局、同步（sync）、元数据（metadata）和截断（truncation）四方面的差异，
> 并指出各自的适用场景和相关测试文件。最后给出本地验证命令。
>
> ⚠️ 本仓库（ccrl baseline）目前 **未包含 `Storage/` 目录**；以下源码引用基于
> 上游 [logcabin/logcabin](https://github.com/logcabin/logcabin) `master` 分支。
> 如需在本地阅读源码，可执行 `git clone --depth 1 https://github.com/logcabin/logcabin.git`。

---

## 1. 共享抽象接口 — `Storage/Log.h`

`Log` 是纯虚基类（`Storage/Log.h:40`），定义了 Raft 日志的持久化契约：

| 方法 | 用途 |
|------|------|
| `append(entries)` → `(firstIndex, lastIndex)` | 追加条目；**不保证立即落盘** |
| `getEntry(index)` → `const Entry&` | 按索引查找 |
| `getLogStartIndex()` / `getLastLogIndex()` | 当前日志范围 |
| `getSizeBytes()` | 日志总字节数 |
| `truncatePrefix(firstIndex)` | 截去前缀（快照后清理） |
| `truncateSuffix(lastIndex)` | 截去后缀（冲突解决） |
| `takeSync()` → `unique_ptr<Sync>` | 取出异步刷盘句柄 |
| `syncComplete(sync)` | 归还 Sync 对象 |
| `updateMetadata()` | 落盘 Raft 元数据（`currentTerm`、`votedFor`） |
| `updateServerStats(stats)` | 汇报诊断统计（可选实现） |

**Sync 的两阶段模型**（`Log.h:51-72`）：
- `Sync::wait()` —— 等待条目持久化，可与 Log 的其他操作并发。
- Follower/Candidate 在 `append()` 后**立即** `takeSync()` → `wait()` → `syncComplete()`。
- Leader 将 `takeSync()` 交给后台 `leaderDiskThread`，实现 **流水线化写入**
  （参见 `Server/RaftConsensus.cc:2026-2051`）。

**元数据** 使用 `Protocol::RaftLogMetadata::Metadata`（`Protocol/RaftLogMetadata.proto`）：

```protobuf
message Metadata {
    required uint64 current_term = 1;
    required uint64 voted_for = 2;
}
```

---

## 2. LogFactory — 工厂选择逻辑

`Storage/LogFactory.cc:29-54` 根据配置 `storageModule` 分发：

| `storageModule` 值 | 构造的类 | 说明 |
|--------------------|---------|------|
| `"Memory"` | `MemoryLog` | 纯内存，仅测试 |
| `"SimpleFile"` | `SimpleFileLog` | **每条一个文件**，未测试，不在公开 API |
| `"Segmented"` / `"Segmented-Binary"` | `SegmentedLog(BINARY)` | **默认**，生产级 |
| `"Segmented-Text"` | `SegmentedLog(TEXT)` | 人类可读格式，仅开发调试 |

`Layout`（`Storage/Layout.h:44-122`）负责文件系统目录结构：

```
storagePath/                        ← topDir
  server<id>/                       ← serverDir
    log/                            ← logDir（传给 Log 实现的 parentDir）
    snapshot/                       ← snapshotDir
    lock                            ← 排他锁文件
```

> **关键引用**：`LogFactory.h:48-50`、`LogFactory.cc:32-54`、`LogFactoryTest.cc:49-108`。

---

## 3. 文件布局差异

### 3.1 SimpleFileLog

```
log/SimpleFile/
  metadata1                         ← 奇数版本
  metadata2                         ← 偶数版本
  0000000000000001                  ← entry index=1（十六进制）
  0000000000000002                  ← entry index=2
  ...
  SimpleFile-unknown/               ← 异常条目收容目录
    <timestamp>-<entryId>
```

- **一个 entry 一个文件**，文件名为 16 位十六进制 entry index（`SimpleFileLog.cc:231`）。
- 每个文件内容 = `SHA-1 checksum` + `protobuf 序列化数据`（`SimpleFileLog.cc:78-111`）。
- 内部维护一个 `MemoryLog memoryLog`（`SimpleFileLog.h:71`）作为内存缓存，
  所有 `getEntry()`、`getLogStartIndex()`、`getLastLogIndex()`、`getSizeBytes()`
  全部委托给 `memoryLog`（`SimpleFileLog.cc:281-302`）。
- 启动时扫描目录，发现不在 `[entries_start, entries_end]` 范围内的文件移入
  `SimpleFile-unknown/` 并加时间戳前缀（`SimpleFileLog.cc:180-203`）。

### 3.2 SegmentedLog

```
log/Segmented-Binary/               ← 或 Segmented-Text/
  metadata1                         ← 奇数版本
  metadata2                         ← 偶数版本
  00000000000000000001-00000000000000000042   ← 闭段（closed segment）
  00000000000000000043-00000000000000000099   ← 闭段
  open-3                            ← 开段（open segment，接受新写入）
```

- **段式存储**：多个 entry 顺序写入同一个 *segment* 文件，典型大小 8 MB
  （`SegmentedLog.h:56`、配置 `storageSegmentBytes` 默认 `8388608`）。
- **闭段命名**：`%020lu-%020lu`（startIndex-endIndex，`SegmentedLog.cc:56`）。
- **开段命名**：`open-%lu`（递增计数器，`SegmentedLog.cc:49`）。
- **段文件格式**（`SegmentedLog.h:86-88`）：

  ```
  [1 byte: version=1]
  [record]*
  ```

  每条 record：

  ```
  [checksum (null-terminated, ≤MAX_LENGTH bytes)]
  [dataLen (8 bytes, big-endian)]
  [data   (protobuf binary/text, dataLen bytes)]
  ```

  checksum 覆盖 `dataLen + data`。

- **预分配**：后台线程 `segmentPreparer`（`SegmentedLog.h:650`）通过
  `PreparedSegments` 生产者/消费者队列预创建 open segment 文件，
  使用 `fallocate` 预分配 `MAX_SEGMENT_SIZE` 空间并写入 1 字节段头
  （`SegmentedLog.cc:1320-1349`）。
- 所有 segment 在内存中以 `std::map<uint64_t, Segment> segmentsByStartIndex` 索引，
  `getEntry()` 通过 `upper_bound` 定位（`SegmentedLog.cc:574-589`）。

---

## 4. 同步（Sync/Flush）行为差异

### 4.1 SimpleFileLog::Sync

```cpp
// SimpleFileLog.h:38-47
class Sync : public Log::Sync {
    std::vector<std::pair<int, bool>> fds;  // (fd, shouldClose)
};
```

- `append()` 对每个 entry：
  1. 写文件（`protoToFile`，`O_CREAT|O_WRONLY|O_TRUNC`）
  2. 将文件 fd 加入 `currentSync->fds`
  3. 写 metadata 文件，更新 metadata 版本号（`SimpleFileLog.cc:225-239`）
- `Sync::wait()` 遍历 `fds`，逐个调用 **`fsync()`**（全量同步，包括数据+元数据），
  然后按需 `close()`（`SimpleFileLog.cc:121-132`）。
- `updateMetadata()` 在 **调用者线程内** 同步执行 `fsync` + `fsync(dir)`
  （`SimpleFileLog.cc:304-311`）—— 这意味着每次 `updateMetadata()` 都是一次
  **阻塞式双 fsync**。
- **无合并优化**：多次 `append()` 产生的多个 `fsync` 会逐一执行。

### 4.2 SegmentedLog::Sync

```cpp
// SegmentedLog.h:263-316
class Sync : public Log::Sync {
    struct Op {
        enum OpCode { WRITE, TRUNCATE, RENAME, FDATASYNC, FSYNC,
                      CLOSE, UNLINKAT, NOOP };
        // ...
    };
    std::deque<Op> ops;
};
```

- `append()` 将所有文件系统操作 **排队** 到 `currentSync->ops`（`SegmentedLog.cc:490-571`）：
  - `WRITE`（序列化后的 record 数据）
  - 段满时：`TRUNCATE` → `FSYNC` → `CLOSE` → `RENAME` → `FSYNC`
  - 最后追加 `FDATASYNC`（`SegmentedLog.cc:568`）
- `Sync::wait()` 顺序执行队列中的所有操作（`SegmentedLog.cc:214-302`）。
- **关键优化** — `Sync::optimize()`（`SegmentedLog.cc:193-212`，对应
  [issue #165](https://github.com/logcabin/logcabin/issues/165)）：
  检测到 `FDATASYNC → WRITE → FDATASYNC`（同一 fd）时，将中间的 `FDATASYNC`
  替换为 `NOOP`，从而 **合并连续 fdatasync**。
- 使用 **`fdatasync()`**（而非 `fsync`）做数据同步 —— 只同步数据块，
  不同步文件元数据（除非段翻转需要 `RENAME` 时才用 `FSYNC`）。
- 性能统计：`updateStats()` 记录 `wait()` 耗时到 `RollingStat filesystemOpsNanos`，
  超过 `diskWriteDurationThreshold`（默认 `electionTimeoutMilliseconds / 4`）时输出 WARNING。

### 同步对比总结

| 维度 | SimpleFileLog | SegmentedLog |
|------|--------------|-------------|
| 同步系统调用 | `fsync`（每个 entry 文件 + 每个 metadata 文件） | `fdatasync`（追加） + `fsync`（段翻转/metadata） |
| 操作调度 | 追加时立即写文件，Sync 时只做 fsync | 追加时只排队，Sync::wait() 统一执行 |
| 合并优化 | ❌ 无 | ✅ `optimize()` 合并连续 fdatasync |
| 阻塞点 | `updateMetadata()` 在调用者线程阻塞双 fsync | `updateMetadata()` 阻塞单 fsync |
| 统计 | ❌ 无 | ✅ `filesystemOpsNanos` RollingStat |

---

## 5. 元数据（Metadata）差异

### 5.1 SimpleFileLog 的元数据

Proto 定义（`Storage/SimpleFileLog.proto`）：

```protobuf
package LogCabin.Storage.SimpleFileLogMetadata;
message Metadata {
    required uint64 version = 1;
    required Protocol.RaftLogMetadata.Metadata raft_metadata = 2;
    required uint64 entries_start = 3;  // inclusive
    required uint64 entries_end = 4;    // inclusive
}
```

- 记录 `entries_start` **和** `entries_end`，因为每个 entry 都是独立文件，
  需要知道精确范围来逐文件加载。
- 写入时 `version` 自增，奇数 → `metadata1`，偶数 → `metadata2`
  （`SimpleFileLog.cc:320-324`）。
- 每次 `append()`、`truncatePrefix()`、`truncateSuffix()` 都调用 `updateMetadata()`
  同步刷盘。
- checksum 算法固定为 **SHA-1**（`SimpleFileLog.cc:97`）。

### 5.2 SegmentedLog 的元数据

Proto 定义（`Storage/SegmentedLog.proto`）：

```protobuf
package LogCabin.Storage.SegmentedLogMetadata;
message Metadata {
    required uint64 format_version = 4;  // 当前固定为 1
    required uint64 version = 1;
    optional Protocol.RaftLogMetadata.Metadata raft_metadata = 2;
    required uint64 entries_start = 3;
}
```

- **只记录 `entries_start`**（不记录 end）—— 因为闭段文件名已编码了
  startIndex-endIndex 范围，启动时扫描文件名即可重建完整索引。
- 新增 `format_version` 字段（当前 =1），旧版本代码遇到更高版本会 PANIC
  （`SegmentedLog.cc:891-896`）。
- 同样双文件轮替（奇/偶 `version`），checksum 算法由 `storageChecksum` 配置
  决定，默认 **CRC32**（`SegmentedLog.cc:350`）。
- `updateMetadata()` 直接打开文件、写入序列化 record、`fsync`
  （`SegmentedLog.cc:758-800`），不走 Sync 队列。

### 元数据对比总结

| 维度 | SimpleFileLog | SegmentedLog |
|------|--------------|-------------|
| Proto 包名 | `SimpleFileLogMetadata` | `SegmentedLogMetadata` |
| 额外字段 | `entries_end` | `format_version` |
| checksum | 固定 SHA-1 | 可配置（默认 CRC32） |
| 格式版本控制 | ❌ 无 | ✅ `format_version` |
| 公开 API 承诺 | ❌ 不受 SemVer 保护 | ✅ 受 SemVer 保护 |

---

## 6. 截断（Truncation）行为差异

### 6.1 truncatePrefix — 前缀截断（快照后清理旧条目）

**SimpleFileLog**（`SimpleFileLog.cc:257-266`）：

1. 委托 `memoryLog.truncatePrefix(firstEntryId)` 更新内存状态。
2. 立即 `updateMetadata()` 刷盘（防止中断后不一致）。
3. **逐个删除** 旧的 entry 文件（`removeFile(dir, "%016lx")`）。
4. 不需要额外 `fsync(dir)`，因为 metadata 更新已经做了。

**SegmentedLog**（`SegmentedLog.cc:642-676`）：

1. 更新 `logStartIndex`。
2. 立即 `updateMetadata()` 刷盘。
3. **按段粒度删除**：只有当整段 `endIndex < logStartIndex` 时才删除该段文件。
   即：如果段包含 entries 10-20，而 `truncatePrefix(15)`，该段 **保留**。
   （`SegmentedLog.h:79-83` 明确说明此行为。）
4. 删除操作排入 `currentSync->ops`（`UNLINKAT`），延迟到 `Sync::wait()` 执行。
5. 如果所有段都被删除，开一个新 open segment。

### 6.2 truncateSuffix — 后缀截断（Raft 冲突解决）

**SimpleFileLog**（`SimpleFileLog.cc:269-278`）：

1. 委托 `memoryLog.truncateSuffix(lastEntryId)` 更新内存状态。
2. 立即 `updateMetadata()` 刷盘。
3. **逐个删除** 多余的 entry 文件。

**SegmentedLog**（`SegmentedLog.cc:678-755`）—— 复杂得多：

1. **如果截断点在 open segment 内部**（`newEndIndex >= openSegment.startIndex`）：
   - 在内存中裁剪 open segment 的 entries 和 bytes。
   - `closeSegment()` → `openNewSegment()`。
2. **否则**（截断点在所有闭段中）：
   - 先移除整个 open segment（`closeSegment()` 清空它）。
   - 从尾部遍历闭段：
     - 完全在截断点之后的段 → `removeFile`。
     - 横跨截断点的段 → **重命名**（更新 endIndex）+ `truncate`（裁剪文件到
       对应 entry 的 offset 位置）+ `fsync`。
   - 最后 `openNewSegment()`。
3. **⚠️ 注意**：`truncateSuffix` 中闭段操作 **不经过 Sync 队列**，而是
   **同步执行** `rename` / `truncate` / `fsync`。这与 `Log.h:49-50` 的警告一致：
   *"Callers should wait() on all Sync objects prior to calling truncateSuffix()."*

### 截断对比总结

| 维度 | SimpleFileLog | SegmentedLog |
|------|--------------|-------------|
| 前缀截断粒度 | 每个 entry 文件 | 按整段（segment） |
| 后缀截断粒度 | 每个 entry 文件 | 段内偏移量精确裁剪 |
| 截断后开新段 | N/A（每条一文件） | ✅ `openNewSegment()` |
| 后缀截断 I/O | 同步（在调用者线程） | 部分同步（闭段直接操作），open segment 通过 Sync 队列 |
| 崩溃安全性 | 先写 metadata 再删文件 | 先写 metadata，延迟删除 |

---

## 7. 适用场景

### 7.1 SimpleFileLog 适用场景

| 场景 | 说明 |
|------|------|
| **教学/理解 Raft 日志** | 每个 entry 一个文件，`ls` 即可直观看到日志内容 |
| **调试 entry 级操作** | 可以直接 `cat` / `hexdump` 单个 entry 文件 |
| **小规模实验** | 不受段大小、预分配等复杂因素干扰 |

⚠️ **不适合**：
- 生产环境（`sample.conf:133-135` 明确标注 "untested and not part of the public API"）
- 大量 entry（inode 消耗巨大，每次 append 产生多次 fsync）
- `RELEASES.md:201` 明确将 SimpleFile 的磁盘格式排除在 SemVer 保护之外

### 7.2 SegmentedLog 适用场景

| 场景 | 说明 |
|------|------|
| **生产部署** | 默认存储模块，受 SemVer 保护（`RELEASES.md:158`） |
| **性能敏感测试** | fdatasync 合并、预分配段、流水线写入 |
| **段翻转/截断测试** | 丰富的 test fixture（`SegmentedLogTest.cc`，1300 行） |
| **崩溃恢复测试** | 开段损坏/零填充/部分写入等场景均有覆盖 |
| **诊断与监控** | `updateServerStats()` 报告段数、开段字节数、写入延迟统计 |
| **`Segmented-Text` 变体** | 人类可读的 protobuf text format，用于开发调试 |

---

## 8. 相关测试文件一览

| 文件 | 测试数量 | 说明 |
|------|---------|------|
| `Storage/SimpleFileLogTest.cc` | 0 | ⚠️ **只有 `// TODO(ongaro): test`**（完全空白） |
| `Storage/SegmentedLogTest.cc` | ~40+ | 全面的白盒 + 黑盒测试 |
| `Storage/LogFactoryTest.cc` | 5 | 覆盖所有 `storageModule` 分支 |
| `Storage/MemoryLogTest.cc` | — | MemoryLog 的独立测试 |
| `Server/RaftConsensusTest.cc` | ~100+ | 通过 `MemoryLog` 间接测试 Log 接口行为 |
| `Server/RaftConsensusInvariants.cc` | — | 运行时不变量检查 |

### SegmentedLogTest 中的关键测试用例

| 测试 | 覆盖的行为 |
|------|-----------|
| `StorageSegmentedLogSyncTest.optimize` | fdatasync 合并优化 |
| `basic_blackbox` | append → getEntry 端到端 |
| `append_rollover` | 段满自动翻转 |
| `append_largerThanMaxSegmentSize` | 超大 entry 独立成段 |
| `truncatePrefix_noSegments/someSegments/allSegments` | 前缀截断三档 |
| `truncateSuffix_openSegment_partial/full` | 后缀截断开段 |
| `truncateSuffix_closedSegments` | 后缀截断闭段（重命名+裁剪） |
| `constructor_metadata` | 元数据双文件轮替与恢复 |
| `constructor_nogap_*` / `constructor_nodup_*` | 段间隙/重复检测 |
| `loadClosedSegment_*` / `loadOpenSegment_*` | 启动加载各种异常场景 |
| `readProtoFromFile_binary/text` | 二进制/文本编码 round-trip + 逐字节翻转校验 |
| `prepareNewSegment` | 段预分配（fallocate + 段头写入） |
| `StorageSegmentedLogPreparedSegmentsTest.*` | 段准备队列的生产者/消费者语义 |

---

## 9. 配置参数速查

| 配置项 | 默认值 | 影响的实现 |
|--------|-------|-----------|
| `storageModule` | `Segmented` | LogFactory |
| `storagePath` | `storage` | Layout |
| `storageChecksum` | `CRC32` | SegmentedLog |
| `storageOpenSegments` | `3` | SegmentedLog（预开段数） |
| `storageSegmentBytes` | `8388608`（8 MB） | SegmentedLog（段最大尺寸） |
| `storageDebug` | `no` | SegmentedLog（运行时不变量检查） |
| `electionTimeoutMilliseconds` | `500` | SegmentedLog（`diskWriteDurationThreshold = electionTimeout/4`） |

---

## 10. 本地验证命令

### 10.1 克隆上游源码（本仓库无 `Storage/` 目录）

```bash
git clone --depth 1 https://github.com/logcabin/logcabin.git /tmp/logcabin_upstream
```

### 10.2 构建 LogCabin（需要 scons、protobuf、crypto++ 等依赖）

```bash
cd /tmp/logcabin_upstream
scons BUILDTYPE=DEBUG
```

### 10.3 运行 Storage 相关测试

```bash
# 运行全部 Storage 测试
./build/Storage/test --gtest_filter='Storage*'

# 仅运行 SegmentedLog 测试
./build/Storage/test --gtest_filter='StorageSegmentedLog*'

# 仅运行 SegmentedLog 的 Sync 优化测试
./build/Storage/test --gtest_filter='StorageSegmentedLogSyncTest.*'

# 仅运行 PreparedSegments 队列测试
./build/Storage/test --gtest_filter='StorageSegmentedLogPreparedSegmentsTest.*'

# 运行 LogFactory 测试（验证所有 storageModule 分支）
./build/Storage/test --gtest_filter='StorageLogFactoryTest.*'

# 运行 Layout 测试
./build/Storage/test --gtest_filter='StorageLayout*'
```

### 10.4 端到端验证 SimpleFileLog vs SegmentedLog

```bash
# 使用 SimpleFile 模块启动单节点（仅供观察文件布局）
mkdir -p /tmp/sfl-storage
cat > /tmp/sfl.conf <<EOF
serverId = 1
listenAddresses = 127.0.0.1:61023
storageModule = SimpleFile
storagePath = /tmp/sfl-storage
EOF
./build/LogCabin -c /tmp/sfl.conf --bootstrap
./build/LogCabin -c /tmp/sfl.conf &
sleep 2
ls -la /tmp/sfl-storage/server1/log/SimpleFile/
kill %1

# 使用 Segmented 模块启动单节点（对比文件布局）
mkdir -p /tmp/sl-storage
cat > /tmp/sl.conf <<EOF
serverId = 1
listenAddresses = 127.0.0.1:61024
storageModule = Segmented
storagePath = /tmp/sl-storage
storageSegmentBytes = 1024
EOF
./build/LogCabin -c /tmp/sl.conf --bootstrap
./build/LogCabin -c /tmp/sl.conf &
sleep 2
ls -la /tmp/sl-storage/server1/log/Segmented-Binary/
kill %1
```

### 10.5 在本仓库中验证 Raft 层对 Log 接口的使用

```bash
# 本仓库包含 Server/ 目录，可以构建和运行 Raft 共识层测试
cd repo
scons BUILDTYPE=DEBUG
./build/Server/test --gtest_filter='RaftConsensus*'
```

---

## 附录：源码引用索引

| 主题 | 文件 | 行号 |
|------|------|------|
| Log 抽象接口 | `Storage/Log.h` | 40-214 |
| Log::Sync 定义 | `Storage/Log.h` | 51-72 |
| SimpleFileLog 类声明 | `Storage/SimpleFileLog.h` | 37-81 |
| SimpleFileLog::Sync::wait() | `Storage/SimpleFileLog.cc` | 121-132 |
| SimpleFileLog::append() | `Storage/SimpleFileLog.cc` | 225-239 |
| SimpleFileLog::truncatePrefix() | `Storage/SimpleFileLog.cc` | 257-266 |
| SimpleFileLog::truncateSuffix() | `Storage/SimpleFileLog.cc` | 269-278 |
| SimpleFileLog::updateMetadata() | `Storage/SimpleFileLog.cc` | 304-325 |
| SimpleFileLog proto | `Storage/SimpleFileLog.proto` | 24-29 |
| SegmentedLog 类声明 | `Storage/SegmentedLog.h` | 89-651 |
| SegmentedLog::Sync::optimize() | `Storage/SegmentedLog.cc` | 193-212 |
| SegmentedLog::Sync::wait() | `Storage/SegmentedLog.cc` | 214-302 |
| SegmentedLog::append() | `Storage/SegmentedLog.cc` | 490-572 |
| SegmentedLog::truncatePrefix() | `Storage/SegmentedLog.cc` | 642-676 |
| SegmentedLog::truncateSuffix() | `Storage/SegmentedLog.cc` | 678-755 |
| SegmentedLog::updateMetadata() | `Storage/SegmentedLog.cc` | 758-800 |
| SegmentedLog::updateServerStats() | `Storage/SegmentedLog.cc` | 802-811 |
| SegmentedLog::prepareNewSegment() | `Storage/SegmentedLog.cc` | 1320-1349 |
| SegmentedLog proto | `Storage/SegmentedLog.proto` | 28-54 |
| Raft 元数据 proto | `Protocol/RaftLogMetadata.proto` | 17-20 |
| LogFactory 实现 | `Storage/LogFactory.cc` | 29-54 |
| Layout 类声明 | `Storage/Layout.h` | 44-122 |
| SegmentedLogTest | `Storage/SegmentedLogTest.cc` | 1-1301 |
| SimpleFileLogTest | `Storage/SimpleFileLogTest.cc` | 1-17（空） |
| LogFactoryTest | `Storage/LogFactoryTest.cc` | 1-113 |
| 配置文档 | `sample.conf` | 114-184 |
| 公开 API 声明 | `RELEASES.md` | 145-202 |
