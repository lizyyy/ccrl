# beanstalkd 测试与构建入口 — 维护者说明

## 1. `make check` 的完整流水线

`make check` 由两步组成：编译测试可执行文件 `ct/_ctcheck`，然后运行它。

```
check: ct/_ctcheck
	ct/_ctcheck
```

### 1.1 `ct/_ctcheck.c` 的自动生成

`ct/_ctcheck.c` 不是手写源文件，而是由 shell 脚本 `ct/gen` 从测试目标文件（`*.o`）中自动派生：

```make
ct/_ctcheck.c: $(TOFILES) ct/gen
	ct/gen $(TOFILES) >$@.part
	mv $@.part $@
```

`ct/gen` 的工作流程：

1. 对每个传入的 `.o` 文件运行 `nm`，提取所有符号名。
2. 筛选出前缀为 `cttest` 的符号 → 测试函数；前缀为 `ctbench` 的符号 → 基准测试函数。
3. 生成一个 C 源文件，内容为：
   - 每个 `cttest_*` 函数的 `void cttest_*(void);` 声明。
   - 每个 `ctbench_*` 函数的 `void ctbench_*(int);` 声明。
   - `Test ctmaintest[]` 数组：每项包含函数指针、名称字符串、初始状态字段，以 `{.f = 0}` 哨兵结尾。
   - `Benchmark ctmainbench[]` 数组：结构同上。

> **维护要点：** 只要你在 `test*.c` 中新增或重命名一个 `cttest_*` / `ctbench_*` 函数，`ct/_ctcheck.c` 会在 `make check` 时自动重新生成——不需要手动注册。但如果你删除了测试函数，旧的 `_ctcheck.c` 可能缓存了过期引用；执行 `make clean && make check` 可以强制重建。

### 1.2 链接

```make
ct/_ctcheck: ct/_ctcheck.o ct/ct.o $(OFILES) $(TOFILES)
```

最终二进制包含三部分：
- `ct/ct.o` — 测试框架 runtime（`main`、fork/wait/report、基准计时）。
- `$(OFILES)` — beanstalkd 的全部业务代码（`prot.o`, `serv.o`, `heap.o`, `job.o`, `ms.o`, `tube.o`, `file.o` 等）。
- `$(TOFILES)` — 五个测试文件编译产物。

这意味着测试二进制**直接链接了生产代码**，可以调用任何内部函数，无需启动独立的服务进程（`testserv.c` 里的集成测试除外）。

### 1.3 运行

`ct/_ctcheck` 的 `main()` 逻辑（位于 `ct/ct.c`）：

1. 读取 `MAKEFLAGS` 中的 `--jobserver-fds` 令牌以确定并发度（支持 `make -j N check`）。
2. 对 `ctmaintest[]` 中的每个测试，`fork()` 一个子进程执行：
   - 子进程的 stdout/stderr 被重定向到 `tmpfile()`。
   - 每个子进程获得一个 `/tmp/ct.XXXXXX` 临时目录（通过 `mkdtemp`）。
   - 子进程执行测试函数；若 `fail` 标志被设置则 `abort()`（产生 `SIGABRT`）。
3. 父进程 `wait3()` 回收子进程，根据退出状态打印 `.`（通过）、`F`（assert 失败 / SIGABRT）或 `E`（其他错误/信号）。
4. 所有测试结束后，`report()` 打印失败/错误测试的输出日志，最终打印 `PASS` 或失败计数。
5. 若命令行参数为 `-b`（`make bench`），额外运行所有基准测试。

---

## 2. 各测试文件覆盖范围

### 2.1 `testserv.c` — 协议集成测试与 WAL 测试

**规模：** 最大、最重要的测试文件（~2095 行），包含约 40 个 `cttest_*` 和 12 个 `ctbench_*`。

**测试模式：** 每个测试在子进程中 `fork` 出一个**真实的 beanstalkd 服务器实例**（调用 `prot_init()` → `srv_acquire_wal()` → `srvserve()`），然后通过 TCP（`mustdiallocal`）或 Unix domain socket（`mustdialunix`）连接并发送文本协议命令，用 `ckresp` / `ckrespsub` 校验响应。

