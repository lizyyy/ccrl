# LogCabin ServerStats 代码说明

> **目标读者**: 运维工程师
> **目的**: 说明通过 `logcabinctl stats get` / `stats dump` 拿到的统计数据从哪里来、经过了哪些锁、protobuf 结构是怎么拼出来的。

---

## 1. 端到端调用链总览

```
logcabinctl stats get               ← 运维入口
  │
  │  RPC (OpCode SERVER_STATS_GET = 8)
  ▼
ControlService::serverStatsGet()    ← Server/ControlService.cc:190
  │
  ▼
ServerStats::getCurrent()           ← Server/ServerStats.cc:133
  │  1. 加 ServerStats::mutex，拷贝预填的 base stats
  │  2. 释放 ServerStats::mutex (MutexUnlock RAII)
  │  3. 调 Raft 模块填 raft 字段
  │  4. 调 StateMachine 模块填 state_machine 字段（含 Tree）
  │  5. 重新加 ServerStats::mutex，设 end_at
  ▼
返回 Protocol::ServerStats protobuf → RPC reply → logcabinctl 打印
```

`logcabinctl stats dump` 走的是 `serverStatsDump()`（`ControlService.cc:181`），它调 `ServerStats::dumpToDebugLog()` 把同样的内容写到服务器日志（NOTICE 级别），不返回 protobuf 给客户端。

---

## 2. RPC 入口：ControlService

**文件**: `Server/ControlService.cc`

`ControlService::handleRPC()`（第 39 行）是一个 switch 分发器，根据 `OpCode` 路由到具体 handler。和 stats 相关的有两个：

### 2.1 `serverStatsGet` — 第 190–195 行

```cpp
void
ControlService::serverStatsGet(RPC::ServerRPC rpc)
{
    PRELUDE(ServerStatsGet);
    *response.mutable_server_stats() = globals.serverStats.getCurrent();
    rpc.reply(response);
}
```

- `PRELUDE(ServerStatsGet)` 宏（第 96 行）负责反序列化空请求。
- 直接调 `globals.serverStats.getCurrent()` 拿到完整 protobuf 然后塞进 response。
- **此函数本身不加任何锁**，锁全部在 `ServerStats::getCurrent()` 内部管理。

### 2.2 `serverStatsDump` — 第 181–187 行

```cpp
void
ControlService::serverStatsDump(RPC::ServerRPC rpc)
{
    PRELUDE(ServerStatsDump);
    NOTICE("Requested dump of ServerStats through ServerControl RPC");
    globals.serverStats.dumpToDebugLog();
    rpc.reply(response);
}
```

- 调用 `dumpToDebugLog()` 把 stats 写到 debug 日志。
- 这个 RPC 的 response 是空的（`Protocol/ServerControl.proto:142-147`），它只触发服务端日志输出。

### 2.3 RPC 注册

在 `Server/Globals.cc:138-140`：
```cpp
rpcServer->registerService(ServiceId::CONTROL_SERVICE,
                           controlService, maxThreads);
```

`maxThreads` 默认 16（从 config 读取），意味着 stats 请求可以和其他 ControlService RPC 并发处理。

---

## 3. 核心调度器：ServerStats

**文件**: `Server/ServerStats.cc` + `Server/ServerStats.h`

### 3.1 类成员一览（`ServerStats.h:186-227`）

| 成员 | 行号 | 类型 | 说明 |
|------|------|------|------|
| `mutex` | 191 | `mutable Core::Mutex` | 保护本类所有成员 |
| `statsDumpRequested` | 197 | `Core::ConditionVariable` | 通知 statsDumper 线程执行 dump |
| `exiting` | 202 | `bool` | 通知 statsDumper 线程退出 |
| `isStatsDumpRequested` | 209 | `mutable bool` | dump 请求标志位 |
| `lastDumped` | 215 | `SteadyClock::time_point` | 上次 dump 时间（单调时钟） |
| `stats` | 221 | `Protocol::ServerStats` | 预填好的 base protobuf |
| `deferred` | 227 | `std::unique_ptr<Deferred>` | `enable()` 后才非空 |

### 3.2 `getCurrent()` 的锁释放/重获取机制（`ServerStats.cc:154-170`）

这是理解整个 stats 机制最关键的部分：

