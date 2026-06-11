# Restartable Cache 维护者说明

本文档描述 memcached 的 restartable cache 机制——它**不是**一次普通的 systemd restart。
核心思路：将整个 slab 内存区 mmap 到文件，SIGUSR1 触发优雅停机（msync + 写 metadata），
下次启动时重新映射同一文件并修复所有内部指针，使缓存 item 完整恢复。

---

## 1. `-e` 选项（`--memory-file`）

**解析位置**: `memcached.c:5078`

```c
case 'e':
    settings.memory_file = optarg;
    break;
```

`-e <path>` 指定 mmap 文件路径。这个文件**应当位于 tmpfs / dev_shm / 持久内存**上，
绝不应放在普通磁盘文件系统上（否则 msync 等于全量写盘，性能灾难）。

一旦 `settings.memory_file != NULL`，启动流程会：
1. 强制 `preallocate = true`、`prefill = true`（`memcached.c:5936-5938`）
2. 注册 metadata 回调 `restart_register("main", ...)`
3. 调用 `restart_mmap_open()` 代替普通 malloc 分配 slab 内存

---

## 2. SIGUSR1：优雅停机与普通停机的根本区别

**信号注册**: `memcached.c:4862-4866`

| 信号 | 处理函数 | `stop_main_loop` 值 | 行为 |
|------|---------|-------------------|------|
| SIGINT / SIGTERM | `sig_handler` | `EXIT_NORMALLY` | 直接退出，**不保存缓存** |
| SIGUSR1 | `sig_usrhandler` | `GRACE_STOP` | 停线程 → msync → 写 metadata → 退出 |

**关键代码** (`memcached.c:6184-6214`):

```c
while (!stop_main_loop) {
    event_base_loop(main_base, EVLOOP_ONCE);
}

if (stop_main_loop == GRACE_STOP) {
    stop_threads();                    // 1. 有序关闭所有工作线程
    if (settings.memory_file != NULL) {
        restart_mmap_close();          // 2. msync + 写 .meta + munmap
    }
}
```

**这意味着**:
- `systemctl stop memcached`（发 SIGTERM）→ 缓存**丢失**
- `kill -USR1 <pid>` 然后等进程退出 → 缓存**保留**在 mmap 文件中

---

## 3. mmap 内存管理

### 3.1 映射建立 (`restart.c:300-334`)

```
restart_mmap_open(limit, file, &mem_base)
  → open(file, O_RDWR|O_CREAT)
  → ftruncate(fd, limit)              // 文件精确 = maxbytes
  → mmap(NULL, limit, PROT_READ|PROT_WRITE, MAP_SHARED, fd, 0)
  → restart_check(file)               // 检查 .meta 文件是否存在
  → 返回 reuse_mmap (true/false)
```

使用 `MAP_SHARED` 而非 `MAP_PRIVATE`：所有对内存的修改直接反映到文件，
无需额外 copy-on-write。这是重启后数据恢复的基础。

### 3.2 映射拆除 (`restart.c:337-351`)

仅在 `GRACE_STOP` 路径调用：

```
restart_mmap_close()
  → msync(mmap_base, slabmem_limit, MS_SYNC)   // 刷脏页到文件
  → restart_save(memory_file)                    // 写 .meta 文件
  → munmap(mmap_base, slabmem_limit)
  → close(mmap_fd)
```

**注意**: msync 对于大缓存可能耗时很长（GB 级别内存 = 数秒到数十秒）。
在此期间进程仍在运行，不接受新连接（线程已停），但尚未退出。

### 3.3 slab 分配器集成

当 `slabs_init()` 收到外部 `mem_base` 时（`slabs.c:202`）：
- **复用模式** (`reuse_mem = true`): `mem_current` 设为内存末尾，`mem_avail = 0`，
  表示所有内存已分配完毕，不再做 preallocate
- **全新模式**: 正常 preallocate，与无 `-e` 时行为一致

---

## 4. Metadata 保存 / 校验 / 恢复

### 4.1 文件格式

