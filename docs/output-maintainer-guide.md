# terraform-docs Output 维护者说明

> 本文面向维护者，解释 `--output-file`、`--output-mode`、`--output-template`、`--output-check` 的内部行为。
> 引用源码位置：`print/config.go`、`internal/cli/writer.go`，以及对应测试文件。

---

## 1. replace 与 inject 的差别

### 1.1 replace — 整体覆盖

`replace` 模式用模板渲染后的内容**直接替换**目标文件的全部字节。

```
writer.go:81-83
if fw.mode == print.OutputModeReplace {
    return fw.write(filename, buf.Bytes())
}
```

关键行为：
- 目标文件**不需要**事先存在；不存在时自动创建（`writer.go:67-69`）。
- 目标文件原有内容被**完整丢弃**，不做任何合并。
- `--output-template` 是**可选的**：模板为空时直接写入原始生成内容（`writer.go:65-68`）。
- 验证阶段对 replace 模式**跳过** BEGIN/END 注释检查（`config.go:260-262`）。

测试 `ModeReplaceWithoutTemplate` 证实模板可为空：

```go
// writer_test.go:177-189
"ModeReplaceWithoutTemplate": {
    mode:     "replace",
    template: "",   // 空模板合法
    ...
    wantErr:  false,
},
```

### 1.2 inject — 定位注入

`inject` 模式将渲染结果**插入**到目标文件中 BEGIN/END 标记之间，保留标记之外的原始内容。

```
writer.go:98
return fw.inject(filename, string(content), buf.String())
```

关键行为：
- 目标文件不存在或为空时，**降级为整体写入**（`writer.go:87-96`）。
- 目标文件存在且有内容时，调用 `inject()` 方法在标记间替换（`writer.go:126-157`）。
- `--output-template` 是**强制的**，为空时报错（`config.go:250-252`）。
- 模板必须通过 BEGIN/END 注释验证（`config.go:264-298`）。

### 1.3 对比速查

| 特性 | replace | inject |
|------|---------|--------|
| 覆盖方式 | 整体替换 | 标记间替换，保留外部内容 |
| 目标文件不存在 | 创建 | 创建（降级为整体写入） |
| 目标文件为空 | 写入 | 写入（降级为整体写入） |
| template 必填 | 否 | 是 |
| BEGIN/END 标记 | 不需要 | 需要（在目标文件中） |
| 验证阶段检查标记格式 | 否 | 是 |

---

## 2. output template 格式要求

模板的默认值在 `config.go:210` 定义：

```go
OutputTemplate = "<!-- BEGIN_TF_DOCS -->\n{{ .Content }}\n<!-- END_TF_DOCS -->"
```

### 2.1 必须包含 `{{ .Content }}`

模板中**必须**含有 `{{ .Content }}` 占位符（注意花括号内的空格是强制的）。缺失时验证失败：

```
config.go:254-255
"value of '--output-template' doesn't have '{{ .Content }}'
 (note that spaces inside '{{ }}' are mandatory)"
```

测试 `TemplateNotContent` 验证了此约束（`config_test.go:217-225`）。

### 2.2 inject 模式：至少 3 行

模板按 `\n` 拆分后必须至少有 3 行（`config.go:271-275`）：

```
"value of '--output-template' should contain at least 3 lines
 (begin comment, {{ .Content }}, and end comment)"
```

**注意**：模板中的字面量 `\n` 会被替换为真正的换行符后再拆分（`config.go:264`），所以以下两种写法等价：

```
# 写法 1：真实换行
<!-- BEGIN_TF_DOCS -->
{{ .Content }}
<!-- END_TF_DOCS -->

# 写法 2：字面量 \n
<!-- BEGIN_TF_DOCS -->\n{{ .Content }}\n<!-- END_TF_DOCS -->
```

测试 `TemplateLiteralLineBreak` 验证了字面量 `\n` 的合法性（`config_test.go:180-188`）。

### 2.3 inject 模式：首尾行必须是注释

模板的**第一行**和**最后一行**必须被 `isInlineComment()` 识别为合法的注释（`config.go:276-288`）。

支持的注释格式（`config.go:306-328`）：

| 格式 | 示例 |
|------|------|
| HTML 注释 | `<!-- ... -->` |
| Markdown 链接注释 | `[]: # (...)` |
| Markdown 双引号注释 | `[]: # "..."` |
| Markdown 单引号注释 | `[]: # '...'` |
| `[//]: #` 注释 | `[//]: # (...)` |
| `[comment]: #` 注释 | `[comment]: # (...)` |
| AsciiDoc 注释 | `// ...` |

首行或尾行不是注释时报错：

```
"value of '--output-template' is missing begin comment"
"value of '--output-template' is missing end comment"
```

测试 `TemplateBeginCommentMissing` 和 `TemplateEndCommentMissing` 分别验证（`config_test.go:235-252`）。

### 2.4 replace 模式：跳过标记验证

replace 模式在确认模板包含 `{{ .Content }}` 后，**不做**行数、注释格式的检查（`config.go:260-262`）。测试 `NoExtraValidationModeReplace` 证实了这一点（`config_test.go:189-197`）。

---

## 3. BEGIN/END 标记缺失或顺序错误的行为

这些检查发生在 `inject()` 方法中（`writer.go:126-157`），属于**运行时**错误（不是配置验证阶段）。

### 3.1 两个标记都不存在 — 追加

```go
// writer.go:133-135
if before < 0 && after < 0 {
    return fw.write(filename, []byte(content+"\n"+generated))
}
```

