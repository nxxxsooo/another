<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/another-motion-static.jpg">
    <img src="docs/assets/another-motion.gif" width="100%" alt="another 原生 coding agent 会话管理器；紫绿标志短暂分裂出霓虹色通道，随后恢复原状">
  </picture>
</p>

<p align="center">
  <strong>简体中文</strong> · <a href="README.en.md">English</a>
</p>

<p align="center">
  <a href="https://github.com/nxxxsooo/another/releases"><img src="https://img.shields.io/github/v/release/nxxxsooo/another?style=flat-square&color=6B50FF" alt="最新版本"></a>
  <a href="https://github.com/nxxxsooo/another/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/nxxxsooo/another/ci.yml?branch=main&style=flat-square&label=build&color=29D398" alt="构建状态"></a>
</p>

<p align="center">
  所有 coding agent 的会话，集中在一处，也能在任一 agent 里继续。
</p>

<p align="center">
  <img src="docs/assets/tui-preview.svg" width="100%" alt="another TUI 展示多个 coding agent 的会话列表和目标 agent 选择器">
</p>

每个 coding agent 都把历史存在自己的格式、自己的目录里。`another` 把它们读进同一个本地列表：按对话内容找到会话，在原 agent 里恢复、改名、归档或清理，还能在你正在用的 agent 里 @ 引用它，之前定过的事不用再解释一遍。

模型用完额度，或者当前工作更适合另一个模型时，`another` 也能把会话本身写进目标 agent 的原生存储，在那里直接打开继续，而不是粘贴一份摘要。

## 功能

- **一个列表管所有 agent**：浏览、搜索、预览、恢复、重命名、归档、删除和换目录。
- **跨 agent @ 引用**：在当前 agent 里引用任一 agent 的旧会话——Claude Code 和 Qwen Code 直接在 `@` 里列出，OpenCode 通过 `@another`；按 agent 单独开启。
- **可读的会话**：`another context` 输出有长度上限的 Markdown 摘录供 agent 阅读；`another export --format markdown` 导出完整对话。
- **会跟进的标题**：自动标题随会话推进更新；你自己起的标题不会被改。
- **原生迁移**：按目标 agent 的原生格式写入，不是粘贴一份摘要。
- **十四个 agent**：Pi、Codex、Claude Code、Cursor、OpenCode、CommandCode、CodeM、Hermes、Qwen Code、Antigravity、Crush、OMP（oh-my-pi）、Doubao 和 Grok Build。
- **项目聚合**：默认只看当前 Git 项目，并把主工作区与所有已登记 worktree 的会话放在一起；按 `f` 可切换到全部项目，按 `g` 可按日期或 worktree 分组。
- **迁移后校验**：重新读取每次写入，比较内容摘要；不一致时回滚，来源会话始终保持原样。
- **中英双语界面**：默认跟随终端 locale，也可以在 setup 里固定为 English 或中文；与标题语言各自独立。
- **本地运行**：私有 SQLite 索引（`~/.cache/another/`，Windows 下为 `%LOCALAPPDATA%\another`）会在重新扫描时跳过未变会话。每次列出和搜索（包括 `/ref` 和 `@` 引用）都会先与本机各 agent 的存储对齐，标题、新会话、移动和删除都是最新的。多数 agent 读取本地原生存储；Doubao 为显式启用的云端适配器，需要已登录的 macOS 客户端或 CLI，以及网络。
- **重复源仲裁**：同一个会话 ID 同时留在新旧项目目录时，优先选择含真实消息的 transcript，不让较新的空状态快照覆盖标题、路径和消息数。

## 安装

macOS 和 Linux：

```bash
# Homebrew
brew trust nxxxsooo/tap
brew install nxxxsooo/tap/another

# 安装脚本
curl -fsSL https://mjshao.fun/another/install.sh | bash && export PATH="$HOME/.local/bin:$PATH"
```

Windows（PowerShell）：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://mjshao.fun/another/install.ps1 | iex"
```

Windows 脚本把 `another.exe` 装到 `%LOCALAPPDATA%\another`，并加入用户 `PATH`；装完重开一个终端即可。

脚本安装会尝试添加 shell alias `a='another'`；Homebrew、手动下载和源码安装在首次交互运行 `another` 时补装，避免 Homebrew 安装沙箱写到临时 HOME。已有同名命令、函数或 alias 时跳过，不覆盖；重复安装不会重复追加。支持 Bash、Zsh、Fish 和 PowerShell，打开新 shell 后生效。也可运行 `another aliases install` 手动补装；PowerShell 7 可指定 `--shell pwsh`。

本地开发用 `make install`，安装 `another-dev` 并尝试添加 `a-dev`、`adev` 两个快捷名，均指向 `another-dev`，各自遇到冲突就跳过；`a` 始终留给正式版。

Homebrew 6 要求先信任第三方 tap，否则会拒绝安装。旧版 Homebrew 不认识 `brew trust`，可跳过这一行，直接安装。

安装脚本会在默认目录不在 `PATH` 时，把它持久化到当前 shell 的启动文件（zsh 为 `~/.zshrc`）。命令末尾的 `export` 让当前终端也立即生效；这一步必须由启动安装脚本的 shell 执行，脚本的子进程无法修改父 shell，SSH 与本机终端在这里没有区别。

<details>
<summary><strong>安装报 <code>undefined method 'run'</code></strong></summary>

Cask 用 `postflight_steps` 去掉下载后的 quarantine 属性，这个写法需要 Homebrew 6.0.16 或更高版本。看到

```text
Error: Cask 'another' definition is invalid: undefined method 'run' for an instance of Homebrew::InstallSteps::DSL
```

说明本机 Homebrew 太旧。通常不是没升级，而是升级被卡住了——`brew update` 如果打印过 `Could not 'git stash' in /opt/homebrew`，它抓完新版本就中止了合并，源码一直停在旧版；此时官方 cask 也会成片报 `undefined method 'command_wrapper'`。先确认 `/opt/homebrew`（Intel 机器为 `/usr/local/Homebrew`）里没有要保留的本地改动，然后重置并升级：

```bash
cd /opt/homebrew
git status
git reset --hard origin/HEAD
brew update
brew install nxxxsooo/tap/another
```

已经信任过的 tap 不需要再 `brew trust` 一次。

</details>

<details>
<summary><strong>从源码安装</strong></summary>

需要 Go 1.25 或更高版本：

```bash
go install github.com/nxxxsooo/another/cmd/another@latest
```

</details>

<details>
<summary><strong>手动下载</strong></summary>

从 [Releases](https://github.com/nxxxsooo/another/releases) 下载对应 `darwin`／`linux`、`amd64`／`arm64` 的压缩包（Windows 为 `windows` 的 zip 包），用 `checksums.txt` 校验后，把二进制文件放到 `PATH`：

```bash
shasum -a 256 -c checksums.txt --ignore-missing
tar -xzf another_*_darwin_arm64.tar.gz
install -m 755 another ~/.local/bin/another
```

Windows 上解压 `another_*_windows_amd64.zip`，把 `another.exe` 放到 `PATH` 中的目录（安装脚本默认用 `%LOCALAPPDATA%\another`）。

</details>

确认 `~/.local/bin` 或 Go bin 目录在 `PATH` 中，然后运行：

```bash
another
```

首次运行会打开 Charmtone 配置界面。第一页顶部用 `←→` 选界面语言：**Auto**（默认，跟随终端 locale）、**English**、**中文**；按下即时重绘，选错当场就能看见。按 `↑↓` 移动，按 `Space` 开关 agent，按 `Shift+↑↓` 调整它们在来源、去向和 `providers` 中的顺序，再按 `Enter` 继续。持续实测的六个 agent、Crush、OMP 和 CodeM 在同一列表中平铺，首次运行不预选任何 agent。Cursor、CommandCode 和 Hermes 只在已有配置启用它们时出现，方便老用户继续使用或关闭。第二页可以选择一个已安装的 agent，用于生成 AI 标题建议，默认关闭。启用了 OpenCode、Pi、Antigravity、Qwen Code、Claude Code、Crush、OMP 或 Grok Build 时，这一页还会出现各自的标题适配器行：按对应按键打开，another 才会把适配器写进该 agent 的配置目录，那行同时写明将写到哪个文件、里面现在是什么。之后可随时运行 `another setup` 修改配置。

通过 SSH 使用 Ghostty 时，终端通常只转发 `TERM=xterm-ghostty`，不会转发 `COLORTERM`。`v0.13.3` 起 another 会直接识别这种环境并保留完整配色，同时仍遵守 `NO_COLOR`。

从 `v0.15.6` 起，主界面和设置页每两秒复测终端尺寸并重新输出完整画面，以修复残影和遗漏的尺寸变化；定期重画不会先清空屏幕。终端支持焦点通知时，切回窗口会立即清屏重绘，失焦期间暂停定期重画；进程恢复时也会立即修复。仍有显示异常时可按 `Ctrl+L` 强制重绘，当前输入、选择和弹窗会保留。重绘不重新扫描会话或刷新索引，刷新数据按 `s`。

### 更新

```bash
brew upgrade another                     # Homebrew
curl -fsSL https://mjshao.fun/another/install.sh | bash && export PATH="$HOME/.local/bin:$PATH"  # 安装脚本
go install github.com/nxxxsooo/another/cmd/another@latest                                      # 源码安装
```

Windows 下安装脚本的等价命令（`another update` 能判断出安装来源时会替你执行）：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://mjshao.fun/another/install.ps1 | iex"
```

