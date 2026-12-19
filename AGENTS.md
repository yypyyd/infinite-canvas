# AGENTS.md

本文档用于约束本项目中的 AI / 自动化开发行为。开发时优先遵循本文件，其次遵循用户当前消息。

## 基本原则

- 先读现有代码，再动手修改，优先沿用项目已有结构和写法。
- 写代码保持最少行数，能简单实现就不要引入复杂抽象。
- 标准格式、协议、解析、压缩、加密、日期等通用能力优先使用成熟稳定的库，不要手写底层实现，除非用户明确要求或项目已有实现必须沿用。
- 不要为了“兼容更多场景”写大量分支，只实现当前明确需要的功能。
- 项目尚未上线，不需要兼容旧数据；表结构或字段调整时直接按新设计修改，不写旧字段兼容、数据迁移兜底或删除旧表的清理逻辑，除非用户明确要求。
- 每次写完代码，不需要检查语法，不需要执行构建，用户会自己做。
- 不要改无关文件，不要顺手重构。
- 如果工作区已有用户改动，不要回滚，不要覆盖；只在必要范围内追加修改。

## 反复提醒沉淀

- 如果开发过程中总是遇到某个问题，或者用户反复提醒同一个注意事项，需要把该注意事项补充到本文件。
- 补充时写成明确、可执行的规则，避免只写模糊描述。
- 新规则应放到最相关的章节；找不到合适章节时放到“项目注意事项”。

## 后端规范

- 后端使用 Go + Gin + GORM。
- `handler/` 只处理 HTTP 入参、调用 service、返回 `OK` / `Fail`。
- `service/` 放业务逻辑、默认值、校验、时间、ID、鉴权等处理。
- `repository/` 只做数据库访问和 GORM 查询。
- `model/` 只定义数据结构、枚举和简单模型方法。
- 列表接口优先沿用 `model.Query`、`Normalize`、分页和标签筛选方式。
- 业务接口保持 `{ code, data, msg }` 的响应结构。
- 新增数据表时同步更新 `docs/backend-database.md`。

## 前端规范

- 前端使用 Next.js App Router、React、TypeScript、Ant Design、Tailwind、Zustand。
- 编写 Ant Design 相关代码时，参考 https://ant.design/llms-full.txt 理解组件 API、示例和设计规范，并优先结合项目当前 antd 版本与既有写法。
- API 请求统一放在 `web/src/services/api/`。
- 全局或跨页面状态优先放在 `web/src/stores/`。
- 已经放在全局 store 或全局 hook 中的状态/动作，组件需要时直接使用对应 store/hook，不要为了“纯组件”层层透传 props；避免一个组件传递过多参数。
- 全局组件、全局常量、全局配置等全局性质的内容不要作为 props 或参数层层传递；哪里需要就在哪里直接从对应全局入口获取。
- 多个页面重复出现的 UI 副作用动作，例如复制文本并提示、下载并提示、统一确认弹窗，优先抽成 `web/src/hooks/` 下的全局 hook；不要放进 store，除非它确实是需要共享/订阅的状态。
- 画布相关状态和组件放在 `web/src/app/(user)/canvas/` 内部。
- 页面里只有一个主业务组件时直接写在 `page.tsx`，不要单独拆 `Manager` 组件再传一堆 props。
- 不要新增只做简单转发的组件，例如只 `return <X>{children}</X>` 或只换个名字透传 props；直接在使用处使用真实组件或把逻辑写进当前文件。唯一例外：客户端页面需要独立的 SEO 标题和描述时，可在该路由目录新增只导出 `metadata` 并直接 `return children` 的 `layout.tsx`。
- 新增公开页面时同步加入 `web/src/app/sitemap.ts`；新增需要登录的路由前缀时同步加入 `web/src/app/robots.ts` 的 `disallow`。
- 页面私有 hook 放在对应页面目录下，例如 `admin/assets/use-admin-assets.ts`；只有多个页面真实复用的 hook 才放到外层 `hooks/`。
- 管理后台页面私有组件放到各自页面目录的 `components/` 下，例如 `admin/assets/components/`、`admin/prompts/components/`；不要为了单页面使用放到 `admin/components/` 共享目录。
- 管理后台主题、背景、卡片阴影、表格配色等统一在 `web/src/lib/app-theme.ts`、`AppProviders` 或必要的全局 CSS 作用域中配置；页面私有组件不要自己写 `dark ? ...` 主题分支。
- 组件优先使用函数组件和现有 hooks，不新增大型状态管理方案。
- UI 图标优先使用 `lucide-react` 或项目已经使用的 Ant Design 图标。
- 页面文案保持中文。
- 不要在组件里堆太多无关逻辑；复杂逻辑优先抽成同目录工具函数或小组件。
- 样式优先由组件自己管理；组件私有样式优先使用 Tailwind className 或少量内联 style，不要为单个组件新增大量全局 CSS。
- antd 的 reset 和组件样式优先级高于 Tailwind 工具类：原生 `button` 上直接写 `text-*`、`leading-*` 不生效（会继承 antd 的 14px / 22px），antd 组件根节点上的外边距类（含父级 `space-y-*`）会被组件自身样式覆盖。字号、行高写在内层 `span` 上，间距用父级 `flex` + `gap-*`；确需覆盖 antd 组件样式时用 `!` 前缀。
- 全局 CSS 只放基础变量、全局重置、跨页面通用样式和少量第三方组件必要覆盖；不要在 `globals.css` 堆页面私有样式。
- 代码尽量短小直接，少拆不必要组件，少做多层 props 传递，避免为了抽象堆出更多代码。
- 账号业务数据和账号偏好不得在浏览器持久化；禁止使用 LocalForage、IndexedDB、localStorage 或离线 outbox 保存画布、素材、生成记录、媒体和用户偏好。`localStorage` 只允许保存公告已读等非账号、极小型状态。例外：已登录媒体文件（原图及 thumb/cover/preview 变体）可由浏览器 HTTP 缓存按 `Cache-Control: private, max-age=3600` + ETag 短期缓存，必须带 `Vary: Cookie` 等鉴权相关头且不得 `public`；JSON、工作区和账号数据接口仍为 `no-store`，不得写入任何浏览器存储。
- 页面头部已展示的全局状态指标（如账户余额、算力），内容区不要再重复展示大数字；内容区只保留标题、说明和操作入口，指标可做成可点击跳转到对应 Tab。

