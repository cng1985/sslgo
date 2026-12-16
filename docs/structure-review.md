# Go 结构检查记录

基线为提交 b476449，依据《Go 项目结构与开发标准规范》3.13 第 24 节。范围为代码结构、代表性调用链和本地 SQLite 流程。下表区分项目已有决策、待改项和未验证项，不能作为生产验收证明。

| 编号 | 结论与依据 | 建议 |
| --- | --- | --- |
| A01–02 | 部分符合。cmd/server/main.go 仅调用 app.Run，internal/app 组合 Fx。internal/modules/README.md 列出模块边界。多个 service.go 实际定义 Resource 及私有方法，没有单独的 Service 类型。certificate/domain.go 负责域名校验，模型仍放在 model.go。 | 在独立重构中按职责整理模型、实体、转换及 Resource 方法，保留现有包路径。 |
| A03 | 部分符合。certificate/resource.go 的 Summary 使用请求和泛型响应。query/resource.go 返回动态 map，task/repository.go 的 List 等公开方法使用多个参数和多个返回值。 | 优先梳理公开 Repository 契约，记录动态查询的类型例外。 |
| A04–05 | 部分验证。certificate/repository.go 使用 GORM Transaction。docs/decisions.md 记录了 ACME 调用与数据库事务的边界。 | 补充多步写入中途失败、提交失败和外部调用后重试的测试，不能由局部事务推断跨模块原子性。 |
| A06–07 | 部分验证。query/resource.go 从上下文取 Scope，internal/app/api_test.go 覆盖租户隔离及访问控制。数字 ID 是已记录兼容决策。 | 逐项补测批量写入、显式零值、受保护字段和大整数边界。 |
| A08 | 存在稳定性缺口。platform/domain/page.go 限制每页最多 100 条，query/repository.go 采用白名单和 ID 排序。certificate/repository.go 的 Expiring 仅按 not_after 排序，截取 8 条，同一到期时间的记录顺序没有保证。 | 增加 id 作为次排序键，并用超过 8 条同一到期时间的证书测试。 |
| A09–10 | 部分符合。configs 下三份配置齐全。internal/platform/database/database.go 直接打开 SQLite，其他三种驱动直接报错。未采用规范的 go-common 四库实现。 | 目前按 docs/decisions.md 限定 SQLite。若扩展数据库，先建立驱动、迁移与回滚测试矩阵。 |
| A11、A16 | 单控制台。web/module.go、embed.go、static.go 挂载根路径 SPA，用户和角色管理也在 web/，与规范中独立 web-admin/ 布局有差异。platform/server/health.go 有存活与数据库就绪检查。 | 保留现有根路径兼容性。如拆分管理端，同步迁移 Vite base、路由、嵌入路径和后端权限测试。当前没有双端专属入口可验收。 |
| A12 | 有 scripts/build-platforms.cmd、build-platforms.ps1、install-linux.sh。打包脚本生成 start.sh，缺少按程序名命名的 sslplatform.sh。 | 补齐运行脚本并在解压目录实测五项操作与升级保留。 |
| A13 | 未验证备份恢复、失败升级和重放。 | 使用隔离数据库演练并记录恢复结果。 |
| A14–15 | 按需组合模块，已有 docs/architecture.md 和 docs/decisions.md。未见规范商品样板及其跨模块事务验证。 | 不为检查创建无关业务。若要求样板验收，另行准备验证工程。 |

本次界面调整保留 Go 包、数据库、鉴权和 API 路径。复查可在仓库根目录执行 `go test -count=1 ./...`，在 web 下执行 `node --test src/*.test.js` 和 `npm run build`，重新编译 Go 程序后验证嵌入页面。
