# godb

`godb` 是一个面向 Go 的轻量级嵌入式文档数据库库。它使用命名表来存放 JSON 风格文档，支持可组合查询，并可持久化到内存或 JSON 文件。

它适合放在 CLI 工具、桌面应用、测试夹具、内部服务组件或单机数据处理流程中，作为一个不依赖外部数据库进程的本地文档存储层。

## 功能特性

- 以递增 `DocID` 标识文档，且每张表拥有独立 ID 空间
- 支持默认表和多个命名表
- 支持 CRUD、批量插入、清空表、upsert
- 支持可组合的查询表达式树，包括：
  - 点路径嵌套字段访问
  - 相等与大小比较
  - `And`、`Or`、`Not`
  - `Exists`、`Contains`、`Matches`、`Any`
- 支持查询排序、分页、首条提取与执行统计
- 支持可开关的查询结果缓存
- 支持批量写入计划与一次性提交
- 支持数据库快照与表级导入导出
- 支持表复制、表重命名、数据库统计与快照校验
- 支持表级 schema 约束、文档校验与可选强制写入校验
- 支持投影、字段去重、分组与基础聚合
- 支持路径级 patch、批量局部更新与变更差异报告
- 提供内存存储和 JSON 文件存储
- JSON 文件存储支持可配置缩进、目录创建和原子写入策略
- 提供 `Flush()` 与 `Close()`，支持脏状态落盘
- 通过 `sync.RWMutex` 保护单进程内并发访问

## 安装

```bash
go get godb
```

## 快速开始

```go
package main

import (
	"fmt"

	godb "godb"
)

func main() {
	db, err := godb.OpenFile("db.json")
	if err != nil {
		panic(err)
	}
	defer db.Close()

	id, err := db.Insert(godb.Document{"name": "Ada", "age": 36})
	if err != nil {
		panic(err)
	}

	record, ok := db.GetByID(id)
	if !ok {
		panic("record not found")
	}

	fmt.Println(record.Doc["name"])
}
```

## API 概览

```go
db, err := godb.OpenFile("db.json")
db := godb.OpenMemory()

users := db.Table("users")

id, err := users.Insert(godb.Document{"name": "Ada"})
ids, err := users.InsertMany([]godb.Document{{"name": "Ada"}, {"name": "Grace"}})

record, ok := users.Get(godb.Where("name").Eq("Ada"))
record, ok = users.GetByID(id)
records := users.Search(godb.Where("age").Gte(30))
count := users.Count(godb.Where("active").Eq(true))
ok = users.Contains(godb.Where("tags").Contains("math"))

updated, err := users.Update(godb.Set{"active": true}, godb.Where("name").Eq("Ada"))
err = users.UpdateByID(id, godb.Set{"active": true})

id, inserted, err := users.Upsert(
	godb.Document{"name": "Ada", "active": true},
	godb.Where("name").Eq("Ada"),
)

removed, err := users.Remove(godb.Where("active").Eq(false))
err = users.RemoveByID(id)
err = users.Truncate()

records = users.SearchWithOptions(
	godb.Where("age").Gte(18),
	godb.SearchOptions{
		OrderBy: []godb.SortField{
			{Path: "age", Desc: true},
			{Path: "name"},
		},
		Offset:   10,
		Limit:    20,
		UseCache: true,
	},
)

first, ok := users.First(
	godb.Where("active").Eq(true),
	godb.SearchOptions{
		OrderBy: []godb.SortField{{Path: "age"}},
	},
)

records, stats := users.SearchWithStats(
	godb.Where("tags").Contains("math"),
	godb.SearchOptions{UseCache: true},
)

batch := godb.NewBatch().
	InsertInto("users", godb.Document{"name": "Grace"}).
	UpdateIn("users", godb.Set{"active": true}, godb.Where("name").Eq("Ada")).
	RemoveFrom("users", godb.Where("active").Eq(false))

batchResult, err := db.ApplyBatch(batch)

stats := db.Stats()
report := db.Validate()

if err := db.SetSchema("users", godb.Schema{
	Fields: map[string]godb.FieldRule{
		"name": {
			Required: true,
			Types:    []godb.ValueType{godb.TypeString},
		},
		"role": {
			Types:      []godb.ValueType{godb.TypeString},
			HasDefault: true,
			Default:    "user",
		},
	},
}); err != nil {
	panic(err)
}

projected := users.Project(
	godb.And(),
	godb.Projection{Include: []string{"name", "role"}},
	godb.SearchOptions{},
)

cities := users.Distinct("profile.city", godb.And(), godb.SearchOptions{})

groups, groupStats, err := users.GroupBy(
	[]string{"role"},
	godb.And(),
	[]godb.AggregateField{
		{Name: "count_all", Op: godb.AggregateCount},
		{Name: "max_age", Op: godb.AggregateMax, Path: "age"},
	},
	godb.GroupByOptions{},
)

err = users.PatchByID(
	id,
	godb.NewPatch().
		Set("profile.city", "Shanghai").
		Append("tags", "logic").
		Increment("login_count", 1),
)

diff := godb.DiffDocuments(
	godb.Document{"name": "Ada"},
	godb.Document{"name": "Ada", "active": true},
	godb.DiffOptions{},
)
```

