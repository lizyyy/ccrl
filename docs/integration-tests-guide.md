# 集成测试指南

本文档解释 `patch-package` 集成测试的完整运行流程，以及新增集成测试时需要关注的源码入口。

---

## 架构总览

```
run-tests.sh
  │
  ├── yarn clean + yarn build          ← 编译 TypeScript → dist/
  ├── version → 0.0.0 → yarn pack     ← 生成确定性版本号 tarball
  ├── version → 还原真实版本
  │
  └── yarn jest --runInBand            ← 串行执行所有测试
        │
        ├── src/**/*.test.ts           ← 单元测试
        ├── property-based-tests/      ← 属性测试 / 回归测试
        │
        └── integration-tests/**/*.test.ts
              │
              └── runIntegrationTest({ projectName, shouldProduceSnapshots })
                    │
                    ├── 1. 复制 fixture 到临时目录
                    ├── 2. 解析 file: 相对依赖为绝对路径
                    ├── 3. 执行 <name>.sh <tarball.tgz>
                    ├── 4. 断言退出码为 0
                    ├── 5. 提取 SNAPSHOT 块
                    └── 6. 逐个与 Jest snapshot 比对
```

---

## 第一部分：`run-tests.sh` 如何打包 CLI

`run-tests.sh` 是整个测试套件的入口，共 12 行，完成三件事：**编译**、**打包**、**运行**。

```bash
#!/usr/bin/env bash
set -e
export CI=true

yarn clean
yarn build
version=$(node -e 'console.log(require("./package.json").version)')
yarn version --new-version 0.0.0 --no-git-tag-version --no-commit-hooks
yarn pack --filename patch-package.test.$(date +%s).tgz
yarn version --new-version $version --no-git-tag-version --no-commit-hooks
yarn jest "$@"
```

### 逐行解析

| 步骤 | 命令 | 作用 |
|------|------|------|
| 1 | `set -e` | 任何命令失败立即退出 |
| 2 | `export CI=true` | 让 `patch-package` 以 CI 模式运行（影响错误报告和交互行为） |
| 3 | `yarn clean` | 清理 `dist/` 和旧的 `patch-package.test*.tgz` |
| 4 | `yarn build` | 执行 `tsc --project tsconfig.build.json`，将 `src/` 编译到 `dist/`（不包含测试目录） |
| 5 | `version=$(...)` | 保存 `package.json` 中的真实版本号（如 `8.0.1`） |
| 6 | `yarn version --new-version 0.0.0 ...` | **关键技巧**：临时将版本号改为 `0.0.0` |
| 7 | `yarn pack --filename ...` | 生成 tarball，文件名含时间戳以避免冲突 |
| 8 | `yarn version --new-version $version ...` | 还原真实版本号 |
| 9 | `yarn jest "$@"` | 运行 Jest，透传参数（如 `--runInBand`） |

### 为什么要把版本号改为 `0.0.0`？

`patch-package` 的 CLI 输出中会包含版本号（如 `patch-package 8.0.1`）。如果 snapshot 中记录真实版本号，每次发版都需要更新所有 snapshot。将 tarball 的版本固定为 `0.0.0`，使得所有 snapshot 中的版本字符串永远一致，实现了**跨版本的 snapshot 稳定性**。

---

## 第二部分：`runIntegrationTest.ts` 工作流程

文件位于 `integration-tests/runIntegrationTest.ts`，是所有集成测试共享的测试驱动引擎。

### 2.1 模块加载：定位 tarball

```typescript
export const patchPackageTarballPath = resolve(
  fs.readdirSync(".")
    .filter((nm) => nm.match(/^patch-package\.test\.\d+\.tgz$/))[0],
)
```

在模块加载时，扫描当前工作目录，找到 `run-tests.sh` 生成的 tarball 文件。这个路径会作为 `$1` 参数传给每个 fixture 的 shell 脚本。

### 2.2 准备临时 fixture 项目

