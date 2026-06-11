# Memcached 认证代码说明（面向 auth 失败排查）

本文档说明 memcached 的两套认证机制：ASCII 协议的 `-Y authfile` 路径与 Binary 协议的 SASL 路径。重点覆盖认证状态保存位置、失败返回值，以及影响认证行为的 configure/test 条件。

---

## 1. 两套认证路径概览

| 维度 | ASCII authfile (`-Y`) | Binary SASL (`-S`) |
|---|---|---|
| 协议 | ASCII | Binary |
| 启用方式 | 启动参数 `-Y <file>` | 启动参数 `-S`（需编译时 `--enable-sasl`） |
| 凭证来源 | 明文文件 `user:password`，每行一条 | Cyrus SASL（sasldb、PAM 等，取决于 SASL 配置） |
| 状态字段 | `conn->authenticated` (bool) | `conn->authenticated` (bool) + `conn->sasl_conn` |
| 处理函数 | `try_read_command_asciiauth()` (proto_text.c) | `process_bin_sasl_auth()` / `process_bin_complete_sasl_auth()` (proto_bin.c) |
| 最大条目 | `MAX_ENTRIES = 8` (authfile.c:19) | 由 SASL 后端决定 |

**互斥约束**（memcached.c:5740-5761）：
- `-S` 要求 `binding_protocol == binary_prot`，不允许 ASCII 或 auto-negotiate。
- `-Y` 要求 `binding_protocol == ascii_prot`。
- 两者都禁止 UDP（`-U 0`）。
- 同时使用 `-S` 和 `-Y` 会因协议冲突而无法启动。

---

## 2. ASCII authfile 路径（`-Y`）

### 2.1 文件加载：`authfile_load()` (authfile.c:33)

启动时在 `main()` (memcached.c:5901) 调用一次。也可被后续 reload 触发。

**加载流程**：
1. `fopen(file, "r")` — 失败返回 `AUTHFILE_OPENFAIL`
2. `fstat(fileno)` — 失败返回 `AUTHFILE_STATFAIL`
3. `calloc(1, st_size + 2)` 分配缓冲区
4. 逐行 `fgets()` 解析，格式要求 `user:password`，以 `:` 分隔
5. 换行符 `\n`、`\r`、`\0` 均视为密码终止符
6. 最多加载 `MAX_ENTRIES (8)` 条，超出静默截断（authfile.c:94 有 FIXME）
7. 加载成功后加 `pthread_mutex_lock`，替换全局 `main_auth_entries[]` 和 `main_auth_data`

**返回值枚举** (authfile.h:4)：

| 值 | 含义 | 启动时后果 |
|---|---|---|
| `AUTHFILE_OK` (0) | 成功 | 正常启动 |
| `AUTHFILE_OOM` (1) | 内存不足 | `exit(EXIT_FAILURE)` |
| `AUTHFILE_STATFAIL` (2) | fstat 失败 | `exit(EXIT_FAILURE)` |
| `AUTHFILE_OPENFAIL` (3) | fopen 失败 | `exit(EXIT_FAILURE)` |
| `AUTHFILE_MALFORMED` (4) | 某行无 `:` 分隔符 | `exit(EXIT_FAILURE)` |

**常见排查点**：
- 文件无尾部换行：最后一行密码的最后一个字符会被截掉（authfile.c:55-56 注释说明了这个问题）。`t/ascii-auth2.t` 专门测试了这种场景（`t/authfile2` 只有一行 `foo:bar` 且无 `\n`，此时 fgets 仍然可以工作因为分配了 `st_size + 2`）。
- 超过 8 条：静默丢弃，不会报错。
- 行内有 null 字节：被视为 malformed。
- `MAX_ENTRY_LEN = 256`：单行超过 256 字节会被截断解析，可能导致 malformed。

### 2.2 认证检查：`authfile_check()` (authfile.c:123)

```c
int authfile_check(const char *user, unsigned int ulen,
                   const char *pass, unsigned int plen)
```