```cpp
Protocol::ServerStats
ServerStats::getCurrent(std::unique_lock<Core::Mutex>& lockGuard) const
{
    int64_t startTime = std::chrono::nanoseconds(
        Core::Time::SystemClock::now().time_since_epoch()).count();
    Protocol::ServerStats copy = stats;     // ① 拷贝预填的 base（server_id, addresses）
    copy.set_start_at(startTime);           // ② 记录采集开始时间
    if (deferred.get() != NULL) {           // ③ enable() 之后才走这个分支
        // release lock to avoid deadlock and for concurrency
        Core::MutexUnlock<Core::Mutex> unlockGuard(lockGuard);  // ④ 释放 mutex
        globals.raft->updateServerStats(copy);                   // ⑤ Raft 填数据
        globals.stateMachine->updateServerStats(copy);           // ⑥ StateMachine 填数据
    }                                       // ⑦ MutexUnlock 析构，重新加锁
    copy.set_end_at(std::chrono::nanoseconds(
        Core::Time::SystemClock::now().time_since_epoch()).count());  // ⑧ 记录采集结束时间
    return copy;
}
```

**为什么要在中间释放锁？**
- `ServerStats::mutex` 是"低层"锁；`RaftConsensus::mutex` 和 `StateMachine::mutex` 是"高层"锁。
- 如果同时持有两把锁，就可能与正常运行时"先锁高层再锁低层"的顺序冲突，产生死锁。
- `Core::MutexUnlock`（`Core/Mutex.h:95-109`）是一个 RAII 类：构造时 unlock，析构时 re-lock。
- 释放锁期间 `stats` 成员本身不会被修改（只修改了局部变量 `copy`），所以是安全的。

### 3.3 `Lock` 类 — 直接写入 base stats（`ServerStats.h:83-98`）

`ServerStats::Lock` 是一个 RAII 包装，让初始化代码直接修改 `stats` 成员：

```cpp
// Server/Globals.cc:112-114 — 启动时写入 server_id
{
    ServerStats::Lock serverStatsLock(serverStats);
    serverStatsLock->set_server_id(serverId);
}

// Server/Globals.cc:151-154 — 写入 server_id + addresses
{
    ServerStats::Lock serverStatsLock(serverStats);
    serverStatsLock->set_server_id(serverId);
    serverStatsLock->set_addresses(listenAddressesStr);
}
```

`Lock` 持有期间 `ServerStats::mutex` 被锁住。`operator->()` 返回 `&wrapper.stats` 指针，`operator*()` 返回引用。这些预填字段之后在 `getCurrent()` 的第一步被拷贝到返回值里。

---

## 4. Signal / Deferred / statsDumper 线程

### 4.1 为什么要有一个独立的 dump 线程？

`ServerStats.h:114-116` 的注释说得很清楚：

> We don't ever want to collect stats from the Event Loop thread, since that might stall the event loop for too long and/or acquire mutexes in incorrect orders, opening up the possibility for deadlock.

Event Loop 线程如果去拿 Raft / StateMachine 的锁，可能和正常处理请求时的加锁顺序冲突。所以设计了一个后台线程专门做 stats 采集和日志输出。

### 4.2 Deferred 结构体（`ServerStats.h:134-164`，`ServerStats.cc:73-82`）

`Deferred` 在 `ServerStats::enable()`（第 102 行）时被构造，包含：

| 成员 | 说明 |
|------|------|
| `signalHandler` | 注册 SIGUSR1 信号处理器 |
| `signalMonitor` | 把 signalHandler 注册到 Event Loop |
| `dumpInterval` | 从 config 读 `statsDumpIntervalMilliseconds`，默认 60000（60 秒） |
| `statsDumper` | 后台线程，执行 `statsDumperMain()` |

### 4.3 SIGUSR1 信号处理流程（`ServerStats.cc:62-69`）

```
运维执行: kill -SIGUSR1 <logcabind_pid>
          （或如 Main.cc:164-166 所文档化）
                │
                ▼
SignalHandler::handleSignalEvent()     ← 在 Event Loop 线程上执行
  │  加 ServerStats::mutex
  │  isStatsDumpRequested = true
  │  statsDumpRequested.notify_all()   ← 唤醒后台线程
  │  释放 mutex
                │
                ▼
statsDumperMain() 被唤醒               ← 在 StatsDumper 线程上
  │  dumpToDebugLog(lockGuard)
  │    → getCurrent() → 收集全部 stats → NOTICE 日志输出
  │  lastDumped = now                  ← 重置周期 dump 计时器
```