```typescript
const tmpDir = tmp.dirSync({ unsafeCleanup: true })
fs.copySync(join(__dirname, projectName), tmpDir.name, { recursive: true })
rimraf.sync(join(tmpDir.name, "node_modules"))
```

每个 fixture 目录（`integration-tests/<name>/`）被完整复制到一个**临时目录**。复制后显式删除 `node_modules`，防止本地开发时意外安装的依赖污染测试结果。

### 2.3 解析相对路径依赖

```typescript
const packageJson = require(join(tmpDir.name, "package.json"))
packageJson.dependencies = resolveRelativeFileDependencies(
  join(__dirname, projectName),
  packageJson.dependencies,
)
fs.writeFileSync(join(tmpDir.name, "package.json"), JSON.stringify(packageJson))
```

某些 fixture（如 `custom-resolutions`）在 `package.json` 中使用 `file:./dependency` 引用本地包。由于 fixture 被复制到了临时目录，这些相对路径会失效。`resolveRelativeFileDependencies` 将它们转换为**绝对路径**，确保 npm/yarn 能正确解析。

### 2.4 执行 shell 脚本

```typescript
const result = spawnSafeSync(
  `./${projectName}.sh`,
  [patchPackageTarballPath],
  {
    cwd: tmpDir.name,
    throwOnError: false,
    env: { ...process.env, PATCH_PACKAGE_INTEGRATION_TEST: "1" },
    shell: true,
  },
)
```

通过 `spawnSafeSync`（`cross-spawn` 的封装）执行 `<name>.sh`，传入 tarball 路径作为 `$1`。设置环境变量 `PATCH_PACKAGE_INTEGRATION_TEST=1` 以标记当前处于集成测试环境。

### 2.5 校验逻辑

**退出码断言**：

```typescript
it("should exit with 0 status", () => {
  expect(result.status).toBe(0)
})
```

**输出非空断言**：

```typescript
it("should produce output", () => {
  expect(output.trim()).toBeTruthy()
})
```

### 2.6 Snapshot 提取与校验

集成测试使用**自定义的文本 snapshot 协议**，而非直接对 Jest 对象做 snapshot。Shell 脚本通过以下格式标记 snapshot 区域：

```bash
echo "SNAPSHOT: 这里描述 snapshot 的内容"
<需要捕获输出的命令>
echo "END SNAPSHOT"
```

TypeScript 侧通过正则提取：

```typescript
const snapshots = output.match(/SNAPSHOT: ?([\s\S]*?)END SNAPSHOT/g)
```

每个 `SNAPSHOT:...END SNAPSHOT` 块会动态生成一个 Jest `it(...)` 测试用例：

```typescript
snapshots.forEach((snapshot, i) => {
  const snapshotDescriptionMatch = snapshot.match(/SNAPSHOT: (.*)/)
  it(`${i.toString().padStart(2, "0")}: ` + snapshotDescriptionMatch[1], () => {
    expect(snapshot).toMatchSnapshot()
  })
})
```

测试名称格式为 `"NN: 描述文字"`（如 `"00: making patch"`），Jest 将其与 `__snapshots__/<name>.test.ts.snap` 文件中的记录进行比对。

### 2.7 两种运行模式

| 参数 | 行为 |
|------|------|
| `shouldProduceSnapshots: true` | 断言输出中**存在** `SNAPSHOT` 块，并逐个校验 |
| `shouldProduceSnapshots: false` | 断言输出中**不存在** `SNAPSHOT` 块；测试仅验证退出码和脚本内的 grep/assert 逻辑 |

---

## 第三部分：新增集成测试

### 快速创建

项目提供了脚手架命令：

```bash
yarn new-integration-test my-new-test
```

该命令由 `integration-tests/newIntegrationTest.ts` 实现，会自动生成三个文件：

```
integration-tests/my-new-test/
  ├── package.json        ← 最小 npm 项目配置
  ├── my-new-test.sh      ← shell 脚本模板（含 set -e、npm install、npm add $1）
  └── my-new-test.test.ts ← Jest 入口（默认 shouldProduceSnapshots: false）
```

### 必须创建的三个文件