## 画布 UI 规范

- 做 canvas 前端 UI 时必须遵循当前画布主题。
- 优先使用 `canvasThemes`、`useThemeStore` 或 Ant Design `ConfigProvider` token。
- 不要硬编码黑白、stone、slate 等颜色导致浅色/深色主题不一致。
- 新增画布按钮、弹窗、浮层时，尽量复用已有工具栏、节点面板、Modal 的视觉风格。
- 画布顶部工具栏和状态信息优先采用极简扁平风格：无边框、无阴影、无胶囊背景，融入整体背景，弱化按钮感，仅保留轻微 hover 反馈，保持简洁现代、低视觉重量。
- 图片节点尺寸逻辑要尊重原始比例，除非功能明确要求自由变形。
- 批量生成、多图展示、助手面板等画布交互要尽量简洁，不要占用过多画布空间。
- 画布内包含输入框、滚动条或媒体控制器的交互区域必须在根节点标记 `data-canvas-no-zoom`，确保鼠标滚轮和指针操作不会被画布缩放、平移逻辑拦截。
- 画布助手的自然语言请求统一由服务端模型判断意图并通过结构化工具调用执行；不得在前端或服务端仅凭「排」「海报」「配置节点」等关键词直接修改画布，也不得将回复正文解析成工具调用。普通对话留在侧栏，澄清回答续接原任务。

## 文档规范

- README 保持简洁，只放项目介绍、核心功能、快速开始和文档入口。
- `docs/index.md` 放给 AI 使用的文档索引，不要再放到 `docs/content/docs/` 内容目录里。
- 详细功能介绍写到 `docs/content/docs/overview/features.mdx`。
- 后续待办写到 `docs/content/docs/progress/todo.mdx`。
- 已实现但还需要用户测试确认的事项写到 `docs/content/docs/progress/pending-test.mdx`。
- `docs/content/docs/progress/pending-test.mdx` 用来记录这个版本实际做了哪些可测试变更；`CHANGELOG.md` 的 `Unreleased` 只保留对这些变更的版本级归纳，避免逐条照搬实现细节。
- 每次 todo 事项完成后，先从 `docs/content/docs/progress/todo.mdx` 移到 `docs/content/docs/progress/pending-test.mdx`，不要直接写进正式功能说明；用户确认测试通过后再更新 `docs/content/docs/overview/features.mdx`。
- 每次任务完成前，都要根据实际变更检查并更新 `docs/content/docs/progress/todo.mdx` 和 `docs/content/docs/progress/pending-test.mdx`；如果功能或待办没有变化，也要确认无需修改。
- 接口响应规则写到 `docs/content/docs/backend/api-response.mdx`。
- 数据库结构写到 `docs/content/docs/backend/backend-database.mdx`。
- 文档不要写过期日期；除非用户明确要求记录具体时间。

## 发版本流程