如果目标文件中既没有 BEGIN 也没有 END 标记，生成的内容会被**追加**到文件末尾。测试 `ModeInjectNoCommentAppend` 验证了此行为（`writer_test.go:99-111`）。

### 3.2 仅缺 BEGIN 标记 — 报错

```go
// writer.go:138-139
if before < 0 {
    return 0, errors.New("begin comment is missing")
}
```

测试 `BeginCommentMissing`（`writer_test.go:205-216`）验证错误消息为 `"begin comment is missing"`。

### 3.3 仅缺 END 标记 — 报错

```go
// writer.go:144-146
if after < 0 {
    return 0, errors.New("end comment is missing")
}
```

测试 `EndCommentMissing`（`writer_test.go:217-229`）验证错误消息为 `"end comment is missing"`。

### 3.4 END 在 BEGIN 之前 — 报错

```go
// writer.go:149-151
if after < before {
    return 0, errors.New("end comment is before begin comment")
}
```

测试 `EndCommentBeforeBegin`（`writer_test.go:230-243`）验证错误消息为 `"end comment is before begin comment"`。

### 3.5 行为流程图

```
目标文件不存在或为空？ ──yes──> 整体写入（降级）
        │no
        ▼
两个标记都不存在？ ──yes──> 追加到文件末尾
        │no
        ▼
  仅缺 BEGIN？ ──yes──> 错误: "begin comment is missing"
        │no
        ▼
  仅缺 END？ ──yes──> 错误: "end comment is missing"
        │no
        ▼
  END < BEGIN？ ──yes──> 错误: "end comment is before begin comment"
        │no
        ▼
  正常注入：保留 before 之前 + 生成内容 + after 之后的内容
```

---

## 4. check 模式到底比较什么

`--output-check`（`--output-check`）启用"干跑"模式，**不写入文件**，而是比较字节差异。

### 4.1 比较逻辑

```go
// writer.go:162-176
func (fw *fileWriter) write(filename string, p []byte) (int, error) {
    if fw.check {
        f, err := os.ReadFile(filepath.Clean(filename))
        if err != nil {
            return 0, err
        }
        if !bytes.Equal(f, p) {
            return 0, fmt.Errorf("%s is out of date", filename)
        }
        fmt.Printf("%s is up to date\n", filename)
        return 0, nil
    }
    ...
}
```

比较的是：**磁盘上目标文件的完整字节** vs **本次渲染后即将写入的完整字节**。

- 使用 `bytes.Equal` 做**逐字节**比较，任何差异（包括空白、换行、尾随空格）都会导致失败。
- 比较发生在 `write()` 方法内，即在 inject/replace 逻辑都完成之后。这意味着：
  - **inject 模式**：比较的是"注入后的完整文件"与"磁盘上当前文件"。
  - **replace 模式**：比较的是"模板渲染后的完整内容"与"磁盘上当前文件"。

### 4.2 CI 报错 "README is out of date" 的含义

当 CI 中运行：

```bash
terraform-docs markdown table \
  --output-file README.md \
  --output-mode inject \
  --output-check
```

报错 `README.md is out of date` 意味着：

1. terraform-docs 根据当前 `.tf` 文件重新生成了文档内容
2. 用模板渲染后（inject 模式下替换 BEGIN/END 之间的内容）得到"期望字节"
3. 读取磁盘上现有的 `README.md` 得到"实际字节"
4. `bytes.Equal` 返回 false — 两者有任何差异即失败

**常见原因**：
- 修改了 `.tf` 文件（增删变量、输出等）但没有重新运行 `terraform-docs`
- 手动编辑了 BEGIN/END 标记之间的内容
- 模板或格式配置发生了变化（如 sort 顺序、sections 显隐）
- 文件末尾换行符不一致

### 4.3 check 模式下的错误传播

测试 `ModeReplaceOutOfDate` 验证了 check 模式的行为（`writer_test.go:244-256`）：

```go
"ModeReplaceOutOfDate": {
    file:     "mode-replace.md",
    mode:     "replace",
    check:    true,
    ...
    wantErr:  true,
    errMsg:   "testdata/writer/mode-replace.md is out of date",
},
```

如果目标文件不存在，`os.ReadFile` 会先于比较就返回错误（`writer.go:165-167`），此时报错为文件读取错误而非 "out of date"。

---

## 5. 测试总结

本次运行的测试结果：

```
print/config_test.go:
  TestConfigOutput          — 8 cases, all PASS
  TestIsInlineComment       — 30 cases, all PASS

internal/cli/writer_test.go:
  TestFileWriterFullPath    — 2 cases, all PASS
  TestFileWriter            — 14 cases, all PASS
```

关键错误消息与测试映射：

| 错误消息 | 来源 | 测试 |
|---------|------|------|
| `"template is missing"` | `writer.go:70` | `EmptyTemplate` |
| `"begin comment is missing"` | `writer.go:139` | `BeginCommentMissing` |
| `"end comment is missing"` | `writer.go:146` | `EndCommentMissing` |
| `"end comment is before begin comment"` | `writer.go:151` | `EndCommentBeforeBegin` |
| `"<file> is out of date"` | `writer.go:171` | `ModeReplaceOutOfDate` |
| `"value of '--output-template' doesn't have '{{ .Content }}'"` | `config.go:255` | `TemplateNotContent` |
| `"value of '--output-template' should contain at least 3 lines..."` | `config.go:274` | `TemplateNotThreeLines` |
| `"value of '--output-template' is missing begin comment"` | `config.go:280` | `TemplateBeginCommentMissing` |
| `"value of '--output-template' is missing end comment"` | `config.go:286` | `TemplateEndCommentMissing` |