- 遍历 `main_auth_entries[0..entry_cnt-1]`
- 先比长度（`ulen == e->ulen && plen == e->plen`），再用 `safe_memcmp()` 做时间恒定比较
- 返回 `1` 表示匹配，`0` 表示不匹配

### 2.3 协议交互流程 (proto_text.c:227)

客户端发送格式：
```
set <any_key> 0 0 <N>\r\n
<user> <pass>\r\n
```

**处理步骤**（`try_read_command_asciiauth()`）：

1. **解析 set 头**（line 234-295）：
   - 找 `\n`，1KB 内无换行且 `rbytes > 2048` 则关连接
   - 要求至少 5 个 token 且第一个是 `set`
   - 第 5 个 token 必须是数字（payload 长度 `size`）
   - `size > MAX_AUTH_REQ_LEN (16384)` → 返回 `CLIENT_ERROR auth token too long`
   - 解析异常 → 返回 `CLIENT_ERROR unauthenticated`（line 275）

2. **读取 payload**（line 297-314）：
   - 等待 `size + 2` 字节（含 `\r\n`）
   - 必须以 `\r\n` 结尾，否则返回 `CLIENT_ERROR bad command line termination`

3. **解析 user/pass**（line 324-345）：
   - 用 `memchr(' ')` 找空格分隔 user 和 pass
   - 无空格 → `CLIENT_ERROR bad authentication token format`
   - 调用 `authfile_check(cont, mid-cont, mid+1, rlbytes-2-(mid+1-cont))`
   - **成功**：返回 `STORED`，设置 `c->authenticated = true`，将 `c->try_read_command` 切换为 `try_read_command_ascii`
   - **失败**：返回 `CLIENT_ERROR authentication failure`，递增 `auth_cmds` + `auth_errors`

### 2.4 认证成功后的状态切换

认证成功的关键副作用（proto_text.c:334-335）：
```c
c->authenticated = true;
c->try_read_command = try_read_command_ascii;
```

函数指针从 `try_read_command_asciiauth` 变为 `try_read_command_ascii`，后续所有命令不再经过认证检查。认证状态绑定在单个 `conn` 上，不同连接独立。

### 2.5 未认证时的拦截

当 `settings.auth_file != NULL` 时，新连接的 `c->try_read_command` 被设为 `try_read_command_asciiauth`（memcached.c:750），所有命令都先进入认证解析器。只有 `set` 格式的认证请求被处理，其他任何命令都会被当作格式错误返回 `CLIENT_ERROR unauthenticated`。

---

## 3. Binary SASL 路径（`-S`）

### 3.1 初始化：`init_sasl()` (sasl_defs.c:192)

启动时调用 `sasl_server_init(sasl_callbacks, "memcached")`。

**回调注册** (sasl_defs.c:174-190)：

| 回调 | 条件 | 作用 |
|---|---|---|
| `SASL_CB_SERVER_USERDB_CHECKPASS` | `--enable-sasl-pwdb` 且 `MEMCACHED_SASL_PWDB` 环境变量已设 | 明文密码验证（读取 pwdb 文件） |
| `SASL_CB_LOG` | 始终注册 | 日志输出，受 `settings.verbose` 控制 |
| `SASL_CB_GETCONF` / `SASL_CB_GETCONFPATH` | 编译时检测 | 定位 SASL 配置文件 |

**SASL 配置文件搜索路径** (sasl_defs.c:14-36)：
1. 环境变量 `SASL_CONF_PATH`
2. `/etc/sasl/memcached.conf`
3. `/etc/sasl2/memcached.conf`

**pwdb 模式**（`ENABLE_SASL_PWDB`）：
- 环境变量 `MEMCACHED_SASL_PWDB` 指定密码文件路径
- 未设置时，`sasl_callbacks[0].id` 被改为 `SASL_CB_LIST_END`，禁用 checkpass 回调（sasl_defs.c:201-202）
- 文件格式与 authfile 相同：`user:password`
- 验证函数 `sasl_server_userdb_checkpass()` (sasl_defs.c:47) 逐行扫描，使用 `safe_memcmp()`

