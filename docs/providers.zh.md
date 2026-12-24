# 各 agent 的行为说明

English: [`providers.md`](providers.md)

能力对照表在 [README](../README.md#支持的-agent)。这一页解释表里那些容易让人意外的格子，以及背后每个 agent 的真实行为。

## `—` 是什么意思

`—` 表示这个 agent 没有经过验证的原生操作契约。重命名、归档、换目录和删除都直接修改对应 agent 的原生状态，不是 Another 私有标记；Another 只展示当前 agent 真正支持的操作，不会维护一份刷新后消失的私有状态。

Antigravity 的归档就是这样一格：它的存储里根本没有归档这个状态——标注文件只有标题一个字段，旧摘要表也没有对应的列——补上它只能靠 Another 自己记一份，所以这格留着。

## 删除能不能撤销

取决于会话归谁所有，确认框会在你按下之前说清楚是哪一种。

- **Claude Code 和 Pi**：一个会话就是一个文件，Another 会先把这份字节留在手里，按 `u` 原样写回：session ID、路径、修改时间都不变，agent 恢复它就像从没删过。
- **OpenCode V2**：删除由服务端执行，把对话通过 API 推回去只会得到一个新 ID 的新会话——那是复制不是撤销，所以这里没有撤销，弹窗也如实这么写。V1 历史会话共用 OpenCode 列表，但仍按自己的原生能力操作。
- **Antigravity**：一个会话不是一个文件，而是一整个 brain 目录加一份轨迹数据库，动辄几十兆，Another 不会把这么多字节攥在内存里等你反悔，所以这里同样没有撤销。
- **Qwen Code**：一个会话是一份转录，加上跟着它的那几个 sidecar，还有它编辑过的每个文件的备份，理由同上，删除就是删除。
- **CodeM**：一个会话是一份转录，加上 CodeM 在旁边给它开的工作目录——草稿和工具结果都在里面，理由同上，删除就是删除。

撤销机会只在当前列表内有效：Another 不留自己的回收站，按 `Esc` 即刻放弃，如果 agent 已经往同一路径写了新内容，也绝不覆盖。

## 用命令行删除

`another delete <session-id>...` 是 `d` 的非交互形式，走同样的原生删除，记入同一份操作历史。在终端里会先列出将删除的会话并询问，只有 `y` 或 `yes` 表示同意。没有这个询问时（`--yes`、`--json` 或没有终端）必须给出 `--provider` 和完整的会话 ID，实际删除还需要 `--yes`。`--dry-run` 做同样的检查，不改动任何东西。每个会话报告为 `deleted`、`would-delete`、`refused`、`not-found` 或 `failed`；一条失败不影响其余，只要有一条没删掉，退出码就非零。删掉了但没记入历史的会话带 `warning`。

`d` 和 `another delete` 都会拒绝可能正在使用的会话：

- 正在运行的会话及其父会话；
- **OpenCode V2**：该会话或任一子会话在共享服务里有正在执行的轮次，或者无法向服务查询；
- **Claude Code**：存活进程在 `sessions/<pid>.json` 里记为打开的会话；
- **Pi**，以及不写这种记录的 Claude Code 版本：转录在最近 5 分钟内写过。打开着但闲置更久的 Pi 会话检测不到：Pi 不留运行记录，进程列表里也看不到它的参数，删除前请先关掉；
- **Qwen Code、Antigravity、OMP**：它们自己的锁或运行记录标明打开中的会话。

删除 Pi 和 Claude Code 会话时还会检查：索引里的文件现在仍是这个会话，并且解析符号链接后仍在该 agent 的存储目录内。

OpenCode 删除会话时会连同子会话一起删除。其他 agent 只删指定的那一个，留下的子会话会单独列出。

历史只保留最近 50 份删除快照、30 天，所以一次删除超过 50 个 Claude Code 或 Pi 会话时，较早的快照会被挤掉，包括同一次删除里的。

## Claude Code

**退出会话时更新标题**。在 `another setup` 中启用「Claude Code 标题钩子」，或运行 `another integrations install claude-code-title-policy`。钩子在后台运行标题策略，保留用 `/rename` 手工起的标题。状态、移除方式和日志位置见[钩子说明](../integrations/claude-code-title-hook/README.md)。

## Codex

**原生标题来源**。新版 Codex 客户端把显示名称保存在 `threads.name`，通过 app-server 接口的 `thread.name` 返回。旧 `title`、`preview` 字段和 `session_index.jsonl` 可能与它不一致。Another 优先读取原生名称，并将每条名称纳入对应会话的刷新指纹，即使转录没有变化，也能发现改名；无关数据库写入不会让所有转录重新索引。尚无原生名称字段的旧版存储仍使用其旧标题目录。

**改名后回读验证**。改名需要安装支持 app-server 的 `codex` CLI。Another 启动短时元数据服务，调用 `thread/name/set`，再要求 `thread/read` 返回同一会话的新名称；不再自行修改 SQLite 标题字段、旧标题目录或 Electron 状态。原生接口拒绝或回读不符时会报错。回读成功证明名称已持久化，已打开的 Desktop 窗口仍可能需要重新加载会话列表。此适配器暂不支持普通云端 ChatGPT 对话及 ChatGPT 自动标题策略。

**子 agent 会话**。Codex Desktop 派生出的子 agent 会话（fork 线程）只把回答写成 `event_msg`，没有 `response_item` 那一份，用户角色的记录也只剩注入的插件清单。这类会话能正常打开和迁移；它们没有属于自己的提问，标题就取 Codex 记的子 agent 身份，例如 `api_definitions · Wegener the 9th`。

**Guardian 审核**。来源元数据 `{"subagent":{"other":"guardian"}}` 标识内部动作审核。即使有原生名称，也不会被当成用户对话：浏览器及默认列表、搜索、计数均排除这类会话。`--include-subagents` 可显示它们，原生记录及标题保持不变。普通对话即使名为 `Guardian review`，也不会被隐藏。

**ChatGPT 项目名**。工作目录位于 `.chatgpt-projects/g-p-*` 下时，浏览器优先读取 Codex 原生 `projects`／`project_roots` 表中与目录关联的名称，缺少映射时回退到桌面端 `local-projects` 目录。子目录保留相对路径后缀。名称缺失或映射有歧义时仍显示路径，不从对话标题猜测项目名。项目名可搜索，JSON 摘要提供可选的 `project_label`；分组身份、路径筛选、目录操作及恢复仍使用真实 `project_path`。仅元数据发生的变化会在下次索引刷新时更新。

**消息数**。Codex 每轮对话在 rollout 里最多写两遍，列表里的消息数以前把这两份分开数。现在这个数字和会话真正打开时的条数一致，所以升级后 Codex 会话的消息数可能变小。索引会在升级后第一次运行时把 Codex 重新汇总一遍，不需要手动操作。

## Qwen Code

**归档就是一次移动**。Qwen Code 的转录里没有「已归档」这个字段，它把归档会话放在项目自己的 `chats` 目录下的 `archive` 子目录里，会话列表把这两个目录读成两种状态。Another 的归档就是照做这次移动，sidecar 一起走，所以一个会话从两边的列表里同时消失，取消归档拿回来的也是同一个文件，不是副本。

**删除清掉整个会话**。转录（在哪个状态就删哪个）、worktree / PR / prompt ledger 三个 sidecar、`qwen sessions ps` 读的 runtime sidecar、这个会话编辑文件时留下的备份，以及它在项目置顶分组存档里的那条记录——和 Qwen Code 自己删除时清的是同一批。

**正在运行的会话会被拒绝**。Qwen Code 用转录旁边的 runtime sidecar 标记活着的会话，并且拒绝归档这样的会话；Another 读同一份 sidecar，归档和删除都拒绝——进程正在往这个文件追加内容，把文件从它下面挪走会丢掉正在进行的这一轮。sidecar 如果是另一台机器写的，一律按「活着」处理：本机的 pid 说明不了那边的进程。

**Off-chain 标题与 `.title.json` sidecar**。即使 `custom_title` 写在不同于最新消息链的 off-chain 分支或 `.title.json` sidecar 里，Another 也会正确回读，原生改名时会同步更新对应标题状态。运行 `another integrations install qwen` 会写入后台分离执行的 `another title-policy qwen` Stop 钩子，避免后台命名阻塞交互回合。

## Antigravity

**改名会显示在 Agent View。** Agent View 从 `conversation_summaries.db` 的 `raw_summary` 记录里读标题，所以改名除了写标注文件和 `title` 列，也会改写记录里的两处标题。记录的其余内容逐字节保留；Another 解析不了的记录原样不动。

## Crush

**按项目存放的 SQLite 数据库**。Crush 在全局 `projects.json` 登记项目与数据目录，每个工作区会话保存在 `<project>/.crush/crush.db`（SQLite WAL）。Another 直接读写该 schema，使用 `crush --session <id>` 恢复（数据目录不在 `<project>/.crush` 时附加 `-D <dataDir>`），通过 `crush session rename`／`delete` 并在 CLI 不可用时回退 SQLite 执行重命名与永久删除（不支持归档、换目录和删除撤销）。

**自动标题**。在 `another setup` 打开 **Crush 标题钩子** 或运行 `another integrations install crush`，会把后台 `another-title-policy` 钩子并入共享 `crush.json` 的 `hooks.TurnEnd`（保留原有注释与配置）。

## OMP

**会话文件、256 字节头部槽位与 `history.db`**。oh-my-pi（`omp`）的会话 JSONL 第一行保留了定长 256 字节标题槽位，同时记录 `title_change` 事件并在 `history.db` 的 `session_titles` 表保留标题索引。原生重命名会三处同步写入，使用 `omp --resume <id>` 恢复；删除会永久移除会话文件与 `session_titles` 记录。

**自动标题**。在 `another setup` 打开 **OMP 标题扩展** 或运行 `another integrations install omp`，会在 OMP 扩展目录安装 `another-title-policy`（`integrations/omp-title-policy/`）。扩展在 `agent_end` 调用 `--suggest`，通过 `pi.setSessionName` 写入标题并用 `--mark` 登记受管理状态，手工改过的标题会被保留。

## CodeM

**会话属于哪个目录，目录名是一段哈希**。CodeM 把转录放在「会话启动目录的 sha256 前 16 位十六进制」命名的目录下，`codem --resume <id>` 也只在当前工作目录的哈希里找。所以 Another 给出的恢复命令一定以 `cd` 开头：换个目录执行只会直接报错，不会打开别的会话，更不会新建一个。这也是为什么会话归属的目录要从转录自己的 header 里读，而不是从路径反推——哈希不可逆。

**换目录因此缺席**。把会话挪到另一个目录，意味着把文件挪进另一段哈希并改写 header。CodeM 自己没有这个操作，Another 不会替它发明一个。

**重命名和归档都是原生能力**。当前 CodeM 会把 `/rename` 持久化为转录中的 `session_renamed` 记录，归档则会把转录移入项目的 `archived/` 目录。Another 读写同一种记录，也执行同一种可逆移动，不保存私有别名或归档标记。

如果会话原来记录的工作目录已被移动，或变成物理路径哈希不同的符号链接，CodeM 的默认查找无法再从该目录找到旧转录。Another 现在会通过一个只指向原项目哈希目录的 `LINCO_SESSIONS_ROOT` 桥接，让 CodeM 自己读取并继续写入原转录和 scratchpad；其他项目哈希下的同名 ID 不会暴露给它。

**注入的对话轮不会被带走**。CodeM 会把加载的 skill 和提醒当作完整的用户消息写进会话，外面包一层 `<system-reminder>`。那是 CLI 在跟自己的模型说话，不是人说的话，迁移时留在原地。

**飞书客户端发起的会话就是普通会话**。从飞书发起的对话写进同一个存储，id 形如 `sess_feishu_p2p_…`，一样能列出、打开、迁移。存储根目录下那些散着的 `sess_*.json` 是客户端自己的会话记录，不是转录，不会被索引。

## Doubao

**同一账号、同一会话。** 豆包客户端 Work 对话和 CLI 对话共用原生会话 ID，在 **Doubao** 下只显示一次。适配器将所选客户端账号的 Work 会话与本地会话目录、`doubao --list` 交叉核对；仅凭本地目录不能证明会话仍然活跃。普通聊天和企业机器人条目不纳入。

**显式启用的云端适配器，目前限 macOS。** 发现、读取转录、改名需要联网及已登录的豆包桌面客户端。Another 从 Chromium `Local State` 读取当前配置目录；也可以用 `DOUBAO_PROFILE` 明确指定，不会认证失败后换到其他账号。Cookie 通过 macOS 钥匙串在内存中解密，不由 another 保存。CLI 和客户端应登录同一账号。

**只装了 CLI 的机器**。没有桌面配置目录且未设 `DOUBAO_PROFILE` 时，another 改走已登录的 `doubao` CLI：用 `doubao --list --all --json` 发现会话，`doubao --export` 读取转录，`doubao rename`、`doubao delete --yes` 改名和删除，不读取任何凭据。CLI 没有归档命令，这种模式下不提供归档。只要存在桌面配置目录（哪怕已失效），就仍按上面的桌面契约处理，不会换账号。

**原生操作。** 改名调用豆包原生 thread update 接口，回读一致后才报告成功。支持原生云端归档／取消归档和永久删除（删除不可撤销）。安装 CLI 后可用 `doubao --resume <id>` 恢复，CLI 会话通过 `doubao --list --all --json` 读取工作目录。支持导出和迁出；不支持导入、重定位。CLI 会话缺少可信工作区证据时不会猜项目路径，可用 `--all` 查看。

**自动标题。** 先通过 `another setup` 配置标题模型，再启用：

```sh
another title-policy doubao --enable --background
another title-policy doubao
another title-policy doubao --disable
```

可选的 macOS LaunchAgent 通过系统通知监听原生日志文件变更。客户端成功的 `on_message_session_end`、CLI 的 `im_task_finished` 事件只触发对应会话命名，不做定时扫描或网络轮询。这是已观察到的原生遥测信号，不是公开 hook。模型返回、原生写回并更新会话列表后，客户端和 CLI 都能看到新标题；生成仍需时间。启动从现有日志末尾监听，不回放旧对话；another 命名后被手动改过的标题会保留。关闭会移除后台任务并停止自动命名。开发测试将以上命令中的 `another` 换成 `another-dev`。

只有 `test` 之类的简短开场也会用中性主题生成合规标题，不根据助手的建议臆造开发任务。状态保留有界诊断，不保存对话正文，并始终显示最近一次受管理的标题，即使后续跨客户端事件没有改名。模型请求失败时保留原生标题，后续完成事件可重试；监听器停止期间的事件不会自动回放。

## Grok Build

**三份存储**。都在 `$GROK_HOME`（默认 `~/.grok`）下，Another 统一列在 Grok Build 下，列表里不区分来源。`grok` CLI/TUI 写哪一份取决于安装方式：

| 存储 | 由谁写入 |
| --- | --- |
| `sessions/<百分号编码的 cwd>/<id>/`（`summary.json`、`updates.jsonl`） | 公开安装脚本 `https://x.ai/cli/install.sh`（以 1.0.116 验证）。这是 Grok 用户手册记载的布局。目录名编码过长时改用短名，原路径写在 `.cwd` 文件里 |
| `agent-host/sessions/<id>/`（`meta.json`、`session.sqlite`） | 统一版 `https://x.ai/cli/unified/install.sh`（以 2.0.25 验证） |
| `agent-host-daemon/sessions/<id>/` | Grok Build 桌面应用，CLI 看不到 |

同一个 home 可能同时有多份，比如从公开版换到统一版之后。同一会话 ID 在两份 CLI 存储里都有时，显示 `agent-host` 那一份。统一版能列出并删除经典布局的会话，但对自己没有副本的经典会话拒绝重命名。

| | 浏览、搜索、预览、迁出 | 迁入 | 恢复 | 重命名 | 删除 | 归档 |
|---|:---:|:---:|:---:|:---:|:---:|:---:|
| CLI/TUI 会话 | ✓ | ✓ | ✓ | ✓ | ✓ | — |
| 桌面应用会话 | ✓ | — | — | — | — | — |

**显示什么**。用户的提问和模型的可见回复。经典布局读 `updates.jsonl`，带每条消息自己的时间；`/rewind` 撤回的回合不显示，压缩之前的回合保留，子代理会话挂在发起它的会话之下。agent-host 布局读会话的回合列表，与 `grok export` 打印的是同一份记录。它保留压缩之前的回合，因此这些内容同样可预览、搜索、导出和迁移。会话没有回合列表时（验证过的那个桌面应用会话即如此），Another 改读消息列表；那是模型的上下文，Grok 从中压缩掉的内容在这里也看不到。工具调用、工具结果、推理、图片、系统提示和注入的上下文不纳入；附带的图片可能在提问里保留 `[Image #1]` 占位符。从未有过回合、已归档和已删除的会话不列出，读不出来的会话也不列出。经典版在 dashboard 里归档不会在会话文件上留标记，Another 仍会列出它，`grok sessions list` 也是如此。

**改动都经由 `grok`**。恢复是 `grok --resume <id>`；Another 读取的不是 `~/.grok` 时，命令里会带上 `GROK_HOME`。迁入和重命名启动 `grok agent --no-leader stdio`，使用 Grok 未公开文档的 `_x.ai/session/import` 与 `_x.ai/session/rename` 扩展；删除执行 `grok sessions delete <id>`，不可撤销。三者都需要 `PATH` 里有 CLI，且都不调用模型。重命名和删除只作用于当前 Grok home 里的会话。

**正在使用的会话**。`active_sessions.json` 里列出的进程仍在运行时拒绝删除；macOS 与 Linux 上，统一版的会话锁被持有时也拒绝。无界面运行的 `grok` 不会写入该文件，经典版也不持有锁。**经典布局里用 `grok -p` 运行的会话，以及 Windows 上的任何会话，Another 无法确认没有 Grok 进程占用**，删除前请先自行关闭。

**自动标题**。在 `another setup` 中打开「Grok Build 标题钩子」，或运行 `another integrations install grok`。Another 只写一个自己的文件 `$GROK_HOME/hooks/another-title-policy.json`，里面是一个 `Stop` 钩子；移除适配器即删除该文件。每个回合完成后，钩子在后台执行标题策略。用 `/rename` 起的标题保留。Another 命名过的会话，Grok 不再自动改标题，因为它把新名字当作手工标题。桌面应用的会话不命名。

**文件夹信任**。交互式 Grok 会话只在受信任的文件夹里运行这个钩子，主目录视为受信任。装了钩子之后，Grok 在打开其他文件夹时会先询问是否信任；如果你原本没有任何钩子，会第一次看到这个询问。无界面的 `grok -p` 直接运行钩子，不询问。

Grok 也会运行 `~/.claude/settings.json` 里的钩子。Another 的 Claude Code 钩子能识别出 Grok 会话，在那里什么也不做。

**迁入的会话**。迁移进入已安装的 `grok` 所用的那份 CLI 存储。两个版本都不保留 Another 的迁移标记，因此 Another 把它写进会话目录里的 `another-migration.json`；agent-host 的导入还会丢掉逐条消息时间，也记在这个文件里。删除会话时一并删除。

## 子会话

子会话默认不在列表里，因为可以从父会话走到它。父会话已经不在索引里时这个前提就不成立了，这类子会话会直接显示在列表中——否则只有知道 ID 才找得到，和丢了没区别。父会话重新出现后它自动回到子会话。完全没有记录父会话的子线程保持隐藏：Codex 的 guardian 线程就是这样，它们是对某次请求动作的机器评估，不是谁的对话。

**委派运行**。一个工具让某个 agent 替另一个 agent 干活时（例如 OpenCode relay 启动 Antigravity 的 print 会话），留下的是普通的顶层会话，因为干活的 agent 不知道有父会话。启动方可以在首条提示词的第一行写明：

```
[another:delegated parent=opencode:ses_123]
```

`parent` 以 `provider:id` 指明发起会话，可以省略。agent 自己加在前面的模式命令（如 Antigravity 的 `/plan`）会被跳过；标记出现在提示词其他位置不起作用。这样的会话是所指父会话的子会话，父会话可以属于另一个 agent，并遵循上面的规则：父会话在索引里就隐藏，不在了就列出，没写父会话则保持隐藏。没有原生标题时，标题取自标记之后的提示词。目前 Antigravity 会话支持这个标记。

## 目录已不存在的会话

会话所在目录已经不存在时，行内会标出来——重整过工作区之后，这类会话仍能浏览和迁移，但恢复命令会落在一个不存在的路径上。