**覆盖的行为域：**

| 分类 | 测试函数 | 覆盖行为 |
|------|---------|---------|
| **命令解析** | `unknown_command`, `too_long_commandline` | 未知命令返回 `UNKNOWN_COMMAND`；超长命令行返回 `BAD_FORMAT` 且后续命令不受影响 |
| **put 命令** | `put_in_drain`, `too_big`, `job_size_invalid`, `job_size_max_plus_1`, `negative_delay`, `garbage_priority`, `negative_priority`, `max_priority`, `too_big_priority`, `small_delay`, `zero_delay` | drain 模式下拒绝写入；`JOB_TOO_BIG` / `BAD_FORMAT` 边界；priority/delay/ttr 的数值校验与溢出 |
| **peek 命令** | `peek_ok`, `peek_not_found`, `peek_bad_format`, `peek_delayed`, `peek_buried_kick` | 按 ID peek、peek-delayed、peek-buried；UINT64_MAX 边界；非数字输入 |
| **reserve 系列** | `reserve_with_timeout_2conns`, `reserve_ttr_deadline_soon`, `reserve_job_ttr_deadline_soon`, `reserve_job_already_reserved`, `reserve_job_ready`, `reserve_job_delayed`, `reserve_job_buried` | 多连接等待、TTR deadline-soon 语义、`reserve-job` 对各状态 job 的行为 |
| **delete** | `delete_ready`, `delete_reserved_by_other`, `delete_bad_format` | 删除各状态 job 的权限、UINT64 溢出 |
| **release** | `release_bad_format`, `release_not_found` | release 命令参数校验 |
| **touch / bury / kick-job** | `touch_bad_format`, `touch_not_found`, `bury_bad_format`, `kickjob_bad_format`, `kickjob_buried`, `kickjob_delayed` | 参数校验 + 状态转换 |
| **连接生命周期** | `close_releases_job`, `quit_releases_job` | 连接关闭或 quit 时释放 reserved job |
| **tube 管理** | `multi_tube`, `pause`, `unpause_tube`, `list_tube`, `use_tube_long`, `underscore`, `longest_command` | 多 tube 路由、pause-tube（含 0 秒解除）、list-tubes / list-tube-used / list-tubes-watched、tube 名长度限制（200 字符） |
| **stats** | `omit_time_left`, `statsjob_ck_format`, `stats_tube`, `ttrlarge`, `ttr_small` | `stats-job` / `stats-tube` 各字段正确性 |
| **delayed → ready** | `delayed_to_ready` | delay 到期后 job 自动从 delayed 变为 ready（`usleep` 1.01 秒验证） |
| **WAL / binlog** | `binlog_empty_exit`, `binlog_bury`, `binlog_basic`, `binlog_size_limit`, `binlog_allocation`, `binlog_read`, `binlog_disk_full`, `binlog_disk_full_delete`, `binlog_v5` | WAL 启停、重启后数据恢复、文件大小限制、磁盘满（通过 `wrapfalloc` 注入 ENOSPC）、与旧版本 (1.4.6) binlog 格式的兼容性 |
| **Unix socket** | `peek_ok_unix`, `unix_auto_removal` | Unix domain socket 连接、socket 文件自动清理 |
| **基准测试** | `ctbench_put_delete_*` (12 个变体) | 不同 payload 大小 (8B / 1KB / 8KB / 80KB) × 不同 WAL 配置（无 WAL / 有 WAL + 不同 fsync 间隔）下的 put+delete 吞吐量 |

### 2.2 `testheap.c` — 优先堆（`heap.c`）单元测试

**覆盖行为：**

