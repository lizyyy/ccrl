# Tube 管理维护者说明

本文档解释 beanstalkd 中 `use`、`watch`、`ignore` 三条命令如何操作连接与 tube 的
内部状态，默认 tube 怎样建立，tube 何时被自动释放，以及为何不能 ignore 最后一个
watched tube。所有论述均引用源码和协议文档。

---

## 1. 核心数据结构

### 1.1 Tube (`dat.h:244-261`, `tube.c`)

```c
struct Tube {
    uint refs;                          // 引用计数
    char name[MAX_TUBE_NAME_LEN];       // tube 名称 (最长 200 + NUL)
    Heap ready;                         // ready 状态 job 的最小堆
    Heap delay;                         // delay 状态 job 的最小堆
    Ms waiting_conns;                   // 当前正在 reserve 此 tube 的连接
    uint using_ct;                      // 正在 use 此 tube 的连接数
    uint watching_ct;                   // 正在 watch 此 tube 的连接数
    int64 pause;                        // 暂停时长 (nsec), 0 = 未暂停
    int64 unpause_at;                   // 解除暂停的时间戳
    Job buried;                         // buried job 循环链表头
};
```

`refs` 是 tube 的生命线——只有引用计数归零时 tube 才会被释放 (`tube.c:44-56`)。

### 1.2 Conn (`dat.h:369-409`)

```c
struct Conn {
    ...
    Tube   *use;       // 当前 used tube (生产者投递目标)
    ...
    Ms     watch;      // 当前 watched tube 集合 (消费者 reserve 来源)
    ...
};
```

每个连接同时持有两类 tube 引用：
- **`c->use`**：单一指针，指向当前正在使用的 tube。
- **`c->watch`**：一个 `Ms`（multiset），包含所有正在 watch 的 tube。

### 1.3 TUBE_ASSIGN 宏 (`dat.h:331`)

```c
#define TUBE_ASSIGN(a,b) (tube_dref(a), (a) = (b), tube_iref(a))
```

安全的 tube 指针赋值：先递减旧 tube 的引用计数，再赋值，最后递增新 tube 的引用
计数。即使 `a` 和 `b` 指向同一 tube，操作顺序也保证不会先释放再使用。

### 1.4 全局 tube 列表 (`dat.h:324`, `tube.c:6`)

```c
extern struct Ms tubes;   // dat.h:324
struct Ms tubes;          // tube.c:6 — 定义
```

全局 `tubes` multiset 存放所有已创建的 tube，但其中的引用是 **弱引用**——不增加
refcount：

```c
// tube.c:75-76
/* We want this global tube list to behave like "weak" refs, so don't
 * increment the ref count. */
r = ms_append(&tubes, t);
```

这意味着全局列表本身不阻止 tube 被释放。当 tube 的 `refs` 降为 0 时，`tube_free`
会先把自己从全局列表中移除 (`tube.c:37`)，再释放内存。

---

## 2. 默认 tube 的建立

### 2.1 服务启动：创建 "default" tube

```c
// prot.c:2294-2296  (prot_init)
ms_init(&tubes, NULL, NULL);
TUBE_ASSIGN(default_tube, tube_find_or_make("default"));
```

1. `tube_find_or_make("default")` → `make_and_insert_tube("default")` 分配一个
   新 Tube，`refs = 0`（`zalloc` 零填充），加入全局 `tubes` 列表（弱引用，不增
   refs）。
2. `TUBE_ASSIGN(default_tube, ...)` 执行 `tube_dref(default_tube)`（初始为 NULL，
   无操作），赋值，然后 `tube_iref` → **`refs` 变为 1**。

此时全局变量 `default_tube` 持有唯一的一个强引用。

### 2.2 新连接建立：同时 use 和 watch "default"

```c
// prot.c:2239  (h_accept)
Conn *c = make_conn(cfd, STATE_WANT_COMMAND, default_tube, default_tube);
```

在 `make_conn` 内部 (`conn.c:34-66`)：

```c
// conn.c:43-51
ms_init(&c->watch, (ms_event_fn) on_watch, (ms_event_fn) on_ignore);
if (!ms_append(&c->watch, watch)) { ... }   // 触发 on_watch
TUBE_ASSIGN(c->use, use);                    // +1 引用
use->using_ct++;
```

对 default tube 来说，一次 `make_conn` 产生 **两个** 新引用：

| 操作 | refcount 变化 | 机制 |
|---|---|---|
| `ms_append(&c->watch, watch)` | +1 | 触发 `on_watch` → `tube_iref` (`conn.c:17-23`) |
| `TUBE_ASSIGN(c->use, use)` | +1 | 宏展开 → `tube_iref` (`dat.h:331`) |