信号 handler 只做"设标志 + 唤醒线程"两件轻量的事，真正的 stats 采集（要拿 Raft/StateMachine 锁）交给后台线程。这样 Event Loop 不会被阻塞。

### 4.4 statsDumperMain 后台线程（`ServerStats.cc:172-200`）

```cpp
void ServerStats::statsDumperMain()
{
    Core::ThreadId::setName("StatsDumper");
    std::unique_lock<Core::Mutex> lockGuard(mutex);   // 一上来就加锁，之后一直持有
    while (!exiting) {
        // 计算下次周期 dump 时间
        TimePoint nextDump = TimePoint::max();
        if (deferred->dumpInterval > std::chrono::nanoseconds::zero()) {
            nextDump = lastDumped + deferred->dumpInterval;
            if (nextDump < lastDumped) // overflow
                nextDump = TimePoint::max();
        }
        // 如果有 dump 请求或者周期到了，就 dump
        if (isStatsDumpRequested || SteadyClock::now() >= nextDump) {
            dumpToDebugLog(lockGuard);
            continue;
        }
        // 否则等待到 nextDump 或被唤醒
        statsDumpRequested.wait_until(lockGuard, nextDump);
    }
    NOTICE("Shutting down");
}
```

- 线程全程持有 `ServerStats::mutex`，只在 `dumpToDebugLog()` → `getCurrent()` 内部通过 `MutexUnlock` 临时释放。
- 三种触发 dump 的方式：
  1. **SIGUSR1 信号**：设 `isStatsDumpRequested = true` 并 notify
  2. **周期 dump**：`statsDumpIntervalMilliseconds` 配置（默认 60 秒）
  3. **RPC `stats dump`**：直接调 `dumpToDebugLog()`，走的是 RPC 工作线程而非 StatsDumper

### 4.5 exit 路径（`ServerStats.cc:113-124`）

```cpp
void ServerStats::exit()
{
    {
        std::lock_guard<Core::Mutex> lockGuard(mutex);
        exiting = true;
        statsDumpRequested.notify_all();
    }
    if (deferred && deferred->statsDumper.joinable())
        deferred->statsDumper.join();
    deferred.reset();
}
```

由 `Globals::~Globals()`（`Globals.cc:100`）调用，确保线程安全退出。

---

## 5. Raft 模块的 updateServerStats

**文件**: `Server/RaftConsensus.cc:1864-1902`

### 5.1 加锁

```cpp
void
RaftConsensus::updateServerStats(Protocol::ServerStats& serverStats) const
{
    std::lock_guard<Mutex> lockGuard(mutex);   // RaftConsensus::mutex
    // ...
}
```

此时 `ServerStats::mutex` 已经被释放（见第 3.2 节），所以不存在嵌套加锁。

### 5.2 填入的字段

| protobuf 字段 | 来源 | 行号 |
|---------------|------|------|
| `current_term` | `currentTerm` | 1872 |
| `state` | `state` → FOLLOWER / CANDIDATE / LEADER | 1873-1883 |
| `commit_index` | `commitIndex` | 1884 |
| `last_log_index` | `log->getLastLogIndex()` | 1885 |
| `leader_id` | `leaderId` | 1886 |
| `voted_for` | `votedFor` | 1887 |
| `start_election_at` | `startElectionAt`（转换为 Unix 纳秒） | 1888 |
| `withhold_votes_until` | `withholdVotesUntil`（转换） | 1889 |
| `cluster_time_epoch` | `clusterClock.clusterTimeAtEpoch` | 1890 |
| `cluster_time` | `clusterClock.interpolate()` | 1891 |
| `last_snapshot_index` | `lastSnapshotIndex` | 1893 |
| `last_snapshot_term` | `lastSnapshotTerm` | 1894 |
| `last_snapshot_cluster_time` | `lastSnapshotClusterTime` | 1895 |
| `last_snapshot_bytes` | `lastSnapshotBytes` | 1896 |
| `num_entries_truncated` | `numEntriesTruncated` | 1897 |
| `log_start_index` | `log->getLogStartIndex()` | 1898 |
| `log_bytes` | `log->getSizeBytes()` | 1899 |

### 5.3 委托给 Configuration 和 Storage::Log