| 测试函数 | 行为 |
|---------|------|
| `heap_insert_one` | 插入单个元素后堆长度为 1，`heap_index` 正确 |
| `heap_insert_and_remove_one` | 插入后移除，验证返回指针一致且堆变空 |
| `heap_priority` | 三个不同优先级 (1, 2, 3) 的 job 按乱序插入，按优先级顺序取出 |
| `heap_fifo_property` | 三个相同优先级的 job 保持 FIFO 顺序（先入先出） |
| `heap_many_jobs` | 20 个随机优先级 job 插入后，按序取出验证单调递增 |
| `heap_remove_k` | 50 轮 × 50 个随机 job：从中间位置移除一个元素后，剩余元素仍构成合法堆 |
| `ctbench_heap_insert` | 堆插入吞吐量基准 |
| `ctbench_heap_remove` | 堆移除吞吐量基准 |

### 2.3 `testjobs.c` — Job 生命周期与哈希表单元测试

**覆盖行为：**

| 测试函数 | 行为 |
|---------|------|
| `job_creation` | `make_job` 创建的 job 优先级字段正确 |
| `job_cmp_pris` | `job_pri_less` 按优先级比较（低优先级值 < 高优先级值） |
| `job_cmp_ids` | 同优先级时按 ID 排序（ID 左移 49 位后比较） |
| `job_large_pris` | 优先级使用 `uint` 语义：-5 被解释为大无符号数 |
| `job_hash_free` | `job_free` 后 `job_find` 返回 NULL |
| `job_hash_free_next` | 哈希链表中释放后继节点后，前驱的 `ht_next` 被正确置 NULL |
| `job_all_jobs_used` | `get_all_jobs_used()` 正确跟踪活跃 job 计数（含 `allocate_job` 预分配池） |
| `job_100_000_jobs` | 创建并释放 10 万个 job，验证内存管理无泄漏 |
| `ctbench_job_make` | job 创建吞吐量基准 |
| `ctbench_job_free` | job 释放吞吐量基准 |

### 2.4 `testms.c` — 多重集（`ms.c`）单元测试

Ms 是 beanstalkd 内部用于 tube 的 watch 列表、等待消费者列表等的通用指针集合。

| 测试函数 | 行为 |
|---------|------|
| `ms_append` | 追加后 `len` 正确递增，`ms_clear` 后归零 |
| `ms_remove` | 移除存在的元素返回 true；移除不存在/已移除的元素返回 false |
| `ms_contains` | 查找已添加元素返回 true；未添加元素返回 false |
| `ms_clear_empty` | 空集合上调用 clear 不会崩溃 |
| `ms_take` | 从头部取出元素（FIFO），空时返回 NULL |
| `ms_take_sequence` | 验证 take 的顺序：前 N-1 个按插入顺序，最后一个以 swap-remove 方式被提前取出（即 `[1,2,3,4,5,6]` → take 序列为 `1,2,3,6,5,4`） |

> `ms_take` 的实现采用 swap-with-last 优化，因此 take 序列并非严格 FIFO——这是已知的性能折中，测试明确验证了此行为。

### 2.5 `testutil.c` — 工具函数与命令行参数解析测试

| 测试函数 | 行为 |
|---------|------|
| `allocf` | `fmtalloc` 的 printf 格式化分配 |
| `opt_none` | 无参数时的全部默认值（port、addr、job_data_size_limit、WAL 配置等） |
| `optminus` | 参数 `"-"` 触发 `exit()`（通过 `atexit` 验证） |
| `optp` | `-p1234` 设置端口 |
| `optl` / `optlseparate` | `-llocalhost` 和 `-l localhost` 两种形式设置监听地址 |
| `optz` / `optz_more_than_max` | `-z` 设置 job 数据大小上限，超过 1GB 时截断 |
| `opts` | `-s` 设置 WAL 文件大小 |
| `optf` / `optF` | `-f` 设置 fsync 间隔；`-F` 禁用 fsync |
| `optu` | `-u` 设置运行用户 |
| `optb` | `-b` 设置 binlog 目录并启用 WAL |
| `optV` / `optV_V` / `optVVV` / `optVFVu` | `-V` 累加 verbose 级别；多标志组合（`-VFVukr`）正确解析 |

---

## 3. 解释性代码阅读任务中如何使用测试做验证

### 3.1 用测试定位"某个行为到底在哪里实现"

当你阅读源码并想确认"协议命令 X 的处理逻辑在哪个函数"时：