### 3.2 连接级 SASL 初始化：`init_sasl_conn()` (proto_bin.c:680)

每个连接首次需要 SASL 时调用：
- `sasl_server_new("memcached", NULL, hostname, NULL, NULL, NULL, 0, &c->sasl_conn)`
- 失败时 `c->sasl_conn = NULL`（verbose 模式会打印到 stderr）
- 设置 `c->authenticated = false`

### 3.3 机制列表：`bin_list_sasl_mechs()` (proto_bin.c:703)

- 命令 `SASL_LIST_MECHS` (0x20)
- `settings.sasl == false` → 返回 `PROTOCOL_BINARY_RESPONSE_UNKNOWN_COMMAND`
- 调用 `sasl_listmech()` 获取可用机制，空格分隔返回
- `sasl_listmech` 失败 → 返回 `PROTOCOL_BINARY_RESPONSE_AUTH_ERROR`

### 3.4 认证流程

**Step 1：`process_bin_sasl_auth()`** (proto_bin.c:732)
- 命令 `SASL_AUTH` (0x21) 或 `SASL_STEP` (0x22)
- `settings.sasl == false` → 返回 `UNKNOWN_COMMAND`
- 机制名长度 > `MAX_SASL_MECH_LEN` → 返回 `EVAL`，进入 `conn_swallow`
- 分配 item 存放 challenge 数据，进入 `conn_nread`，substate = `bin_reading_sasl_auth_data`

**Step 2：`process_bin_complete_sasl_auth()`** (proto_bin.c:774)
- 调用 `init_sasl_conn()` 确保 `sasl_conn` 存在
- 根据命令分支：
  - `SASL_AUTH` → `sasl_server_start(conn, mech, challenge, vlen, &out, &outlen)`
    - `c->sasl_started = (result == SASL_OK || result == SASL_CONTINUE)`
  - `SASL_STEP` → 若 `!c->sasl_started` 则跳过（result 保持 -1），否则 `sasl_server_step()`

**SASL 返回值处理** (proto_bin.c:842-866)：

| SASL 返回值 | 服务端响应 | `c->authenticated` | 统计 |
|---|---|---|---|
| `SASL_OK` | `write_bin_response("Authenticated")` | `true` | `auth_cmds++` |
| `SASL_CONTINUE` | `PROTOCOL_BINARY_RESPONSE_AUTH_CONTINUE` + 服务器 challenge | 保持 `false` | 无计数变化 |
| 其他（含 -1） | `PROTOCOL_BINARY_RESPONSE_AUTH_ERROR` (0x20) | 保持 `false` | `auth_cmds++`, `auth_errors++` |

### 3.5 认证状态检查：`authenticated()` (proto_bin.c:869)

每次 dispatch binary 命令前调用（proto_bin.c:914）：

```c
if (settings.sasl && !authenticated(c)) {
    write_bin_error(c, PROTOCOL_BINARY_RESPONSE_AUTH_ERROR, NULL, 0);
    c->close_after_write = true;
    return;
}
```

**白名单命令**（不需要认证即可执行）：
- `SASL_LIST_MECHS` (0x20)
- `SASL_AUTH` (0x21)
- `SASL_STEP` (0x22)
- `VERSION` (0x0B)

其他所有命令在未认证时返回 `PROTOCOL_BINARY_RESPONSE_AUTH_ERROR` (0x20) 并设置 `close_after_write = true`（连接在响应后关闭）。

### 3.6 Binary 连接的认证状态初始化

与 ASCII 不同，binary 连接始终将 `c->authenticated` 设为 `false`（memcached.c:755），无论 `settings.sasl` 是否开启。SASL 检查仅在 `settings.sasl == true` 时生效（proto_bin.c:914 的条件判断）。