metadata 存储在 `<memory_file>.meta`，纯文本行格式：

```
Tmain
Kmmap_oldbase 0x7f1234000000
Kmaxbytes 134217728
Kchunk_size 48
Kitem_size_max 1048576
Kslab_chunk_size_max 1048576
Kslab_page_size 1048576
Kuse_cas 1
Kslab_reassign 1
Kcurrent_time 12345
Kprocess_started 1700000000
Kstop_time 1700001234
Kcurrent_cas 42
Klogger_gid 7
Khashpower 17
Koldest_live 0
Kslab_config 1.25,
```

- `T<tag>` — 切换活跃回调（当前只有 `main`）
- `K<key> <value>` — 传给活跃回调的键值对

### 4.2 保存 (`_mc_meta_save_cb`, `memcached.c:4430`)

保存 16 个字段，分两类：

**配置类**（重启时必须完全匹配）:
- `slab_config`, `maxbytes`, `chunk_size`, `item_size_max`
- `slab_chunk_size_max`, `slab_page_size`, `use_cas`, `slab_reassign`

**运行时状态类**（重启时恢复到全局变量）:
- `current_time`, `process_started`, `stop_time`
- `current_cas`, `logger_gid`, `hashpower`, `oldest_live`
- `mmap_oldbase`（当前 mmap 基址，用于下次 fixup）

### 4.3 校验 (`_mc_meta_load_cb`, `memcached.c:4493`)

加载时逐字段校验：
1. **配置字段**: 必须与当前启动参数**完全一致**，否则 `reuse_mmap = -1`（放弃复用，全新启动）
2. **时间校验**: `time_delta = now - stop_time`，若 ≤ 0（时钟回拨）则拒绝复用
3. **最少行数**: 必须读到 ≥ 16 行（`RESTART_REQUIRED_META`），防止空文件/截断文件误判
4. **成功后删除**: `unlink(metafile)`（`restart.c:125`），.meta 文件是一次性的

### 4.4 校验的当前局限

**crc32c 校验尚未实现**。代码中有多处 TODO：
- `restart.c:68`: `// - look for final line with checksum`
- `restart.c:216-217`: `// - rolling checksum along with the writes.`
- `restart.c:289`: `// TODO: update crc32c`

当前完整性保护依赖：
- .meta 文件读后即删（不会复用陈旧 metadata）
- 最少 16 行计数
- 逐字段类型校验（`safe_strtol` / `safe_strtoul`）
- 配置精确匹配
- 时间增量合理性检查

### 4.5 指针修复 (`restart_fixup`, `restart.c:356-445`)

mmap 文件在不同时刻可能映射到不同的虚拟地址。fixup 遍历整个内存区：

```
for each chunk in memory:
  slabs_fixup(chunk, border)      // 确定 slab class 和 chunk size
    → class 0 (未使用): 整页归还全局池，跳过
    → ITEM_SLABBED: 重新挂入 free list
  if ITEM_LINKED:
    it->next = it->next - old_base + new_base
    it->prev = it->prev - old_base + new_base
    do_item_link_fixup(it)        // 重新插入哈希表 + 修复 LRU + 更新统计
  if ITEM_CHUNKED / ITEM_CHUNK:
    ch->next, ch->prev, ch->head 同样做偏移修复
```

`do_item_link_fixup`（`items.c:383`）做的事：
1. 计算 key 的 hash
2. `assoc_insert(it, hv)` 插入哈希表
3. 修复 LRU 头尾指针
4. 更新 per-class 计数器和 `item_stats_sizes`

---

## 5. `daemon.c` 的角色

`daemon.c` 只包含一个标准的 `daemonize()` 函数（fork → setsid → redirect fd）。

**它与 restart 机制完全无关。** 仅在 `-d`（daemon 模式）启动时调用。
即使 memcached 同时使用 `-d` 和 `-e`，daemonize 也只影响进程启动阶段的 fork 行为，
不参与任何 mmap / metadata / 信号处理逻辑。

---

## 6. `scripts/` 目录：现有 service 脚本的不足

### 6.1 现状