#### 1. `<name>/package.json` — fixture 项目声明

```json
{
  "name": "my-new-test",
  "version": "1.0.0",
  "dependencies": {
    "left-pad": "1.1.3"
  }
}
```

在此声明需要 patch 的目标依赖。如需使用 yarn，还需添加 `yarn.lock`。

#### 2. `<name>/<name>.sh` — 测试脚本

```bash
#!/bin/bash
set -e

npm install

echo "add patch-package"
npm add $1

function patch-package {
  ./node_modules/.bin/patch-package "$@"
}

# 修改 node_modules 中的文件
echo "// my change" >> node_modules/left-pad/index.js

echo "SNAPSHOT: creating the patch"
patch-package left-pad
echo "END SNAPSHOT"
```

**要点**：
- `$1` 接收 tarball 路径
- `set -e` 确保任何命令失败时脚本立即退出
- `SNAPSHOT:` 与 `END SNAPSHOT` 之间的所有 stdout/stderr 都会被捕获并写入 Jest snapshot
- 不需要 snapshot 时，可用 grep/assert 在脚本内直接校验

#### 3. `<name>/<name>.test.ts` — Jest 入口

```typescript
import { runIntegrationTest } from "../runIntegrationTest"

runIntegrationTest({
  projectName: "my-new-test",
  shouldProduceSnapshots: true,  // 如果脚本中有 SNAPSHOT 块，设为 true
})
```

### 关键源码入口清单

新增或调试集成测试时，需要关注以下文件：

| 文件 | 作用 |
|------|------|
| `run-tests.sh` | 测试总入口：编译、打包 tarball、启动 Jest |
| `integration-tests/runIntegrationTest.ts` | 测试驱动引擎：复制 fixture、执行脚本、提取 snapshot |
| `integration-tests/newIntegrationTest.ts` | 脚手架工具：生成新测试的模板文件 |
| `integration-tests/<name>/<name>.sh` | 每个测试的核心逻辑：安装依赖、修改文件、创建/应用 patch |
| `integration-tests/<name>/<name>.test.ts` | Jest 入口，调用 `runIntegrationTest` 并配置参数 |
| `integration-tests/<name>/package.json` | fixture 项目的依赖声明 |
| `integration-tests/<name>/__snapshots__/<name>.test.ts.snap` | Jest 自动生成的 snapshot 文件（首次运行或 `--updateSnapshot` 时写入） |
| `src/spawnSafe.ts` | `spawnSafeSync` 封装，执行子进程并控制错误行为 |
| `src/resolveRelativeFileDependencies.ts` | 将 `file:` 相对依赖解析为绝对路径 |
| `src/path.ts` | 路径工具，使用 `slash` 库将 Windows 反斜杠统一为正斜杠，确保跨平台 snapshot 一致 |
| `package.json` (根) | Jest 配置中的 `testRegex` 定义了哪些文件会被识别为测试 |

### 注意事项

1. **串行执行**：Jest 通过 `--runInBand` 串行运行所有测试。集成测试涉及真实的 npm/yarn 安装操作，并行执行会导致冲突。不要尝试移除该标志。

2. **版本号固定**：永远不要在 snapshot 中硬编码真实版本号。`run-tests.sh` 已将 tarball 版本固定为 `0.0.0`。

3. **快照更新**：如果修改了 CLI 输出格式，需要运行 `yarn test -- -u` 更新所有 snapshot 文件。

4. **npm vs yarn**：根据测试目标选择合适的包管理器。fixture 目录中有 `yarn.lock` 则用 yarn，否则用 npm。shell 脚本中的安装命令需要与之匹配。

5. **清理 `node_modules`**：`runIntegrationTest.ts` 已自动删除临时目录中的 `node_modules`。本地开发时不要在 fixture 源目录中运行 `npm install`，否则会拖慢复制过程。

6. **环境变量**：脚本执行时 `CI=true` 和 `PATCH_PACKAGE_INTEGRATION_TEST=1` 均已设置。可在脚本中利用这些变量模拟 CI 环境行为。