---

## 4. 认证状态存储位置

| 字段 | 类型 | 位置 | 说明 |
|---|---|---|---|
| `c->authenticated` | `bool` | conn 结构体 | 核心状态，每连接独立 |
| `c->sasl_conn` | `sasl_conn_t*` | conn 结构体 | SASL 连接句柄（仅 binary） |
| `c->sasl_started` | `bool` | conn 结构体 | SASL 多步握手标记；ASCII 路径复用此字段标记"正在等待 payload" |
| `c->try_read_command` | 函数指针 | conn 结构体 | ASCII 认证成功后从 `asciiauth` 切到 `ascii` |
| `main_auth_entries[]` | 全局数组 | authfile.c | 最多 8 条 authfile 凭证 |
| `main_auth_data` | 全局指针 | authfile.c | 原始文件数据（用于释放） |
| `entry_cnt` | 全局 int | authfile.c | 已加载条目数 |

**线程安全**：authfile 的全局数据受 `pthread_mutex_t lock` 保护（authfile.c:31），`authfile_check()` 每次调用都加锁。

---

## 5. 失败时返回的错误

### 5.1 ASCII 协议

| 场景 | 返回文本 | 代码位置 |
|---|---|---|
| 未认证执行任何命令 | `CLIENT_ERROR unauthenticated` | proto_text.c:275 |
| payload 超过 16384 字节 | `CLIENT_ERROR auth token too long` | proto_text.c:286 |
| payload 不以 `\r\n` 结尾 | `CLIENT_ERROR bad command line termination` | proto_text.c:320 |
| payload 无空格分隔 | `CLIENT_ERROR bad authentication token format` | proto_text.c:328 |
| user/pass 不匹配 | `CLIENT_ERROR authentication failure` | proto_text.c:340 |
| set 头解析失败（token 数不够/不是 set） | `CLIENT_ERROR unauthenticated` | proto_text.c:275 |

### 5.2 Binary 协议

| 场景 | 响应码 | 说明 |
|---|---|---|
| 未认证执行非白名单命令 | `0x20` (AUTH_ERROR) | 连接随后关闭 |
| SASL 验证失败 | `0x20` (AUTH_ERROR) | `auth_errors++` |
| SASL 未编译时发送 `-S` | `UNKNOWN_COMMAND` | 启动直接退出 |
| SASL 禁用时发 SASL 命令 | `UNKNOWN_COMMAND` | |
| `sasl_server_new` 失败 | 后续 AUTH_ERROR | `sasl_conn = NULL` |
| 机制名过长 | `0x04` (EVAL) | `conn_swallow` |
| 机制不支持 | `0x04` (EVAL) | SASL 返回 BAD mech |
| item 分配失败 | `0x82` (ENOMEM) | |
| SASL_CONTINUE（多步握手） | `0x84` (AUTH_CONTINUE) | 正常中间态，不算失败 |

---

## 6. 统计指标

通过 `stats` 命令可查看（memcached.c:1833-1834）：

| 指标 | 类型 | 含义 |
|---|---|---|
| `auth_cmds` | 64u | 认证命令总次数（含成功和失败） |
| `auth_errors` | 64u | 认证失败次数 |

通过 `stats settings` 可查看认证配置（memcached.c:1927-1928）：
- `auth_enabled_sasl`: `yes` / `no`
- `auth_enabled_ascii`: authfile 路径或 `no`

---

## 7. 影响认证行为的 configure / test 条件

### 7.1 编译选项