| 脚本 | 停止信号 | 是否感知 restart |
|------|---------|-----------------|
| `scripts/memcached.service` (systemd) | SIGTERM | **否** |
| `scripts/memcached@.service` (systemd instanced) | SIGTERM | **否** |
| `scripts/memcached.sysv` (SysV init) | `killproc` → SIGTERM | **否** |
| `scripts/start-memcached` (Debian Perl) | SIGTERM | **否** |
| `scripts/memcached.upstart` | SIGTERM | **否** |

**所有现有脚本的 "restart" 都是 stop(SIGTERM) + start，缓存必然丢失。**

### 6.2 特别警告

`scripts/memcached.service` 中注释掉的 `MemoryDenyWriteExecute=true`（标记为 `##safer##`）
如果启用，会与 `PROT_READ|PROT_WRITE` 的 mmap 映射冲突，导致 mmap 失败。
使用 `-e` 时必须确保此选项未启用。

### 6.3 正确的 restart 包装脚本（需要运维自行编写）

一个能保留缓存的 restart 流程必须是：

```bash
# 1. 发送 SIGUSR1（不是 SIGTERM！）
kill -USR1 $(cat /var/run/memcached.pid)

# 2. 等待进程完全退出（msync 可能耗时数秒）
while kill -0 $(cat /var/run/memcached.pid) 2>/dev/null; do
    sleep 1
done

# 3. 以相同参数（特别是 -e）重新启动
memcached -d -m 1024 -e /dev/shm/memcached -p 11211 ...
```

---

## 7. 验证入口：测试说明

### 7.1 集成测试 `t/restart.t`

这是 restart 功能的**主要验证入口**，覆盖完整生命周期：

| 阶段 | 测试内容 | 验证点 |
|------|---------|-------|
| 空 .meta | 创建空的 .meta 文件后启动 | 进程应 abort（corrupt metadata） |
| 初始存储 | 存入 2B ~ 1MB 各级别 item | 基础功能 |
| 哈希表扩容 | 存入 2^17 个 item 触发 hashpower 16→17 | 重启后 hashpower 恢复为 17 |
| chunked item | 存入 ~768KB 的大 item（触发分块存储） | chunk 指针正确 fixup |
| TTL 跨重启 | `low1` TTL=5s, `low2` TTL=200s | 重启后 low1 过期、low2 存活 |
| logger watcher | 有 logger watcher 挂载时执行 graceful stop | 不 crash |
| graceful stop | `$server->graceful_stop()` → `kill SIGUSR1` + `sleep 10` | 进程正常退出 |
| 重启验证 | 用相同 `-e` 路径重新启动 | 所有 item 完整恢复 |

### 7.2 测试工具支持

`MemcachedTest.pm:453` 提供 `graceful_stop()` 方法：

```perl
sub graceful_stop {
    my $self = shift;
    kill 'SIGUSR1', $self->{pid} if $self->{pid};
}
```

### 7.3 运行测试

```bash
prove -v t/restart.t
```

### 7.4 手动验证

```bash
# 终端 1: 启动
memcached -v -m 128 -e /tmp/mem_restart -p 11211 -s /tmp/mem.sock

# 终端 2: 写入数据
echo -e "set mykey 0 0 5\r\nhello\r" | nc -U /tmp/mem.sock

# 终端 2: 发送 SIGUSR1
kill -USR1 $(pgrep memcached)
# 等待进程退出

# 终端 1: 重新启动（相同参数）
memcached -v -m 128 -e /tmp/mem_restart -p 11211 -s /tmp/mem.sock

# 终端 2: 验证数据仍在
echo -e "get mykey\r" | nc -U /tmp/mem.sock
# 应返回: VALUE mykey 0 5\nhello\nEND
```

---

## 8. 完整生命周期流程图