因此第一个连接建立后 default tube 的 `refs = 3`（1 来自全局变量 + 2 来自连接）。

### 2.3 协议文档约定

> *When a client connects, its watch list initially consists of just the tube
> named "default". If it submits jobs without having sent a "use" command, they
> will go into the tube named "default".*
> — `doc/protocol.txt:113-114`

---

## 3. `use` 命令：切换生产者的目标 tube

### 3.1 协议

> *The "use" command is for producers. Subsequent put commands will put jobs
> into the tube specified by this command. If no use command has been issued,
> jobs will be put into the tube named "default".*
> — `doc/protocol.txt:178-179`

```
use <tube>\r\n
```

响应：`USING <tube>\r\n`

### 3.2 实现 (`prot.c:1744-1764`)

```c
case OP_USE:
    name = c->cmd + CMD_USE_LEN;
    // 1. 校验 tube 名称
    if (!is_valid_tube(name, MAX_TUBE_NAME_LEN - 1)) {
        reply_msg(c, MSG_BAD_FORMAT);
        return;
    }

    // 2. 查找或创建目标 tube，获取临时引用
    TUBE_ASSIGN(t, tube_find_or_make(name));

    // 3. 切换 c->use
    c->use->using_ct--;                    // 旧 tube 的使用计数 -1
    TUBE_ASSIGN(c->use, t);                // 释放旧 tube 引用，获取新 tube 引用
    TUBE_ASSIGN(t, NULL);                  // 释放临时引用
    c->use->using_ct++;                    // 新 tube 的使用计数 +1

    reply_line(c, STATE_SEND_WORD, "USING %s\r\n", c->use->name);
```

### 3.3 状态变化

| 对象 | 变化 |
|---|---|
| 旧 tube `refs` | -1（`TUBE_ASSIGN(c->use, t)` 中 `tube_dref`） |
| 新 tube `refs` | +1（`TUBE_ASSIGN(c->use, t)` 中 `tube_iref`），然后 -1（释放临时引用 `t`），净变化 0 或 +1 取决于是否与旧 tube 相同 |
| 旧 tube `using_ct` | -1 |
| 新 tube `using_ct` | +1 |
| `c->use` 指针 | 指向新 tube |

**关键点**：`use` 只影响 `c->use` 指针和 `using_ct` 统计计数器，不修改 watch 列表。
如果旧 tube 因此 refcount 归零，它会被立即释放。

---

## 4. `watch` 命令：向消费者的 watch 列表添加 tube

### 4.1 协议

> *The "watch" command adds the named tube to the watch list for the current
> connection. If the named tube doesn't exist, it will be created.*
> — `doc/protocol.txt:347-348`

```
watch <tube>\r\n
```

响应：`WATCHING <count>\r\n`

### 4.2 实现 (`prot.c:1766-1789`)

```c
case OP_WATCH:
    name = c->cmd + CMD_WATCH_LEN;
    if (!is_valid_tube(name, MAX_TUBE_NAME_LEN - 1)) {
        reply_msg(c, MSG_BAD_FORMAT);
        return;
    }

    // 1. 查找或创建，获取临时引用
    TUBE_ASSIGN(t, tube_find_or_make(name));

    // 2. 幂等性检查：已在 watch 列表中就不重复添加
    r = 1;
    if (!ms_contains(&c->watch, t))
        r = ms_append(&c->watch, t);     // 触发 on_watch 回调

    // 3. 释放临时引用
    TUBE_ASSIGN(t, NULL);

    reply_line(c, STATE_SEND_WORD, "WATCHING %zu\r\n", c->watch.len);
```

### 4.3 on_watch 回调 (`conn.c:17-23`)

```c
static void
on_watch(Ms *a, Tube *t, size_t i)
{
    tube_iref(t);          // refs +1
    t->watching_ct++;      // 统计此 tube 被多少连接 watch
}
```

### 4.4 状态变化

| 对象 | 变化 |
|---|---|
| 新 tube `refs` | +1（`on_watch` 回调）；临时引用的 +1/-1 抵消 |
| 新 tube `watching_ct` | +1 |
| `c->watch.len` | +1（若为新 tube）或不变（若已存在） |

**幂等性**：如果连接已在 watch 该 tube（`ms_contains` 返回 true），命令是空操作，
仅返回当前 watch 数量。

---

## 5. `ignore` 命令：从 watch 列表移除 tube

### 5.1 协议

> *The "ignore" command is for consumers. It removes the named tube from the
> watch list for the current connection.*
> — `doc/protocol.txt:363-364`