在第 1900-1901 行，仍在持有 `RaftConsensus::mutex` 的情况下：

```cpp
configuration->updateServerStats(serverStats, time);
log->updateServerStats(serverStats);
```

**`Configuration::updateServerStats`**（`RaftConsensus.cc:665-683`）遍历 `knownServers`，为每个节点生成一个 `Raft.Peer` 消息：

```
peer.server_id       ← serverId
peer.addresses       ← addresses
peer.old_member      ← 是否是旧配置成员
peer.new_member      ← 是否是新配置成员（仅 TRANSITIONAL 状态）
peer.staging_member  ← 是否是 staging 成员（仅 STAGING 状态）
```

然后调用 `Server::updatePeerStats()`，根据节点是 `LocalServer` 还是远程 `Peer` 走不同分支：

**`LocalServer::updatePeerStats`**（第 146-158 行）：仅当本节点是 Leader 时写入 `last_synced_index`。

**`Peer::updatePeerStats`**（第 375-402 行）：仅当本节点是 Leader/Candidate 时写入远程 peer 的同步状态：

| 字段 | 条件 | 说明 |
|------|------|------|
| `suppress_bulk_data` | Leader | 是否抑制批量数据发送 |
| `next_index` | Leader | 下次发送给该 peer 的 log index |
| `last_agree_index` | Leader | 该 peer 已确认的 matchIndex |
| `is_caught_up` | Leader | 该 peer 是否已追上 |
| `next_heartbeat_at` | Leader | 下次心跳时间 |
| `request_vote_done` | Candidate/Leader | 投票请求是否完成 |
| `have_vote` | Candidate/Leader | 是否已获得该 peer 的投票 |
| `backoff_until` | Candidate/Leader | 退避截止时间 |

**`log->updateServerStats`** 写入 Storage 模块的字段（`Protocol/ServerStats.proto:102-108`）：

| 字段 | 说明 |
|------|------|
| `num_segments` | 日志 segment 文件数量 |
| `open_segment_bytes` | 开放 segment 的字节数 |
| `metadata_version` | 元数据版本号 |
| `metadata_write_nanos` | 元数据写入耗时（RollingStat） |
| `filesystem_ops_nanos` | 文件系统操作耗时（RollingStat） |

> **注意**: 本代码仓库中 `Storage/` 目录不存在（`SConstruct:236` 引用了 `Storage/SConscript` 但文件缺失），因此 `log->updateServerStats()` 的实现不在本仓库中。上述字段列表来自 protobuf 定义。

---

## 6. StateMachine 模块的 updateServerStats

**文件**: `Server/StateMachine.cc:135-162`

```cpp
void
StateMachine::updateServerStats(Protocol::ServerStats& serverStats) const
{
    std::lock_guard<Core::Mutex> lockGuard(mutex);   // StateMachine::mutex
    // ...
}
```

### 6.1 填入的字段

| protobuf 字段 | 来源 | 行号 |
|---------------|------|------|
| `snapshotting` | `childPid != 0` | 143 |
| `last_applied` | `lastApplied` | 144 |
| `num_sessions` | `sessions.size()` | 145 |
| `num_unknown_requests` | `numUnknownRequests` | 146 |
| `num_snapshots_attempted` | `numSnapshotsAttempted` | 147 |
| `num_snapshots_failed` | `numSnapshotsFailed` | 148 |
| `num_redundant_advance_version_entries` | 同上 | 149-150 |
| `num_rejected_advance_version_entries` | 同上 | 151-152 |
| `num_successful_advance_version_entries` | 同上 | 153-154 |
| `num_total_advance_version_entries` | 同上 | 155-156 |
| `min_supported_version` | `MIN_SUPPORTED_VERSION` | 157 |
| `max_supported_version` | `MAX_SUPPORTED_VERSION` | 158 |
| `running_version` | `getVersion(lastApplied)` | 159 |
| `may_snapshot_at` | `maySnapshotAt`（转换为 Unix 纳秒） | 160 |

### 6.2 委托给 Tree

第 161 行：

```cpp
tree.updateServerStats(*smStats.mutable_tree());
```

此时仍持有 `StateMachine::mutex`。Tree 没有自己的锁——它是 StateMachine 的内部成员，靠 StateMachine 的 mutex 保护。

---

## 7. Tree 模块的 updateServerStats