`DB` 会将常用 CRUD 方法代理到默认表，默认表名为 `_default`。

## 查询语义

### 字段访问

支持点路径访问嵌套字段：

```go
godb.Where("profile.name").Eq("Ada")
```

字段缺失与字段值为 `nil` 是不同语义，缺失字段不会被当作 `nil`。

### 比较操作

支持的比较操作有：

- `Eq`
- `Ne`
- `Gt`
- `Gte`
- `Lt`
- `Lte`

数值比较会统一处理常见 Go 数字类型；字符串按字典序比较；布尔值只适合用于 `Eq` 和 `Ne`；类型不兼容时结果为 `false`，不会触发 panic。

### 逻辑组合

```go
godb.And(q1, q2)
godb.Or(q1, q2)
godb.Not(q)
```

- 空的 `And()` 匹配全部文档
- 空的 `Or()` 不匹配任何文档
- 组合查询采用短路求值

### 高级匹配

- `Where(path).Exists()`
- `Where(path).Contains(value)`
- `Where(path).Matches(pattern)`
- `Where(path).Any(query)`

`Contains` 适用于字符串和数组字段。`Any` 要求目标字段是数组，并在任一对象元素满足子查询时返回匹配。

无效正则会构造成无效查询：读取操作会返回空结果，写入类操作会返回 `ErrBadQuery`。

## 查询执行选项

除了基础 `Search()` 外，还可以使用带选项的查询接口：

- `SearchWithOptions`
- `SearchWithStats`
- `First`

`SearchOptions` 支持：

- `OrderBy`：按一个或多个字段排序
- `Offset`：跳过前 N 条结果
- `Limit`：限制返回数量
- `UseCache`：启用当前查询的结果缓存

`QueryStats` 会返回本次查询扫描量、命中量、返回量，以及是否命中缓存。

## 批量写入

可以使用 `Batch` 将多步写操作组合后一次提交：

- `Insert` / `InsertInto`
- `InsertMany` / `InsertManyInto`
- `Update` / `UpdateIn`
- `UpdateByID` / `UpdateByIDIn`
- `Upsert` / `UpsertIn`
- `Remove` / `RemoveFrom`
- `RemoveByID` / `RemoveByIDFrom`
- `Truncate` / `TruncateTable`

`ApplyBatch()` 会按顺序执行这些步骤，并返回每一步的影响结果汇总。

## 存储

### 内存存储

```go
db := godb.OpenMemory()
```

适合测试、临时数据或不需要落盘的嵌入式场景。

### JSON 文件存储

```go
db, err := godb.OpenFile("db.json")
```

也可以显式配置 JSON 文件存储：

```go
options := godb.DefaultJSONFileOptions()
options.Indent = "    "
options.AtomicWrite = true

store := godb.NewJSONFileStorageWithOptions("db.json", options)
db, err := godb.Open(store, godb.WithQueryCache(true))
```

磁盘快照结构稳定且易读，大致如下：

```json
{
  "tables": {
    "_default": {
      "next_id": 3,
      "records": {
        "1": { "name": "Ada" },
        "2": { "name": "Linus" }
      }
    }
  }
}
```

文件保存采用“临时文件 + rename”的方式，尽量保证原子写入。

可配置项包括：

- JSON 缩进字符串
- JSON 前缀
- 是否追加结尾换行
- 是否自动创建父目录
- 是否启用原子写入

## 快照与导入导出

数据库支持导出完整快照，也支持表级导入导出：

- `Snapshot()`
- `ReplaceSnapshot()`
- `ExportTable()`
- `ImportTable()`