也可以直接运行 `another update`；another 会根据当前二进制的位置选择 Homebrew、安装脚本或源码更新说明。已安装的二进制不会自动跟随仓库变化。

## 使用 TUI

```text
Enter     用原生 agent 恢复选中的会话
H         在 Herdr 打开选中的本机 OpenCode 会话，保留 another 界面
→         把选中的会话迁移到另一个 agent
←         选择来源 agent
↑ / ↓     在会话或选择器条目间移动
Space     预览会话
f         在当前项目和全部项目之间切换
r         在来源 agent 的原生标题存储中重命名；有标记时给整个标记集重起标题
Ctrl+L    重绘画面，保留当前输入和选择
Tab       已配置 AI 标题且建议到达时，接受建议
m         把会话复制或搬到另一个项目目录
a         归档当前会话（有标记时作用于整个标记集）；再次按 a 继续归档下一条
x / X     切换单条标记 / 范围标记或当前屏全选、全清
d         明确确认后删除（有标记时作用于整个标记集）
u         撤销最近一次归档或可原样恢复的删除；Esc 关闭撤销提示
h         打开操作历史：another 归档/重命名/删除过的会话，最新在前，回车撤销其一
/         搜索标题和标准化后的会话正文（`path:目录 文本` 只搜该子树）
t / T     时间窗收窄 / 放宽：90 天 → 30 → 7 → 3 天 → 48 小时 → 24 小时 → 全部时间（按最后一条消息滚动计算，顶栏始终显示当前时间窗）
s         刷新本地索引
Esc       关闭选择器或临时状态
q         退出
```

从 `v0.20.0` 起，重命名和删除改到 `r` 和 `d`，刷新改到 `s`。原来的 `Ctrl+R`、`Ctrl+D` 和 `Ctrl+T` 仍然可用。

安装 `hc` 且 Herdr 窗口已运行时，`●` 表示本机存活终端报告了完全相同的 OpenCode 原生会话 ID（启动时及按 `s` 时检查）。大写 `H` 会重新核对并聚焦该终端；仍可能需要在 OpenCode 内切换标签。没有存活匹配时，用原生恢复命令新开 Herdr 标签，明确放入当前本机空间；当前空间是远程时使用第一个本机空间。工具缺失、探测失败或匹配不唯一时会报错，不会退而重复启动。远程终端及其他 agent 不在此功能范围；`Enter` 行为不变，不安装设置或钩子。

在 Herdr 里同时使用 ghost-complete 时，按 `Enter` 恢复会话会让 Herdr 显示该会话的项目目录。要在 agent 退出后恢复为 shell 当前目录，在 `~/.zshrc` 加载 ghost-complete shell 集成的那一段之后加一行：

```sh
(( $+functions[_gc_chpwd] )) && add-zsh-hook precmd _gc_chpwd
```

界面语言与标题语言是两个独立设置，`auto` 的含义也不同：界面的 `auto` 读终端 locale（`LC_ALL` → `LC_MESSAGES` → `LANG`），`zh` 开头走中文，其余一律英文；标题的 `auto` 看会话内容。CLI 的 `--help`、参数说明和错误信息始终是英文。迁移到 Pi 时补写的那句衔接语（原会话以 assistant 结尾时才写）跟随界面语言，两种写法都能在读回时识别并剥离。

TUI 运行期间会把终端标题设为 `another`（setup 页为 `another setup`），退出时改回当前目录，把终端交给目标 agent 时改成那个 agent 的名字——标签页上写的始终是此刻真正在跑的东西。

在命令模式下，`ａ`、`／`、`？` 等全角按键也能触发快捷键。文本框会保留输入的原字符。

在 macOS 上，TUI 会在启动、离开文本框，以及终端报告重新获得焦点时切到英文键盘。需要在文本框里输入中文时，可以手动切换。退出或进入目标 agent 前，TUI 会恢复启动时的输入源。

在 Linux 上，`c` 复制 resume 命令依赖 `xclip`、`xsel` 或 `wl-clipboard`。无头机器通常一个都没有，这时 another 会直接说明剪贴板不可用，而不是谎报已复制；命令仍留在屏幕上，可以手动选中。