**文件**: `Tree/Tree.cc:593-636`

```cpp
void Tree::updateServerStats(Protocol::ServerStats::Tree& tstats) const
{
    tstats.set_num_conditions_checked(numConditionsChecked);
    // ... 共 20 个计数器
}
```

**注意**: 此函数**不加任何锁**。它接收的参数类型是 `Protocol::ServerStats::Tree`（嵌套的 Tree 子消息），不是顶层 `ServerStats`。它被 `StateMachine::updateServerStats()` 调用时，`StateMachine::mutex` 已经在保护它了。

### 7.1 Tree 统计计数器一览（`Tree/Tree.h:482-504`）

| 计数器 | 说明 |
|--------|------|
| `num_conditions_checked` | 检查的前置条件总数 |
| `num_conditions_failed` | 前置条件检查失败次数 |
| `num_make_directory_attempted` / `_success` | mkdir 尝试 / 成功 |
| `num_list_directory_attempted` / `_success` | ls 尝试 / 成功 |
| `num_remove_directory_attempted` / `_parent_not_found` / `_target_not_found` / `_done` / `_success` | rmdir 各阶段计数 |
| `num_write_attempted` / `_success` | 写文件尝试 / 成功 |
| `num_read_attempted` / `_success` | 读文件尝试 / 成功 |
| `num_remove_file_attempted` / `_parent_not_found` / `_target_not_found` / `_done` / `_success` | rm 文件各阶段计数 |

> 带 `mutable` 关键字的计数器（如 `numConditionsChecked`、`numReadAttempted`）可以在 `const` 方法中被递增——它们用于只读操作（如 read、listDirectory）的统计。

---

## 8. 锁顺序图

```
正常 RPC 路径（如 client write）:
    RaftConsensus::mutex  →  StateMachine::mutex  →  (Tree 被 StateMachine::mutex 保护)

Stats 采集路径:
    ServerStats::mutex (加锁)
        ↓ 拷贝 base stats
    ServerStats::mutex (释放，MutexUnlock)
        ↓
    RaftConsensus::mutex (加锁)
        ↓ 写 raft 字段 + peer 字段 + storage 字段
    RaftConsensus::mutex (释放)
        ↓
    StateMachine::mutex (加锁)
        ↓ 写 state_machine 字段
        ↓ Tree::updateServerStats()（无 Tree 锁，受 StateMachine::mutex 保护）
    StateMachine::mutex (释放)
        ↓
    ServerStats::mutex (重新加锁，MutexUnlock 析构)
        ↓ 设 end_at
    ServerStats::mutex (释放)
```

**关键**: 任何时刻都不会同时持有两把不同的 mutex，因此不会死锁。代价是一次 `getCurrent()` 调用中 stats 不是"同一时刻的快照"——`start_at` 和 `end_at` 两个时间戳标记了采集窗口。

---

## 9. Protobuf 结构总览

```
Protocol::ServerStats                   ← Protocol/ServerStats.proto:43
├── server_id: uint64                   ← base (启动时写入)
├── addresses: string                   ← base (启动时写入)
├── start_at: int64 (ns since epoch)    ← getCurrent() 开头设置
├── end_at:   int64 (ns since epoch)    ← getCurrent() 结尾设置
│
├── raft: Raft                          ← RaftConsensus::updateServerStats()
│   ├── current_term, state, commit_index, last_log_index
│   ├── leader_id, voted_for
│   ├── start_election_at, withhold_votes_until
│   ├── cluster_time, cluster_time_epoch
│   ├── last_snapshot_{index,term,cluster_time,bytes}
│   ├── log_start_index, log_bytes, num_entries_truncated
│   └── peer[]: Peer                    ← Configuration::updateServerStats()
│       ├── server_id, addresses
│       ├── old_member, new_member, staging_member
│       ├── [local]  last_synced_index
│       └── [remote] suppress_bulk_data, next_index, last_agree_index,
│                     is_caught_up, next_heartbeat_at,
│                     request_vote_done, have_vote, backoff_until
│
├── storage: Storage                    ← Storage::Log::updateServerStats()
│   ├── num_segments, open_segment_bytes, metadata_version
│   ├── metadata_write_nanos: RollingStat
│   └── filesystem_ops_nanos: RollingStat
│
└── state_machine: StateMachine         ← StateMachine::updateServerStats()
    ├── snapshotting, last_applied, num_sessions
    ├── num_snapshots_{attempted,failed}
    ├── num_{redundant,rejected,successful,total}_advance_version_entries
    ├── min/max/running_version
    ├── num_unknown_requests, may_snapshot_at
    └── tree: Tree                      ← Tree::updateServerStats()
        └── 20 个操作计数器 (conditions, mkdir, ls, rmdir, write, read, rm)
```