1. 在 `testserv.c` 中搜索对应的 `cttest_*` 函数（如 `cttest_peek_delayed`）。
2. 该测试发送的协议命令序列就是触发该行为的输入。
3. 在 `prot.c` 中搜索测试期望的响应字符串（如 `"FOUND"` / `"NOT_FOUND"`），即可定位到处理分支。

### 3.2 用测试验证对代码行为的理解

当你读了一段代码并形成了"这段代码在 X 条件下会产生 Y 行为"的假设时：

1. **寻找已有测试：** 在五个 `test*.c` 文件中搜索相关函数或状态名。如果已有测试覆盖，阅读测试即可确认你的理解。
2. **新增临时测试验证假设：** 在对应 `test*.c` 中添加一个 `cttest_your_hypothesis()` 函数，写入你认为会通过的 `assert` / `assertf`，然后运行 `make check`。
   - 若测试通过 → 你的理解与代码实际行为一致。
   - 若测试失败 → 输出中的 `F` 和 stderr 会指出哪个断言不符，帮你修正理解。
3. **注意：** 新增的测试函数必须以 `cttest_` 或 `ctbench_` 开头，否则 `ct/gen` 不会扫描到它。

### 3.3 集成测试（testserv.c）的特殊注意事项

- **每个测试自动 fork 一个干净的服务器实例。** `SERVER()` 宏展开后完成 socket 创建 + fork + 子进程进入 `srvserve()` 事件循环。你不需要手动管理服务器的生命周期。
- **全局状态污染：** `testserv.c` 中的测试直接修改全局变量（如 `srv.wal.dir`, `srv.wal.use`, `job_data_size_limit`, `falloc`）。由于每个测试在独立进程中运行（ct 框架 fork），这不会影响其他测试。但如果你在**同一测试函数**中启动多个 `SERVER()`，需要像 `cttest_binlog_*` 系列那样手动调用 `kill_srvpid()` 清理前一个实例。
- **时间敏感测试：** `cttest_pause`、`cttest_delayed_to_ready`、`cttest_reserve_ttr_deadline_soon` 等测试依赖 `usleep` 和 `nanoseconds()` 来验证时间行为。在负载高的 CI 环境中可能偶发失败——这是已知限制，不代表代码有 bug。
- **超时控制：** 全局变量 `timeout`（默认 5 秒）控制 `readline` 等待服务器响应的上限。如果你的测试预期等待更久（如长时间 reserve-with-timeout），需要在测试函数内修改 `timeout` 值（参见 `cttest_reserve_with_timeout_2conns`）。

### 3.4 单元测试的快速验证模式

对于 `testheap.c`、`testjobs.c`、`testms.c`、`testutil.c` 中的纯逻辑测试：

- 不需要网络、不需要 fork 服务器，执行速度极快。
- 如果你修改了 `heap.c`、`job.c`、`ms.c`、`serv.c`（optparse）中的任何函数，优先在对应单元测试文件中添加边界用例。
- 运行 `make check` 即可验证，无需启动任何服务。

### 3.5 基准测试的使用

运行 `make bench` 会先执行所有测试，然后执行所有 `ctbench_*` 函数。框架会自动调整迭代次数使每个基准运行约 1 秒，然后报告 ns/op 和 MB/s（如果设置了 `ctsetbytes`）。

基准测试适用于：
- 比较修改前后的性能差异（如 `heap.c` 的 insert/remove、`prot.c` 的 put/delete 吞吐）。
- 评估 WAL 配置对写入性能的影响（`ctbench_put_delete_wal_*` 系列）。

---

## 4. 快速参考

| 操作 | 命令 |
|------|------|
| 运行全部测试 | `make check` |
| 运行测试 + 基准 | `make bench` |
| 强制重建测试注册表 | `make clean && make check` |
| 并行运行测试 | `make -j4 check` |
| 新增测试函数 | 在 `test*.c` 中添加 `void cttest_name(void) { ... }`，然后 `make check` |
| 新增基准函数 | 在 `test*.c` 中添加 `void ctbench_name(int n) { ... }`，然后 `make bench` |