迁移完成后，界面会先显示准确的恢复命令。按 `Enter` 把终端交给目标 agent，按 `c` 复制命令，或按 `Esc` 留在会话列表。

TUI 打开时就在你所在的目录：Git 仓库读作仓库本体加上所有已登记 worktree，普通目录读作该目录及其下的一切（其中的子项目也算这一条线的一部分）。顶部始终显示当前范围——`this project` 或 `this tree`——搜索也沿用该范围，按 `f` 在「这里」与「全部项目」之间切换。所在目录自己没有会话时不会自动跳到全局，如实显示为空。同一窗口宽度下，切换范围保持去向按钮的位置固定，会话计数在预留区域内居中。

一个项目不等于一个目录。当列出的会话确实分布在多个目录时——worktree、monorepo 的子树——行内会出现目录列：和 agent 一样是一枚按路径着色的标签，写着相对于项目根的那一段（`.worktrees/delete-undo`、`packages/api`，位于项目根的会话写项目根自己的名字），共有的前缀不会占掉标题的宽度。列宽只由终端宽度决定，不随载入的内容变：切换范围、过滤 agent、翻页时，每一列都留在原地，放不下的标题和路径以 `…` 截断。目录已不存在时保留路径、去掉颜色。所有会话都在同一个目录时，这一列不出现。在「全部项目」下，这一列读的是整段路径：默认以家目录为基准，取末尾 3 段；列宽不够时先丢掉最长的中间段（`projects` 这类通用名），保住项目自己的名字和它所属的那一层。基准和段数可用配置项调整，见「配置和索引」。

按 `g` 在三种视图之间循环：不分组、按日期、按 worktree，底部会写明当前落在哪一种。分组只是对已加载页面换一种看法，不会重新查询，光标下的会话也仍然在光标下；光标不会停在打开的分组带上。整份列表只有一组时不分组——一条盖住全部的分组带，说的是每一行都已经共有的东西。

按 `z` 折叠光标所在的那一组：会话行收起来，分组带留在原处并继续写着它的会话数，行首多一个 `▸`；光标随之停在这条带上（带上的光标画在和其他行同一个位置，所以看得见），再按一次 `z` 展开，光标回到该组的第一条会话。折叠按分组本身记录，切换分组方式绕一圈回来，那一组还是折着的。每一组都可以折起来，列表只剩分组带也是一种看法；这时绑定会话的键（打开、预览、改名、删除）什么都不做，不会去作用在看不见的会话上。

按日期分组把列表切成今天、昨天、本周早些时候、本月早些时候和更早。分组带按日历天划分，不是按 24 小时：昨晚 23:50 和今早 00:10 相隔二十分钟，却分属两天，而这正是「昨天」这个词要回答的问题。分组带说了是哪一天之后，时间列只回答它没说的部分——今天给时长（`7m`、`13h`），昨天给时钟（`22:17`），再往前给日期（`Aug 1`）。这一列保持原宽，按 `g` 只改变格子里写什么，不改变标题从哪里开始；只有手机宽度的终端才会收窄它。

按 worktree 分组时，每棵树有一条自己颜色的分组带，写着树名和会话数，它的会话排在带下面；记录在子目录里的会话算进所属的那棵树，不会单独成组。树按各自最新的会话排序，刚离开的活儿仍然在最上面，组内依旧按时间倒序。这时目录列保留位置，只写分组带没说的部分：位于树根的会话这一格留空，位于子目录的会话写出不同的那一段，比如它真正跑在的 `internal/tui`；日期分组不动这一列，因为分组带说的是时间，不是位置。三种视图共用同一套列位置，切换时没有任何一列移动。

底部只列每条会话都用得上的那几个键，最后一个是 `?`。按下去是完整键表，按当前 agent 真正支持的操作过滤——不支持归档的 agent 不会列出归档。终端放不下整张表时它会滚动，而不是把键截掉。

终端窄于 64 列时（比如在手机上通过 SSH 连回电脑），每行把其他列省下的宽度让给标题：只选了一个 agent 时不再显示 agent 标签，顶部已经写了；消息数只留数字；按日期分组时去掉标题开头的 `MMDD｜`，分组带已经说明了时间。底部改为分两行显示选中会话的完整标题，包括这段前缀。更宽的终端保持上面描述的布局。

## @ 引用

OpenCode 原生斜杠补全中，裸 `/ref` 的第一次 Enter 接受命令补全，再按一次 Enter 才打开菜单；也可以输入带末尾空格的 `/ref ` 后按 Enter。升级后运行 `another integrations install opencode --kind recall` 安装或刷新引用／盯会话插件。

在 setup 第二页打开 `<agent> 会话 @ 引用`，或运行 `another integrations install claude-code opencode qwen --kind recall`。another 会把自己的 MCP 服务器（`another mcp`）注册到该 agent，agent 通过它读取当前项目的会话——来自 another 索引的所有 agent：