`RollingStat`（`ServerStats.proto:20-37`）包含 `average`, `count`, `ewma2`, `ewma4`, `min`, `max`, `sum`, `stddev` 等字段，用于记录延迟分布。

---

## 10. 运维操作命令

### 10.1 获取 stats（protobuf 文本格式）

```bash
logcabinctl -c localhost:5254 stats get
```

对应 RPC: `ServerStatsGet`（OpCode 8）。返回 protobuf 文本，和上述结构一一对应。

### 10.2 触发服务端日志 dump

```bash
logcabinctl -c localhost:5254 stats dump
```

对应 RPC: `ServerStatsDump`（OpCode 7）。服务端在 NOTICE 级别日志中输出完整 stats。同时会重置周期 dump 计时器（`lastDumped = now`），避免紧接着又来一次周期 dump。

### 10.3 SIGUSR1 触发 dump

```bash
kill -SIGUSR1 $(cat /var/run/logcabin.pid)
```

效果等同于 `stats dump` RPC，但走 signal → statsDumper 线程路径（见第 4.3 节）。

### 10.4 配置周期 dump

在 `logcabin.conf` 中：

```ini
# 每 60 秒自动 dump 一次 stats 到日志（默认值）
statsDumpIntervalMilliseconds = 60000

# 设为 0 可关闭周期 dump
statsDumpIntervalMilliseconds = 0
```

### 10.5 编译和运行单元测试

```bash
# 编译测试二进制（包含 ServerStatsTest）
scons build/test/test

# 运行全部测试
build/test/test

# 只运行 ServerStats 相关测试
build/test/test --gtest_filter='ServerServerStatsTest.*'

# 运行单个测试
build/test/test --gtest_filter='ServerServerStatsTest.getCurrent'
```

测试文件: `Server/ServerStatsTest.cc`，使用 `fno-access-control` 编译标志访问私有成员。

测试覆盖的场景:

| 测试名 | 行号 | 验证内容 |
|--------|------|----------|
| `Lock` | 60-70 | Lock RAII 正确加锁；`operator->` 和 `operator*` 工作正常 |
| `SignalHandler_handleSignalEvent` | 72-81 | 信号 handler 设置 `isStatsDumpRequested` 并 notify |
| `SignalHandler_handleSignalEvent_TimingSensitive` | 83-93 | 真实 SIGUSR1 通过 Event Loop 触发 |
| `enable` | 95-100 | `enable()` 构造 Deferred |
| `exit` | 102-108 | `exit()` 可安全调用两次 |
| `dumpToDebugLog` | 110-119 | dump 清除 flag 并更新 `lastDumped` |
| `getCurrent` | 121-132 | enable 前无 raft 字段，enable 后有；`start_at < end_at` |
| `statsDumperMain` | 197-209 | 4 轮循环：零间隔→非零间隔未过期→间隔过期→flag 触发 |

---

## 11. 常见问题 FAQ

**Q: `stats get` 返回的 raft.state 是 UNKNOWN？**
A: 说明 `enable()` 还没执行完（`deferred` 还是 NULL），`getCurrent()` 跳过了 Raft/StateMachine 的数据填充。正常启动后不会再出现。

**Q: 两次 `stats get` 之间 peer 数量变了？**
A: stats 不是原子快照。`RaftConsensus::mutex` 释放后、`StateMachine::mutex` 获取前，集群可能发生了 reconfiguration。用 `start_at` / `end_at` 时间差可以评估采集窗口大小。

**Q: `logcabinctl stats dump` 后日志里没看到输出？**
A: 检查 debug log level 是否包含 NOTICE。`dumpToDebugLog` 使用 `NOTICE` 级别（`ServerStats.cc:147`）。

**Q: Storage 字段为空？**
A: 本仓库缺少 `Storage/` 目录，`log->updateServerStats()` 的实现不在这里。如果用的是完整源码，Storage 字段应由 `Storage::Log::updateServerStats()` 填充。