| configure 选项 | 宏 | 影响 |
|---|---|---|
| `--enable-sasl` | `ENABLE_SASL` | 启用 SASL 支持；未启用时 `-S` 启动报错 "not built with SASL support" (memcached.c:5169) |
| `--enable-sasl-pwdb` | `ENABLE_SASL_PWDB` | 启用明文密码数据库回调 `SASL_CB_SERVER_USERDB_CHECKPASS`；隐含启用 `--enable-sasl` |
| `HAVE_SASL_CB_GETCONF` | 由 configure 检测 | 注册 `SASL_CB_GETCONF` 回调，搜索 `/etc/sasl/memcached.conf` |
| `HAVE_SASL_CB_GETCONFPATH` | 由 configure 检测 | 注册 `SASL_CB_GETCONFPATH` 回调，搜索 `/etc/sasl/memcached.conf/` 目录 |

### 7.2 运行时环境变量

| 变量 | 影响 |
|---|---|
| `SASL_CONF_PATH` | 覆盖 SASL 配置文件搜索路径（sasl_defs.c:104） |
| `MEMCACHED_SASL_PWDB` | 指定 pwdb 密码文件路径；未设置则禁用 `SERVER_USERDB_CHECKPASS` 回调 |

### 7.3 测试条件

| 测试文件 | 条件 | 说明 |
|---|---|---|
| `t/ascii-auth.t` | 始终运行 | 使用 `t/authfile`（两行：`foo:bar`、`baaaz:quux`），测试多连接、多凭证 |
| `t/ascii-auth2.t` | 始终运行 | 使用 `t/authfile2`（一行 `foo:bar` 无尾部换行），测试无换行边界 |
| `t/binary-sasl.t` | 需 `supports_sasl()` 返回 true **且** 环境变量 `RUN_SASL_TESTS` 已设置 | 否则 `skip_all`。测试需要系统安装 `saslpasswd2` 工具，会在 `/tmp/test-memcached.sasldb` 创建临时密码库 |

**`supports_sasl()` 判定** (t/lib/MemcachedTest.pm:206)：运行 `memcached -h` 并检查输出是否包含 `sasl`（大小写不敏感）。如果编译时未启用 SASL，`-h` 输出中不会有 `-S` 选项。

**binary-sasl.t 测试配置**：
- `SASL_CONF_PATH` 设为 `$pwd/t/sasl`
- `t/sasl/memcached.conf` 内容：`mech_list: plain cram-md5`、`log_level: 5`、`sasldb_path: /tmp/test-memcached.sasldb`
- 启动参数：`-B binary -U 0 -S -l 127.0.0.1`
- 使用 `saslpasswd2 -a memcached -u memcached.realm -c -p testuser` 创建测试用户，密码 `testpass`

---

## 8. 排查清单

排查 auth 失败时按顺序检查：

### ASCII authfile (`-Y`) 失败

1. **启动失败**：检查 authfile 路径是否正确（`AUTHFILE_OPENFAIL`）、格式是否为 `user:password`（`AUTHFILE_MALFORMED`）
2. **文件无尾部换行**：确认文件最后一行以 `\n` 结尾，否则密码可能被截断
3. **超过 8 条**：authfile 最多 8 条，多余的静默丢弃
4. **单行超过 256 字节**：解析可能异常
5. **客户端格式**：必须是 `set <key> 0 0 <len>\r\n<user> <pass>\r\n`，注意空格分隔和 `\r\n` 终止
6. **stats 确认**：`stats` 看 `auth_cmds` / `auth_errors` 是否在增长

### Binary SASL (`-S`) 失败

1. **编译确认**：`memcached -h` 是否显示 `-S` 选项
2. **SASL 配置文件**：`SASL_CONF_PATH` 或 `/etc/sasl/memcached.conf` 是否存在
3. **sasldb**：如果用 sasldb 后端，`saslpasswd2` 是否已创建用户
4. **pwdb 模式**：`MEMCACHED_SASL_PWDB` 是否已设置，文件格式是否正确
5. **机制匹配**：客户端请求的 mech 是否在 `SASL_LIST_MECHS` 返回的列表中
6. **verbose 日志**：`-v` 或 `-vv` 可输出 SASL 详细日志（sasl result code、mech 名、sasl 内部日志）
7. **stats 确认**：`stats` 看 `auth_cmds` / `auth_errors`