- **Claude Code** 和 **Qwen Code** 直接在 `@` 选择器里列出当前项目最近的会话。选中后，agent 收到一段有长度上限的摘录：标题、agent、日期，以及对话的开头和结尾几轮（最多 24,000 字符）。
- **OpenCode V2** 的 `@` 选择器只列 skill，不列 MCP 资源（[anomalyco/opencode#61071](https://github.com/anomalyco/opencode/issues/61071)），所以 another 同时安装一个 `another` skill：`@another 那个 webhook 重试的会话` 会让 agent 找到并读取同样的摘录。

OpenCode 的引用集成还会安装 another 的 **`/ref` 菜单**：`Enter` 选中会话，进入一个可选多行备注／发送框；Enter 发送，Shift+Enter 换行，Esc 取消，不再另弹确认。`Alt+P` 轮换 provider，`Ctrl+A` 切换当前项目与全部项目，全部项目下 `Alt+O` 搜索并只看某一个项目（含子目录）；`/ref <keywords>` 全文搜索，`/ref --all [keywords]` 从全部项目开始。当前会话不列入选择器。新对话中的引用等待你的第一条消息，已有对话则继续执行。`●` 由 OpenCode 自己的状态标记正在执行的会话；`Ctrl+W` 盯住或取消盯住 OpenCode 会话，空闲或忙碌都可以，`盯` 表示由当前对话监督的成员。同一共享服务器上的任意 OpenCode 会话均可被盯，其他 agent 的会话只可引用；跨项目盯会话先确认。服务器插件把组保存在该服务器实例的插件存储中，TUI／插件重载后仍保留；成员从忙碌转为空闲、等待权限／问题回答或出错时，监督会话收到排队的汇报卡片，不作为用户指令，并通过 `another context <id> --provider opencode --all` 读取成员内容。已删除的监督者和成员自动清理。盯会话不依赖 Herdr 或打开的终端；standalone OpenCode 服务器的组和事件相互独立。完整按键与交付语义见[引用与盯会话设计](docs/ref-and-watch.md)。

OpenCode 桌面版里同样有 `/ref`：弹出可搜索的会话列表，可切换当前项目／全部项目、按 provider 筛选，全部项目下还可按项目筛选，`●` 标出正在执行的会话，眼睛按钮盯住或取消盯住 OpenCode 会话。在过滤框里按 Enter 引用高亮的会话，⌘Enter 或「Search messages」做全文搜索。选中后先进入备注步骤，标题是所选对话当前的标题，预览显示它的对话轮次并停在最新处（⌘Enter 附加，Esc 返回）；Shift+Enter 或行上的引用按钮可跳过备注直接引用。会话内容作为引用卡片附在输入框上方，备注写入输入框，输入框获得焦点，不会自动发送，你写好自己的话后一起发出。桌面版连着其他 OpenCode 服务器时，范围下拉里会列出它们，选中即可引用那台服务器上的对话，那边不用安装任何东西；全文搜索和盯会话仍限当前服务器。桌面版的 `/ref` 只能在已有对话里用；插件首次加载时，桌面版会请你启用 another sessions。

如果你在不同目录继续被引用的工作，recall skill 会把当前 OpenCode 会话移到摘录中原始的 `Project:` 目录，并先读取该目录的 `AGENTS.md`。其他 agent 会请你先 `cd` 到那里再重新启动。如果不确定你是要继续工作还是仅作参考，会先询问。

MCP 服务器只看启动时所在的项目——仓库及其 worktree，或该目录及其下级——其他项目的会话一律当作不存在。它只读，不提供工具；盯会话不会扩大 MCP 的读取范围。Claude Code 通过它自己的 `claude mcp add --scope user` 注册；OpenCode 和 Qwen Code 的配置文件里只加一项，注释、顺序和格式都不动，`another integrations remove --kind recall` 会原样撤掉。你引用的内容会发给该 agent 使用的模型。

命令行也能拿到同一段摘录：

```bash
another context <session-id>                       # 有上限的 Markdown 摘录
another export <session-id> --format markdown -o - # 完整对话
```

## 换目录

同一个 agent，换一个工作目录继续：新开的 worktree、搬过位置的仓库、或者本来就该在隔壁项目里做的事。按 `m` 输入目标目录——输入框下方会列出当前仓库的 worktree、补全正在输入的路径，并给出最近用过的项目目录；`↑↓` 选中一项，`→` 或 `Enter` 把它填入输入框。`Tab` 在两种语义之间切换：

- **移动**（默认）：会话本身换目录，原目录不再有它；
- **复制**：原会话留在原地，目标目录里多出一份可以继续的会话。

命令行默认移动，加 `--fork` 显式复制；原有的 `--move` 仍可使用，但不能与 `--fork` 同时传入。TUI 每次打开都默认移动；选中的会话只要有一条不支持移动，就只提供复制。

这不是迁移。迁移会把对话经可移植格式重写一遍，工具调用和 reasoning 会在这一步丢掉；换目录走的是各 agent 自己的原生操作，内容原样保留：OpenCode V2 调用官方的 `fork` 和 `move` 接口，Pi 逐行复制自己的会话文件、只改写文件头里的 `id` 和 `cwd`。没有经过验证的原生契约的 agent 会如实报告不支持，而不是用重写冒充搬家。

每次换目录都会回读校验后才报告成功：OpenCode V2 比对会话行里的目录，Pi 比对内容摘要。正在执行一轮的 OpenCode V2 会话会把移动放进自己的队列，等这一轮结束后再生效；another 会把它报告为“已排队”而不是失败，移动生效后列表会显示新目录。移动模式只有在新文件校验通过之后才删除原文件；复制模式如果目标建不起来，不会在源目录留下半个副本。目标目录默认必须真实存在——写错一个路径应该当场失败，而不是生成一个指向空处的会话；目录确实还没建好时（比如正要开的 worktree），TUI 里再按一次 `Enter` 就地创建，命令行加 `--create`。

只要标了会话，`m` 换目录、`a` 归档、`d` 删除、`r` 重起标题、`c` 复制 resume 命令、`→` 交给另一个 agent 都只作用于标记集。用 `x` 标记一条会话，移到另一条后按 `X`，即可把两端及中间的会话加入标记集，光标所在行成为新起点。若起点不可见或就在光标下，`X` 全选或全清当前屏。按 `m` 为标记集换目录，不支持换目录的会话会在确认前被跳过并计数。每条会话仍走自己的原生操作，一条失败不影响其余；失败行保留标记，再按一次 `m` 只重试它们。命令行形式是 `another relocate <id> <id>... --to-dir <path>`。

## 支持的 agent

OpenCode V2 正式版与 V1 历史会话共用一个 `opencode` provider。another 默认向正式 V2 写入，同时继续读取 V1 的 `session` schema 和早期并行安装留下的 `opencode2.db`；列表、筛选和 setup 只出现一个 OpenCode，但恢复、重命名、归档、换目录和删除会按每条会话的真实存储与能力分派。旧配置中的 `opencode2`、`open-code-2` 和 `o2` 会自动映射到 `opencode`，不会移动或改写 agent 自己的数据库。

OpenCode V2 会话要等当前回合结束后才能归档。已归档会话的子会话在默认列表中保持隐藏。

持续实测范围是 **Pi、OpenCode、Claude Code、Codex、Antigravity 和 Qwen Code**；这六个进入每次发布的回归检查。Crush、OMP（oh-my-pi）与 CodeM 在 setup 中平铺提供，Doubao 作为显式启用的 macOS 云端适配器提供；它们保留适配并在各自回归测试中覆盖，但不承诺每个版本都在维护者环境完成全量端到端实测。Grok Build 同属兼容适配器。`grok` CLI/TUI 会话（公开版的 `sessions/` 布局和统一版的 `agent-host/` 布局都支持）支持浏览、搜索、预览、恢复、重命名、删除以及迁入和迁出；桌面应用的会话在单独的存储里，只支持浏览、搜索、预览和迁出；两者都不支持归档。Cursor、CommandCode 和 Hermes 的适配代码仍在，已有配置可继续使用，但 setup 不再向新用户提供这三项。首次 setup 不会根据本机残留数据自动全选，必须由用户手动选择要索引和展示的 agent。

从 `v0.15.8` 起，agent 数据根目录的环境变量（`CLAUDE_CONFIG_DIR`、`CODEX_HOME`、`QWEN_HOME` 等）指向系统临时目录正下方时会回落到真实的用户目录。围绕一次 agent 运行搭沙盒的工具——记忆类插件拉起 Claude Code 做会话整理是已知的一例——会把一次性临时目录当成 agent 的家目录，连同你的设置和钩子一起复制进去；沙盒会话结束时，钩子里跑的 another 继承了那套环境，就曾把整个会话列表换成工具自己的内部会话，这些行事后还删不掉。沙盒目录现在不再被当作真实数据根，正常通过环境变量搬家不受影响；被旧版本污染过的列表跑一次 `another index rebuild` 即可恢复。

会话列表用等宽色块标记 agent：名字长短差着九个字符，排成文字会让短名字看起来是个更小的 agent，也会把标题挤到每行不同的位置。来源和去向选择器里色块和全名同时出现，那里就是这张对照表。

| Agent | Provider ID | 列表标记 | 原生恢复命令 | 重命名 | 归档 | 换目录 | 删除 |
|---|---|:---:|---|:---:|:---:|:---:|:---:|
| Pi | `pi` | `PI` | `pi --session <file>` | ✓ | — | ✓ | ✓ |
| Codex | `codex` | `CDX` | `codex resume <id>` | ✓ | ✓ | — | ✓ |
| Claude Code | `claude-code` | `CLA` | `claude --resume <id>` | ✓ | — | — | ✓ |
| Cursor | `cursor` | `CUR` | `cursor-agent --resume <id>` | — | — | — | ✓ |
| OpenCode | `opencode` | `OPC` | `opencode --session <id>`；旧隔离库沿用 `opencode2` | ✓ | ✓ | V2 会话 | ✓ |
| CommandCode | `commandcode` | `CMD` | `commandcode --resume <id>` | — | — | — | ✓ |
| CodeM | `codem` | `CDM` | `codem --resume <id>` | ✓ | ✓ | — | ✓ |
| Hermes | `hermes` | `HRM` | `hermes --resume <id>` | — | ✓ | — | ✓ |
| Qwen Code | `qwen` | `QWN` | `qwen --resume <id>` | ✓ | ✓ | — | ✓ |
| Antigravity | `agy` | `AGY` | `agy --conversation <id>` | ✓ | — | — | ✓ |
| Crush | `crush` | `CRS` | `crush --session <id>` | ✓ | — | — | ✓ |
| OMP | `omp` | `OMP` | `omp --resume <id>` | ✓ | — | — | ✓ |
| Doubao | `doubao` | `DOU` | `doubao --resume <id>` | ✓ | ✓ | — | ✓ |
| Grok Build | `grok` | `GRK` | `grok --resume <id>` | CLI 会话 | — | — | CLI 会话 |

Doubao 是显式启用的云端兼容适配器，客户端 Work 和 CLI 共用会话。有桌面客户端时用 macOS 客户端认证；只装了 CLI 的机器直接走已登录的 CLI（这种模式不支持归档）。恢复需要安装 CLI。支持原生云端重命名、归档与永久删除；CLI 会话通过 `doubao --list --all --json` 读取工作目录。若要两个客户端的新对话自动命名，先配置标题模型，再运行 `another title-policy doubao --enable --background`，后台监听原生回合完成日志事件，不做定时轮询。详见 [Doubao 配置与限制](docs/providers.zh.md#doubao)。

`—` 表示这个 agent 没有经过验证的原生操作契约。重命名、归档、换目录和删除都直接修改对应 agent 的原生状态，不是 Another 私有标记；Another 只展示当前 agent 真正支持的操作，不会维护一份刷新后消失的私有状态。

CodeM 按工作目录字面路径的哈希查找会话。目录搬家或旧路径变成符号链接后，Another 会通过 CodeM 自己的 `LINCO_SESSIONS_ROOT` 给它一个只指向原项目哈希目录的恢复桥接：不复制、不移动 JSONL，也不会把另一个项目里的同名 ID 暴露给 CodeM。

各 agent 值得先了解的具体行为——哪些删除可以撤销、Codex 的原生标题与子 agent 会话、子会话、目录已不存在的会话——见 [`docs/providers.zh.md`](docs/providers.zh.md)。

检查本机安装状态：

```bash
another providers
another providers doctor
```

## AI 标题建议

`v0.30.2` 在单条和批量重命名中都显示标题生成失败的原因，包括空输出、格式不符，或命令的退出状态与错误信息。模型明确回复 `KEEP` 时，自动命名保留原有标题，手动确认页也会说明模型选择保留原名。

`v0.30.1` 修复了 Windows 下通过 `opencode` 或 `opencode2` 的 `.cmd` 启动器生成标题时收不到建议的问题。完整提示词改用标准输入传递，继续沿用启动器的配置。批量重命名会把空建议或不符合规则的建议计为失败并显示原因；符合规则且与原名一致的建议仍计为无变化。

`v0.15.9` 修复了 Windows 下选择 Qwen Code 后没有标题建议的问题：提示词改由标准输入完整传递，避免 npm 的 `qwen.cmd` 在第一个换行处截断标题规则和会话正文。沿用已配置的账号和模型，运行 `another update` 即可升级。

如果 setup 中指定了 agent，按 `r` 会以原始标题打开重命名框，同时在后台请求该 agent 生成标题。规则由 another 自己执行，不依赖任何 Skill：中文为 `MMDD｜动作｜对象 状态`，英文为 `MMDD｜Action｜object state`，例如 `1210｜Fix｜Go2 403`；日期取自索引中的创建时间并转换到 `Asia/Shanghai`，不会交给模型猜测。模型看到的不是整场会话：开头几条消息定意图，末尾几条说明这场会话最终做成了什么，中段消息不进入提示词；单条消息和整段正文各有截断，提示词保持很小。

setup 第二页选 agent 和语言，按 `Enter` 进第三页选模型：模型列表由该 agent 的 CLI 自己给出（`pi --list-models`、`agy models`），输入任意字符即时过滤，第一行「默认模型」表示交给 CLI 自己决定，最后一行可以手输一个列表里还没有的模型名。从 `v0.15.7` 起，OpenCode 这一路问的是它自己的服务器（`/api/model`），也就是客户端里 `/models` 显示的那一份，你在 `opencode.json(c)` 里自定义的 provider 也在其中；旧版本没有这个端点时回落到 `opencode models`。之前用的就是那个子命令，而它要为启动目录现解析一份目录——another 的探测跑在一次性临时目录里，于是拿到的是还没解析完的中间态：先是空，再是整个 models.dev，自定义 provider 根本轮不到。Claude Code 和 Qwen Code 没有列模型的子命令，但各自的 headless 控制协议能返回当前配置可用的模型目录；another 只发控制请求，不发提示词，也不产生模型调用。Codex 没有可问的接口，直接进手输，页面会说明原因——列一份猜出来的模型 ID 只会让 `--model` 在重命名时才报错。

setup 第二页用 `←→` 选标题语言（与第一页的界面语言互不影响）：**Auto**（默认）、**English**、**中文**。Auto 看第一条有效用户消息：含汉字就用中文，否则用英文。日期和 `｜` 分隔符在三种语言下都不变；九个动作一一对应：设计／Design、构建／Build、迭代／Iterate、修复／Fix、维护／Maint、发布／Ship、文档／Doc、提问／Ask、检查／Check。动作后面固定两个词：对象是手上那个具体产物，状态是把这场会话和同一对象的其他会话区分开的那个词；一个词说不完就把两个词连写成一个。标题这样短，在很窄的侧栏里也能读全。

不符合格式的建议、关闭输入框后才到达的建议和失败请求都会被丢弃，不会覆盖已输入的文字。agent 在临时目录中运行，因此当前项目的指令不会进入标题请求。

需要一次整理多个标题时，用 `x` 或 `X` 标记会话，再按 `r` 批量生成：建议并发产生并实时显示进度，`esc` 取消剩余任务。确认页只列出会变更的行，冻结、失败和无变化折成计数（`e` 展开）；按 `Enter` 应用全部变更，每行都会回读验证。

批量删除不提供一步撤销（一步撤销恢复的是单条，回来一条而没有它的邻居不是原来的状态）。但 another 能留存字节的会话会出现在操作历史（`h`）里，可在保留期内逐条恢复；确认页会写清条数再执行。历史默认保留最近 50 条删除、30 天：超出的记录仍在列表里，但会标为「已无法恢复」，字节也从磁盘移除。

失败的行会自动重试一次（间隔 2 秒），只针对超时、限流、CLI 崩溃这类瞬时失败；CLI 未安装、该 agent 不能生成标题、缺少创建时间这些重试也不会变的失败直接落到确认页。确认页上按 `r` 重跑仍然失败的行和被 `esc` 中断的行，已经拿到的建议原样保留，不会重新花一次模型调用、也不会换一个新标题。应用阶段失败的行会保留标记，再按 `r` 即可只重试它们。

批量页顶部标明这次用的 agent、模型和语言。生成结束或取消后按 `m` 打开和 setup 同一个模型选择器（同样是 CLI 自己给出的列表，输入过滤，最后一行可手输），`Enter` 用新模型重跑当前这批会话。这个模型不会写回配置：给几十条旧会话选一个便宜的模型，不该变成下次单条重命名的默认。

生成标题时，Codex 和 Antigravity 会为无头调用保留原生会话。Claude Code 和 CodeM 分别通过 `--no-session-persistence` 和 `--no-session` 禁用持久化；Claude Code 同时禁用斜杠命令，避免会话内容触发命令或 Skill。OpenCode 走它的无会话生成接口，不留会话，也不在项目列表里留条目；Windows 和没有该接口的旧版仍用临时会话，用完即删，但项目条目会留下。another 用固定提示词或 `another-titler-*` 目录识别残留；对不记录目录、标题也无法识别的 Antigravity，只检查短会话的提示词。刷新会移除已入库的残留，但只清理 another 自己的索引，不碰原生记录。

用 OpenCode 生成标题建议需支持归档运行和删除会话的 V2 CLI（已在 2.3.2 验证）。another 在同一个空缓存目录运行，创建时即归档并指定标题，避免进入常规列表或触发 OpenCode 自动拟题。成功、失败或取消后都尝试删除本次原生会话，删除失败会报错。复用目录避免每次新增项目；旧版本留下的原生会话和项目不会被删除。

<img src="docs/assets/tui-batch.svg" width="100%" alt="another 批量命名确认页：原名到新名的对照表与折叠计数">

OpenCode V2 可以在首次自动命名时直接执行同一规则，而不额外调用一次模型。适配器在 OpenCode 2.0.4 的 `title` hook 中把会话创建日期写进完整标题，避免先存下无日期标题、再等待重命名事件补日期。它随 another 二进制分发：在 `another setup` 第二页把 `OpenCode 标题插件` 那行打开，或运行 `another integrations install opencode`，another 会把插件写进 OpenCode V2 的 `plugins/another-title-policy/` 并记下自己写了什么。它只写这一个目录，从不改你的 `opencode.json(c)`——OpenCode V2 自己就会发现该目录。升级 another 后，用 `another integrations status opencode` 检查，再运行 `another integrations install opencode` 更新已装插件（或重新运行 setup）；被你手工改过的文件不会被覆盖。源码与细节见 [`integrations/opencode2-title-policy/`](integrations/opencode2-title-policy/)。Pi 走同一条路：another 自带一个扩展，在 `another setup` 第二页打开 `Pi 标题扩展` 那行，或运行 `another integrations install pi`，它会被写进 Pi 的 `extensions/another-title-policy/`——Pi 自己会发现该目录，another 不改你的 `settings.json`。扩展本身不生成标题：一轮结束（`agent_settled`）时调用 `another rename --auto`，策略、语言、标题 agent 都留在二进制里。源码见 [`integrations/pi-title-policy/`](integrations/pi-title-policy/)。Antigravity 同样自带适配器：`Antigravity 标题钩子` 那行打开，或运行 `another integrations install agy`，它会把一个 Stop 钩子组并进 Antigravity 自己的共享 `hooks.json`（`~/.gemini/config/hooks.json`，其他工具写入的组原样保留，一个字节都不动）；钩子在一轮空闲结束时调用 `another rename --auto`，策略、语言、标题 agent 都留在二进制里。钩子只在交互会话里触发（`--print` 不跑任何钩子），有排队的后续轮次时先不命名，留给下一轮空闲的回合；`another` 不在 PATH 里时失败只进 Antigravity 自己的日志。源码与细节见本仓库 `internal/integrations/agy.go`。Qwen Code 同样自带适配器：在 `another setup` 第二页打开 `Qwen Code 标题钩子` 那行，或运行 `another integrations install qwen`，它会把一个 `another-title-policy` Stop 钩子并进 Qwen Code 自己的共享 `settings.json`（`~/.qwen/settings.json`，其他设置与钩子的值都保留，文件按缩进 JSON、键名排序写出）。钩子在一轮空闲结束时调用独立后台的 `another title-policy qwen`，不阻塞交互轮次，把命名后的标题同步写入主分支和 `.title.json` sidecar，并同样支持从 off-chain 记录读取用户手工设置的 `custom_title`。源码与细节见本仓库 `internal/integrations/qwen.go` 和 `internal/cli/qwen_title_hook.go`。Crush 和 OMP（oh-my-pi）也各有标题适配器：打开 setup 第二页对应行或运行 `another integrations install crush` / `another integrations install omp` 后，Crush 会在共享 `crush.json` 注册后台 `TurnEnd` 钩子，OMP 会在扩展目录安装 `another-title-policy` 扩展（在 `agent_end` 调用 `--suggest` / `pi.setSessionName` / `--mark`）；重命名会同步写回 OMP 的 256 字节头部槽位、事件流和 `history.db` 中的 `session_titles` 表。源码分别见 `internal/integrations/crush.go`、`internal/integrations/omp.go` 和 `integrations/omp-title-policy/`。

Claude Code 在会话退出后应用标题策略。在 `another setup` 第二页启用「Claude Code 标题钩子」，或运行 `another integrations install claude-code-title-policy`，即可将 `SessionEnd` 钩子写入 Claude Code 的 `settings.json`。安装会原位替换旧脚本条目，保留其他设置和钩子。标题在后台更新，写入 Claude Code 原生的 `custom-title` 记录，并保留手工标题。详见[钩子说明](integrations/claude-code-title-hook/)。Grok Build 在每个回合完成后应用同一策略：运行 `another integrations install grok`，见 [Grok Build 说明](docs/providers.zh.md#grok-build)。Codex 暂无稳定的原生标题策略接口，仍由 another 整理。

这些适配器写下的标题会跟着会话变（动态标题），不会停在第一轮。another 自己写的标题满足下面任一条件就重新判断一次：会话在新的一天又有了活动（比如隔天继续），同一天里比上次命名多了 3 轮用户发言，或者会话安静了至少一小时后你又回来发言。重新判断时模型主要看最近几轮；话题没变就保留原来的「动作｜对象 状态」，变了就换。标题开头的 `MMDD` 跟着最近一次活动走，所以今天续上的老会话会显示今天的日期；创建日期仍在列表的列里。没到条件的轮次不调用模型。手动起的标题一律保留：another 记下自己最后写过的标题，当前标题和它不一样就说明是别人改的，以后不再动；把标题清空即交还给自动命名。早期版本写成 `MMDD｜类型｜主题` 的标题，只要仍归 another 所有，会在会话下一次有活动时改成现在的格式；已经符合现在格式的和手动改过的不动。Pi、Antigravity、Crush、Claude Code、Grok Build 走 `another rename --auto --if-stale`（Qwen Code 由后台分离的 `another title-policy qwen` 触发同一逻辑），记录存在 another 配置目录的 `title-marks/` 下；OpenCode 插件与 OMP 扩展分别用插件自己的状态或 `title-marks/` 标记执行同一规则。Claude Code 的钩子只在会话结束时触发，所以它的标题在每次退出时更新。旧版本装的钩子仍带 `--skip-conforming`，这个参数继续可用，含义等同 `--if-stale --replace-native`；重新运行 setup 或 `another integrations install` 即可换成新钩子。

`v0.26.2` 修复了自动标题钩子的误报警：开场只有 `test` 等内容、标题模型暂不提供建议时，`--if-stale` 保留原生标题并正常结束，后续空闲回合仍可重试。真实模型／命令失败和 Doubao 首次必需标题生成失败仍会报错。升级二进制即可生效，无需重装钩子。

OpenCode 标题请求失败后会重试临时标题，重试次数会持久保存，每个会话只由所属目录的插件实例处理。仅含截图的开场可在一轮结束时结合附件信息与助手解释重新命名。诊断日志写入 `~/.local/state/another/opencode-title-policy.log`（或对应的 `XDG_STATE_HOME` 路径），详见[适配器说明](integrations/opencode2-title-policy/)。

OpenCode 标题插件要求 OpenCode **2.2.5 或更新版本**。首个标题就是 OpenCode 自己的标题请求：插件只在 `title` hook 里把提示词换成带日期的规范，请求照常走 `title` agent 的模型和 variant，答案通常一次到位。补救、修正和刷新改用会话自身的 `session.generate`，`generate` hook 把请求裁剪到只剩标题提示词（约 1.5 KB），不带 agent 指令、对话历史和工具定义，走会话模型和全部认证、网关路由 hook，不创建额外 session。标题模型若拒绝 OpenCode 自动选的低推理 variant，请在 `agents.title.model` 里写明 variant。升级后运行 `another integrations install opencode` 更新插件。

## CLI

```bash
# 浏览和搜索
# list、search、show、context 默认只看当前项目（仓库及其 worktree，或该目录及其下级）；--all 看全部项目
another list [--provider ID] [--project PATH] [--all] [--limit N] [--json] [--refresh]
another search "query" [--provider ID] [--project PATH] [--all] [--limit N] [--json]
another show <session-id> [--provider ID] [--limit N] [--all]
another context <session-id> [--provider ID] [--all]   # 供 agent 阅读的 Markdown 摘录
another tui [<session-id>] [--provider ID]   # 浏览器；带 ID 时直接打开该会话的预览（不限项目），esc 回到列表

# 迁移会话
another migrate <session-id> --to <provider> [--from ID] [-y]
another migrate <session-id> --to codex --context full -y
another resume <session-id> --to <provider> [--from ID]

# 换目录（同一个 agent，另一个项目目录）
another relocate <session-id>... --to-dir <path> [--from ID] [--fork | --move] [--create] [--dry-run] [-y]
another relocate <session-id> --to-dir ../feature-worktree --create -y

# 改名（写进该 agent 自己的标题存储）
another rename <session-id> --title "0908｜构建｜标题 策略" [--from ID]
another rename <session-id> --auto [--dry-run]   # 交给已配置的标题 agent

# 删除（走该 agent 自己的原生删除）
# 带 --yes、--json 或没有终端时，需要 --provider 和完整 ID
another delete <session-id>... [--provider ID] [--dry-run] [--yes] [--json] [--refresh]

# 可移植备份
another export <session-id> -o session.another.json
another export <session-id> --format markdown -o -    # 可读的完整对话
another import session.another.json --to <provider> [--context MODE] [--dry-run] -y

# 配置和索引
another setup
another integrations                      # 适配器状态
another integrations install [agent...]  # 安装或更新适配器，不写 agent 就是全部
another integrations remove [agent...]
another integrations install claude-code opencode qwen --kind recall  # @ 引用
another mcp                               # agent 为 @ 引用启动的 MCP 服务器
another index update
another index rebuild

# 项目换了目录
another paths
another paths link <旧目录> <新目录>
another paths unlink <旧目录>
```

配置文件默认在 `~/.config/another/config.json`：

- `ui.path_base`：`all projects` 下路径列的基准目录，默认家目录（`~`）。设成工作区根（例如 `~/Documents/sync`）后，列里只剩这条线自己的层次。
- `ui.path_depth`：该列保留的路径段数，默认 `3`，可取 1–8。
- `ui.recent_days`：只列出最后一条消息在此天数内的会话，默认 `90`，`0` 表示不限。它只是**显示**范围——更早的会话仍在索引里，按 `t` 或改小这个值立刻能看到，不会删除、也不会重新扫描 agent 的存储。
- `ui.last`：another 退出浏览器时写入的最后视图——agent 过滤、项目/全部范围、`t` 时间窗、`g` 分组——下次启动照此打开。由 another 自动写入，无需手改；删掉它即回到按当前目录推导的默认视图。
- `ui.theme`：默认 `auto`，按终端背景选浅色或深色；也可以固定为 `light` 或 `dark`。tmux 等不报告背景色的终端会按深色处理，需要手动指定。改动在下次启动时生效。
- `ui.input_source`：默认 `auto`，在 macOS 上自动切换输入源。设为 `off` 后可手动控制。全角快捷键在所有平台上都有效。

会话属于它**开始**的目录。agent 每一轮都会记录当前工作目录，中途 `cd` 进子目录、临时目录或另一个仓库都不改变归属；按项目过滤时，一个目录连同其子目录（Git 仓库则连同全部注册 worktree）算作同一个项目。

重命名或移动项目后，早期会话仍指向 agent 当时记录的旧目录。`another paths` 列出这些已不存在的目录，并给出可核对的候选（同一 provider 存储目录中出现的新路径，或结尾路径段相同的现有目录）；`another paths link` 记录你的决定并重建索引投影。agent 写下的原始目录始终保留，`another paths unlink` 可随时还原。

`list` 和 `search` 加上 `--json` 后会输出机器可读记录。子 agent 会话默认隐藏；加上 `--include-subagents` 可显示。由其他工具派给 Antigravity 执行的会话，只要首条提示词带有[委派标记](docs/providers.zh.md#子会话)，也归到发起它的会话之下。

Codex Guardian 审核会话按来源元数据识别，即使有原生名称也默认隐藏。ChatGPT 项目目录存在明确的本地原生映射时，浏览器显示项目名；找不到或映射有歧义时仍显示路径。项目名可搜索，JSON 摘要增加可选的 `project_label`；`project_path`、按路径筛选及原生会话记录均保持不变。

上下文模式：

- `auto`：清理后的所有轮次能放下时全部保留，否则选择近期工作上下文；
- `full`：保留清理后的全部用户和 assistant 轮次，即使目标端可能压缩或拒绝；
- `recent`：始终生成有长度上限的近期上下文。

## 迁移哪些内容

`another` 会保留按顺序排列的用户和 assistant 文本、目标格式支持的时间戳、项目目录、标题，以及用于去重和校验的迁移标记。

各 provider 特有的 reasoning signature、tool call、tool result、图片和 system record 没有可移植的对等格式，因此不会迁移。来源会话不会被修改。

OpenCode 默认通过正式 V2 的导入／API 接口写入；仍在使用早期隔离 `opencode2` 存储时会沿用对应 V2 入口，V1 只作为历史兼容后端。新版 Codex Desktop 标题读取原生 `threads.name` 元数据；改名调用已安装 Codex CLI 的 `thread/name/set` 接口，并通过 `thread/read` 回读验证。缺少该元数据的旧版存储仍读取其原生标题目录。Pi 写入完整的 assistant 记录，并为重建历史显式设置传输元数据和零值 usage。

## 安全边界

- 每个迁移目标都会重新加载并校验内容，然后才报告成功。
- 校验失败时，只删除本次迁移创建的产物。
- `d` 默认选择 **Cancel**，确认框会显示 provider、标题、项目目录和完整 session ID。
- 确认框会说明该 agent 的删除能否撤销；只有能把同一个会话原样放回时才提供撤销，绝不用重新渲染的副本冒充。
- 换目录默认「移动」，只支持复制的会话除外；移动只在新位置校验通过之后才删除原文件。要保留原会话，在 TUI 中切换到「复制」，或在命令行加 `--fork`。
- 能被准确识别的活动会话禁止重命名、归档、换目录和删除。
- 配置目录权限为 `0700`，配置文件和 SQLite 索引权限为 `0600`。
- 在 setup 中停用 agent 只会移除本地索引记录，不会删除原生会话。
- 标题建议复用你已认证的 agent CLI；`another` 自身不保存 API key。
- 标题建议只会显示在重命名字段旁，仍需按 `Tab` 接受，再按 `Enter` 提交。

## 开发

```bash
git clone https://github.com/nxxxsooo/another.git
cd another
make build
go test ./...
go test -race ./...
go vet ./...
golangci-lint run ./...   # brew install golangci-lint
```

参与开发的文档：

- [`CONTRIBUTING.md`](CONTRIBUTING.md)：开发流程、提交前必须通过的检查、PR 需要说明什么。
- [`docs/architecture.md`](docs/architecture.md)：目录结构、数据流、索引 schema、摘要与安全规则。
- [`docs/adding-a-provider.md`](docs/adding-a-provider.md)：如何接入一个新的 agent。
- [`docs/providers.zh.md`](docs/providers.zh.md)：能力表背后各 agent 的具体行为。

重新生成视觉资产。栅格化字标已经提交到仓库，因此普通构建不需要安装字体。

```bash
./scripts/render-readme-assets.py                                  # TUI 预览 SVG
python3 ./scripts/render-motion-banner.py                          # 品牌横幅，需要 Pillow 和 ffmpeg
python3 ./scripts/render-goodbye-gif.py                            # 退出动效，需要 Pillow
python3 ./scripts/render-logo-face.py > internal/tui/logo_face.go  # 主页像素字标
python3 ./scripts/render-mark-transparent.py                       # 标志透明版，从母版派生，需要 Pillow
```

## 名字

字面含义优先：每个会话，在任一 agent 里——保留当前会话，在 **another** agent 中继续。

这个名字也轻轻借用了 [《Another》](https://www.pa-works.jp/works/another/) 的概念。这部 2012 年悬疑动画由 P.A.WORKS 制作，改编自绫辻行人的小说。作品中那个难以分辨身份的额外存在，给迁移会话提供了第二层隐喻：同一个对话身份会在另一个位置，以另一种原生形式出现。

这里只借用抽象概念，不代表任何关联，也不改编其视觉。项目没有使用动画的 logo、角色或原画。

## 致谢

`another` 起源于 [CyrusSE/agenthop](https://github.com/CyrusSE/agenthop) 的 fork，并按 MIT License 分发。目前已使用独立的 module path、provider 契约、TUI、配置流程和发布体系。

## Star History

<a href="https://www.star-history.com/?repos=nxxxsooo%2Fanother&type=date&legend=top-left">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=nxxxsooo/another&type=date&theme=dark&legend=top-left" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=nxxxsooo/another&type=date&legend=top-left" />
    <img alt="another Star History chart" src="https://api.star-history.com/chart?repos=nxxxsooo/another&type=date&legend=top-left" />
  </picture>
</a>

## 许可证

[MIT](LICENSE)

<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/tui-goodbye-static.png">
    <img src="docs/assets/tui-goodbye.gif" width="500" alt="another 退出时打印的像素字标。薄荷绿字标从右侧滑入，途中横向撕开成几条，最后停在紫色字标的右下方，像一道投影。">
  </picture>
</p>

<p align="center">
  <sub>退出时，字标会留在终端回滚区；把终端交给另一个 agent 时不会显示。<br>
  设置 <code>ANOTHER_NO_MOTION=1</code>、<code>NO_COLOR</code>、<code>CI</code> 或通过 pipe 输出时，使用静止帧。</sub>
</p>