```
ignore <tube>\r\n
```

响应：
- `WATCHING <count>\r\n` — 成功
- `NOT_IGNORED\r\n` — 试图 ignore 唯一的 watched tube

### 5.2 实现 (`prot.c:1791-1809`)

```c
case OP_IGNORE:
    name = c->cmd + CMD_IGNORE_LEN;
    if (!is_valid_tube(name, MAX_TUBE_NAME_LEN - 1)) {
        reply_msg(c, MSG_BAD_FORMAT);
        return;
    }

    // 1. 在连接的 watch 列表中查找
    t = tube_find(&c->watch, name);

    // 2. *** 最后一个 tube 保护 ***
    if (t && c->watch.len < 2) {
        reply_msg(c, MSG_NOT_IGNORED);
        return;
    }

    // 3. 移除（触发 on_ignore 回调）
    if (t)
        ms_remove(&c->watch, t);   // 可能释放 t

    t = NULL;
    reply_line(c, STATE_SEND_WORD, "WATCHING %zu\r\n", c->watch.len);
```

### 5.3 on_ignore 回调 (`conn.c:25-32`)

```c
static void
on_ignore(Ms *a, Tube *t, size_t i)
{
    t->watching_ct--;      // 统计 -1
    tube_dref(t);          // refs -1；若归零则 tube_free
}
```

### 5.4 状态变化

| 对象 | 变化 |
|---|---|
| 被 ignore 的 tube `refs` | -1（`on_ignore` 回调中的 `tube_dref`） |
| 被 ignore 的 tube `watching_ct` | -1 |
| `c->watch.len` | -1 |
| tube 本体 | 若 `refs` 降为 0，立即释放（`tube_free`） |

---

## 6. Tube 的自动释放

### 6.1 释放条件

Tube 在其引用计数 `refs` 降为 0 时被释放 (`tube.c:44-56`)：

```c
void tube_dref(Tube *t)
{
    if (!t) return;
    if (t->refs < 1) {
        twarnx("refs is zero for tube: %s", t->name);
        return;
    }
    --t->refs;
    if (t->refs < 1)
        tube_free(t);
}
```

### 6.2 释放过程 (`tube.c:34-42`)

```c
static void tube_free(Tube *t)
{
    ms_remove(&tubes, t);          // 从全局列表移除（弱引用，无 refcount 操作）
    free(t->ready.data);           // 释放 ready 堆的底层数组
    free(t->delay.data);           // 释放 delay 堆的底层数组
    ms_clear(&t->waiting_conns);   // 清空等待连接列表
    free(t);                       // 释放 Tube 结构体
}
```

### 6.3 引用来源汇总

一个 tube 的 `refs` 由以下来源累加：

| 引用来源 | 何时获得 | 何时失去 |
|---|---|---|
| 全局变量 `default_tube` | `prot_init()` 启动时 | 进程退出（不主动释放） |
| 某连接的 `c->use` | `use <tube>` 或连接建立 | `use <other>` 或 `connclose` |
| 某连接的 `c->watch` 中 | `watch <tube>` 或连接建立 | `ignore <tube>` 或 `connclose` |
| Job 的 `j->tube` 指针 | `put` 命令创建 job 时 | job 完成/删除时 |

注意：全局 `tubes` 列表中的引用是弱引用，不计入 `refs`。

### 6.4 连接关闭时的批量释放 (`conn.c:236-273`)

```c
void connclose(Conn *c)
{
    ...
    ms_clear(&c->watch);              // 逐个移除 watched tube，每次都触发 on_ignore
    c->use->using_ct--;
    TUBE_ASSIGN(c->use, NULL);        // 释放 used tube 的引用
    ...
    free(c);
}
```

`ms_clear` 循环调用 `ms_delete`，每移除一个 tube 就触发 `on_ignore` 回调
（`watching_ct--` + `tube_dref`）。如果某个 tube 因此 refcount 归零，它会在回调
链中被 `tube_free`。

### 6.5 典型释放场景

**场景**：连接 A 是唯一使用 tube "foo" 的客户端。

1. 连接 A 执行 `watch foo` → foo.refs +1
2. 连接 A 执行 `use foo` → foo.refs +1
3. 连接 A 断开 → `connclose` → `ms_clear` 触发 `on_ignore(foo)` → foo.refs -1；
   `TUBE_ASSIGN(c->use, NULL)` → foo.refs -1
4. foo.refs = 0 → `tube_free(foo)` → tube 从全局列表移除并释放

---

## 7. 为什么不能 ignore 最后一个 watched tube

### 7.1 代码中的保护 (`prot.c:1800-1803`)