这组接口适合做数据迁移、表复制、初始化装载或测试夹具构建。

## 管理与校验

除了基础 CRUD 外，数据库还提供一些偏工程化的管理接口：

- `RenameTable()`
- `CopyTable()`
- `Stats()`
- `Validate()`
- `ValidateSnapshot()`

这组接口适合做运行状态观测、数据整理、启动前校验和导入前检查。

## Schema 约束

可以为单张表声明字段约束，并按需开启“写入即校验”：

- `SetSchema()`
- `GetSchema()`
- `DropSchema()`
- `TablesWithSchema()`
- `EnableSchemaEnforcement()`
- `SchemaEnforcementEnabled()`
- `ValidateTableSchema()`
- `ValidateDocument()`

当前支持的约束能力包括：

- 必填字段
- 基础类型约束：`string`、`number`、`bool`、`object`、`array`、`null`
- 默认值注入
- 枚举值限制
- 字符串正则约束
- 数值上下界
- 长度上下界
- 不可变字段
- 嵌套对象与数组元素规则

如果开启 `WithSchemaEnforcement(true)` 或运行时调用 `EnableSchemaEnforcement(true)`，违反约束的写入会返回 `ErrConstraint`。

## 投影与聚合

除了返回完整文档外，还可以直接在库内做一些结果整形：

- `Project()`：按字段路径裁剪返回结果
- `Distinct()`：提取某个字段路径上的唯一值集合
- `GroupBy()`：按一个或多个字段分组，并执行基础聚合

`GroupBy()` 当前支持这些聚合操作：

- `AggregateCount`
- `AggregateSum`
- `AggregateMin`
- `AggregateMax`

## 路径级 Patch

除了按顶层字段整体覆盖外，也可以对嵌套路径做局部修改：

- `Patch()`
- `PatchByID()`
- `NewPatch()`

当前支持的 patch 操作包括：

- `PatchSet`
- `PatchDelete`
- `PatchIncrement`
- `PatchAppend`
- `PatchMerge`

这组接口适合做用户偏好、局部状态、统计计数器、标签列表等细粒度更新场景。

`Batch` 也支持对应的批量形式：

- `Patch() / PatchIn()`
- `PatchByID() / PatchByIDIn()`

如果路径中间节点不是对象，或目标字段类型不满足操作要求，会返回 `ErrPathConflict`。

## 差异报告

库内提供了一组偏工程化的 diff 能力，适合做同步前比较、导入前校验、回归检查和迁移结果审阅：

- `DiffDocuments()`
- `DiffTableSnapshots()`
- `DiffSnapshots()`
- `DiffRecord()`
- `DiffRecordByID()`
- `DiffTable()`
- `DiffSnapshot()`
- `CompareTable()`
- `Compare()`
- `FormatSnapshotDiff()`

目前可以输出：

- 文档字段级变化
- 表级新增 / 删除 / 修改记录
- 快照级新增 / 删除 / 修改表
- 文本化变更摘要

## 错误

对外暴露的稳定错误包括：

- `ErrClosed`
- `ErrInvalidTable`
- `ErrNotFound`
- `ErrDuplicateID`
- `ErrBadDocument`
- `ErrBadQuery`
- `ErrStorage`

当前行为约定：

- 删除不存在的文档 ID 会返回 `ErrNotFound`
- 数据库关闭后继续写入会返回 `ErrClosed`
- 非法表名会在创建表句柄时被拒绝

## 并发说明

该库支持单进程内并发使用。读操作可并发执行，写操作互斥执行。返回给调用方的文档始终是副本，因此调用方修改结果不会影响库内状态。

本库不负责协调多个进程同时写入同一个 JSON 文件。

## 使用边界

下面这些边界在接入时最好提前知道：

- 这是一个单进程内嵌库，不负责多进程同时写同一份数据文件的协调
- 查询能力是文档过滤与排序，不提供 SQL、join、事务隔离级别或复杂关系建模
- 当前实现不包含索引，因此更适合中小规模数据集，而不是超大数据量高频检索
- JSON 文件存储强调可读性和简单落盘，不追求数据库级别的崩溃恢复机制
- 表更新以整库内存状态为中心，适合本地状态管理，不适合作为远程共享数据库替代品
- 这个库提供的是 Go 库，本身不包含 CLI、HTTP API 或后台管理界面

## 开发与测试

运行测试：

```bash
go test ./...
```