- 发版本时，先把 `CHANGELOG.md` 的 `Unreleased` 变更整理成新的版本记录，并保留空的 `Unreleased` 标题。
- 按当前版本号提升一个版本，更新根目录 `VERSION`。
- 将当前未提交的代码全部提交到 Git。
- 提交完成后，给当前提交打最新版本号对应的 tag，例如 `v0.0.5`。
- 发版本流程中不要执行编译、测试或构建，除非用户明确要求。

## 项目注意事项

- Adobe 免费号图片与视频试用额度独立，已验证 GPT Image 2 三次、Kling 两次；以官方模型预检为准，图片耗尽只停图片、视频耗尽只停视频，禁止按合计成功次数停用整个账号。失败不能增加成功次数，刷新通用积分不能复活耗尽的模型试用。

- Adobe 通用积分不代表第三方模型剩余试用次数；图片和视频生成前分别检查官方模型额度预检，不能仅凭 408 判断额度、负载或网络出口原因。

- 按用户要求，生产自动部署默认不创建数据备份；只有明确要求备份时才启用 `BACKUP_DATA=1`。

- Go 调用 Node 子进程读取 JSON 时，Node 必须等待 stdout 写入回调完成后才能退出；禁止在 write 后立即 process.exit。验收要覆盖 Linux 管道输出大于 8 KB 的完整性，避免加密结果截断而误报生成会话失败。

- Adobe GPT Image 2 必须保持纯 HTTP 协议，不引入本地或远程浏览器依赖。修复时以项目实际客户端提交、轮询、下载并解码图片为成功标准；Cookie 换 token、拿到任务链接或状态显示 ready 均不能代替出图验证。

- 登录账号的画布、“我的素材”、生成记录、媒体和用户偏好只保存在服务端；浏览器仅保留当前页面生命周期内的内存状态，不提供离线保存。媒体文件允许浏览器 HTTP 私有短期缓存（见上方例外），账号数据仍只在服务端。
- 画布生成的图片和视频只在个人中心“生成记录”中聚合展示，不得混入 AI 生图（`/image`）或 AI 视频（`/video`）页面的工作台记录；这两个页面只展示各自页面产生的记录。
- 用户端 AI 请求只能通过同源后端 `/api/v1/*`；上游 Base URL 和 API Key 只保存在服务端私有渠道配置中，不得写入浏览器持久化。
- 用户对外 API Key 必须只保存不可逆摘要、绑定创建用户和当前企业、仅允许访问 `/api/v1/*` AI 路由；完整 Key 只在创建时展示一次，不得进入浏览器持久化、日志或审计详情。
- 初始化服务端用户偏好监听时必须先记录当前配置快照；公开模型配置、加载状态和部署后页面刷新不得被误判为用户修改并把默认值覆盖回服务端。
- 普通异步视频任务必须由服务端主动查询原渠道并归档结果，不得依赖浏览器持续轮询；只有作品成功归档、后续仍可交付时才能记成功并保留扣费，失败或最长等待窗口内仍不可交付时按创建时固化的扣费来源幂等退款，退款前必须由任务终态和账本共同防止重复返还；独立批量 Worker 管理的生成任务不得被普通任务超时扫描提前结束。
- Docker 静态资源路径目前仍是待办项，文档中不要过度承诺生产部署已经完全验证。

## 生产部署与 Worker

- 完成代码改动与对应文档更新后，默认直接提交本次改动并推送至 `main` 触发生产自动部署，随后跟进 GitHub Actions 与线上健康检查直至确认上线；不要询问用户是否上线或部署，除非用户明确要求暂不部署。
- 新增必填部署配置时，同步提供可重复执行的自动化配置流程；可自动生成的服务端密钥自行生成并保留复用，外部服务密钥通过生产环境 Secrets 注入，不要默认用户已经配置。

- 生产通过 GitHub Actions docker-image.yml → scripts/deploy-production.sh 部署到服务器；该脚本在 API 健康后启动 sibling 容器 infinite-canvas-video-worker（/app/video-worker）与 infinite-canvas-batch-worker（/app/batch-worker），共用同一镜像、.env 与 /app/data。
- Docker Compose 的 worker profile 仅用于本地；不要以为生产 compose up 了就会跑 video-worker。
- 入口 docker-entrypoint.sh 只启动 Go API + Next.js，不会自动拉起 claim worker。
- 本仓库是 GitHub fork，GitHub 可能自动停用 fork 的工作流：推送后 Actions 没有新运行、手动触发返回 `Actions has been disabled for this repository` 时，到仓库 Actions 页点击「I understand my workflows, go ahead and re-enable them」，再推送一次才会构建和部署；停用期间的推送不会补跑。