```
首次启动 (-e /dev/shm/mc)
  │
  ├─ restart_register("main", load_cb, save_cb)
  ├─ restart_mmap_open(128MB, "/dev/shm/mc")
  │    ├─ open + ftruncate(128MB)
  │    ├─ mmap(MAP_SHARED) → base_A
  │    └─ restart_check() → 无 .meta → 返回 false (全新)
  ├─ slabs_init(base_A, reuse=false) → 正常 preallocate
  ├─ 正常运行...
  │
  ▼
收到 SIGUSR1
  │
  ├─ stop_main_loop = GRACE_STOP
  ├─ stop_threads()
  │    ├─ 停 assoc 维护线程
  │    ├─ 停所有 worker 线程
  │    ├─ 停 item crawler (CRAWLER_WAIT)
  │    ├─ 停 LRU maintainer
  │    ├─ 停 slab 维护线程
  │    ├─ logger_stop()
  │    ├─ 停 conn timeout 线程
  │    ├─ conn_close_all()
  │    └─ pthread_join() 所有 worker
  ├─ restart_mmap_close()
  │    ├─ msync(MS_SYNC)         ← 可能耗时数秒
  │    ├─ restart_save()          ← 写 /dev/shm/mc.meta (16 个 KV)
  │    ├─ munmap()
  │    └─ close(fd)
  └─ 进程退出
       │
       ▼
再次启动 (-e /dev/shm/mc, 相同参数)
  │
  ├─ restart_register("main", load_cb, save_cb)
  ├─ restart_mmap_open(128MB, "/dev/shm/mc")
  │    ├─ open + ftruncate(128MB)
  │    ├─ mmap(MAP_SHARED) → base_B (可能 ≠ base_A)
  │    └─ restart_check()
  │         ├─ 读 /dev/shm/mc.meta
  │         ├─ _mc_meta_load_cb: 校验配置匹配 → OK
  │         ├─ 恢复 current_cas, hashpower, oldest_live...
  │         ├─ 记录 old_base = base_A
  │         ├─ unlink /dev/shm/mc.meta  ← 一次性消费
  │         └─ 返回 0 (成功)
  │    └─ 返回 true (复用)
  ├─ assoc_init(hashpower=17)     ← 从 meta 恢复
  ├─ slabs_init(base_B, reuse=true) → mem_avail=0
  ├─ slabs_prefill_global()
  ├─ restart_fixup(base_A)        ← 修复所有指针: base_A → base_B
  │    ├─ 遍历全部内存
  │    ├─ slabs_fixup(): 识别 slab class, 归还空闲页
  │    ├─ ITEM_LINKED: next/prev 偏移修复 + do_item_link_fixup()
  │    └─ ITEM_CHUNKED: next/prev/head 偏移修复
  ├─ 修复单调时钟: monotonic_start -= current_time + time_delta
  └─ 正常运行，所有旧 item 仍可访问
```

---

## 9. 维护者注意事项

1. **配置变更即丢弃**: 修改 `-m`、slab factor、chunk size 等任何配置参数，
   metadata 校验会失败，自动降级为全新启动（缓存丢失）。这是 by design。

2. **crc32c 待实现**: metadata 文件目前没有校验和。如果 .meta 文件在 msync 和 unlink
   之间被损坏（概率极低但非零），可能导致错误的状态恢复。实现 crc32c 是已知的 TODO。

3. **extstore 不兼容**: restart + extstore 组合被显式禁用（`memcached.c:5949`），
   两者同时启用时 reuse 会被强制关闭。

4. **msync 延迟**: 大缓存的 `msync(MS_SYNC)` 可能阻塞数秒。如果上层有超时机制
   （如 systemd 的 `TimeoutStopSec`），需要确保超时值足够长，否则进程会被 SIGKILL，
   导致 .meta 文件未写入。

5. **.meta 文件是一次性的**: 成功读取后立即 unlink。如果启动过程中 crash（在 unlink 之后、
   正常运行之前），下次启动将无法恢复——这是安全的降级行为（clean start），不会数据损坏。

6. **空 .meta 文件会 abort**: `restart_check()` 发现 .meta 文件存在但无法解析时，
   直接 `abort()`（`restart.c:103`），不是优雅降级。运维需确保 .meta 文件不会被截断。