```c
if (t && c->watch.len < 2) {
    reply_msg(c, MSG_NOT_IGNORED);
    return;
}
```

当连接只 watch 了 1 个 tube 时，服务器拒绝 ignore 请求并返回 `NOT_IGNORED`。

### 7.2 设计原因

`reserve` 命令（包括带超时的 `reserve-with-timeout`）通过遍历 `c->watch` 中的
tube 来查找可用 job (`conn.c:208-217`)：

```c
int conn_ready(Conn *c)
{
    size_t i;
    for (i = 0; i < c->watch.len; i++) {
        if (((Tube *) c->watch.items[i])->ready.len)
            return 1;
    }
    return 0;
}
```

如果允许 watch 列表为空，连接将永远无法接收任何 job——`conn_ready` 永远返回 0，
`reserve` 将无限阻塞（或超时返回 `TIMED_OUT`）。这样的连接白白占用服务器资源。

协议文档也明确规定了这种行为：

> *"NOT_IGNORED\r\n" if the client attempts to ignore the only tube in its
> watch list.*
> — `doc/protocol.txt:374-375`

### 7.3 边界情况

- 如果 `ignore` 的 tube 不在 watch 列表中（`tube_find` 返回 NULL），命令仍返回
  `WATCHING <count>`——这是一个无操作的成功响应。
- 只有在 tube **确实在** watch 列表中 **且** 列表长度为 1 时，才返回 `NOT_IGNORED`。

---

## 8. 引用计数完整流程图

```
tube_find_or_make("X")
  └─ make_and_insert_tube        refs=0 (全局列表是弱引用)

TUBE_ASSIGN(default_tube, ...)   refs=1 (仅 "default" tube)

新连接 make_conn(fd, ..., default_tube, default_tube):
  ├─ ms_append(&c->watch, default_tube)
  │    └─ on_watch:  tube_iref → refs+1,  watching_ct++
  └─ TUBE_ASSIGN(c->use, default_tube)
       └─ tube_iref → refs+1,  using_ct++

use "new_tube":
  ├─ TUBE_ASSIGN(t, tube_find_or_make("new_tube"))   t.refs+1 (临时)
  ├─ old_tube->using_ct--
  ├─ TUBE_ASSIGN(c->use, t)    old.refs-1,  new.refs+1
  ├─ TUBE_ASSIGN(t, NULL)      new.refs-1 (释放临时引用)
  └─ new_tube->using_ct++

watch "some_tube":
  ├─ TUBE_ASSIGN(t, tube_find_or_make("some_tube"))  t.refs+1 (临时)
  ├─ ms_append(&c->watch, t)   → on_watch: t.refs+1, watching_ct++
  └─ TUBE_ASSIGN(t, NULL)      → t.refs-1 (释放临时引用)
       净变化: refs+1, watching_ct+1

ignore "some_tube":
  ├─ tube_find(&c->watch, name)
  ├─ 若 watch.len < 2 → NOT_IGNORED (拒绝)
  └─ ms_remove(&c->watch, t)   → on_ignore: watching_ct--, tube_dref → refs-1
       若 refs=0 → tube_free

connclose(c):
  ├─ ms_clear(&c->watch)       → 每个 tube: watching_ct--, tube_dref → refs-1
  ├─ c->use->using_ct--
  └─ TUBE_ASSIGN(c->use, NULL) → used tube: refs-1
       任一 tube refs=0 → tube_free
```

---

## 9. 维护注意事项

1. **不要修改全局 `tubes` 列表的弱引用语义**。如果 `make_and_insert_tube` 改为
   递增 refcount，所有 tube 将永远无法被释放（除非显式清理全局列表）。

2. **`TUBE_ASSIGN` 宏的参数求值顺序是确定的**（逗号运算符从左到右），但不要
   在参数中使用有副作用的表达式。

3. **添加新的 tube 引用来源时**，必须在对应位置调用 `tube_iref`/`tube_dref`，
   否则会导致内存泄漏或过早释放。

4. **`on_watch`/`on_ignore` 回调是 `ms_init` 时注册的**，不要绕过 `Ms` 接口
   直接操作 `c->watch.items` 数组，否则引用计数会失同步。

5. **`ms_remove` 使用 swap-remove**（`ms.c` 中将末尾元素移到被删除位置），
   因此 `c->watch` 的遍历顺序不保证与添加顺序一致。

6. **`NOT_IGNORED` 保护不可移除**。如果未来需要支持空 watch 列表，必须同时修改
   `reserve` 逻辑和 `conn_ready` 函数，否则会产生静默阻塞的僵尸连接。
