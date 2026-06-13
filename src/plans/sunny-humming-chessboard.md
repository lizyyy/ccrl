# Plan: Configurable Git Clone Depth for ruby-build

## Context

ruby-build 的 `fetch_git()` 对 git 源默认使用 `--depth 1` 浅克隆。某些 CI 场景需要完整历史或自定义深度。需要增加一个可配置的 clone depth 机制，不改变默认行为，不破坏 `branch@sha` 语义。

## Approach: `RUBY_BUILD_GIT_DEPTH` 环境变量

通过环境变量控制克隆深度，与 ruby-build 已有的配置风格（`RUBY_BUILD_CACHE_PATH`、`RUBY_BUILD_HTTP_CLIENT` 等）一致。

| `RUBY_BUILD_GIT_DEPTH` | `git_sha` | 结果 |
|---|---|---|
| 未设置 | 空 | `--depth 1`（当前默认） |
| `50` | 空 | `--depth 50` |
| `0` | 空 | 无 `--depth`（完整克隆） |
| 任意值 | 已设置 | 无 `--depth`（SHA 强制完整克隆） |
| 非法值（如 `abc`） | 空 | 无 `--depth`（安全降级为完整克隆） |

## Changes

### 1. `bin/ruby-build` — `fetch_git()` lines 583–586

**Before:**
```bash
local depth_args=("--depth" "1")
if [[ -n "${git_sha}" ]]; then
  depth_args=()
fi
```

**After:**
```bash
local git_depth="${RUBY_BUILD_GIT_DEPTH:-1}"
local depth_args=()
if [[ -z "${git_sha}" ]] && [[ "${git_depth}" -gt 0 ]] 2>/dev/null; then
  depth_args=("--depth" "${git_depth}")
fi
```

- `:-1` 确保未设置或空字符串回退到默认值 1
- `-gt 0` 保证只有正整数才生成 `--depth`，`0` 和非数字值都导致完整克隆
- `git_sha` 非空时无条件跳过 `--depth`，保持 `branch@sha` 语义不变
- cache path 路径（bare clone）不使用 `depth_args`，不受影响

### 2. `test/fetch.bats` — 在 line 90 后追加 4 个测试

1. **自定义深度**: `RUBY_BUILD_GIT_DEPTH=50` → `clone --depth 50`
2. **深度 0 完整克隆**: `RUBY_BUILD_GIT_DEPTH=0` → 无 `--depth`
3. **SHA 覆盖深度**: `RUBY_BUILD_GIT_DEPTH=50` + `branch@sha` → 无 `--depth`
4. **更新已有仓库自定义深度**: `RUBY_BUILD_GIT_DEPTH=50` + 已存在目录 → `fetch --depth 50`

现有 4 个 git 测试作为回归覆盖（默认 `--depth 1` 和 SHA 无 depth 的行为）。

### 3. `README.md` — env var 表格 line 127 后新增一行

在 `RUBY_BUILD_CACHE_PATH` 行之后插入：

```markdown
| `RUBY_BUILD_GIT_DEPTH`          | Depth for `git clone` when fetching from git repositories. Set to `0` for a full clone. (Default: `1`) |
```

### 4. `share/man/man1/ruby-build.1.adoc` — line 136 后新增条目

在 `RUBY_BUILD_CACHE_PATH` 条目之后插入：

```asciidoc
*RUBY_BUILD_GIT_DEPTH* (default: "1")::
  The `--depth` value for `git clone` when fetching from git repositories.
  Set to "0" to perform a full clone with no depth limit.
```

## Verification

```bash
bats test/fetch.bats
```

预期 8 个 git 相关测试全部通过（4 个已有 + 4 个新增）。
