# 05 · 环境、安装与单文件部署

[返回总览](../README.md) · 可联机 Demo

## 1. 当前电脑

2026-12-26 在项目所在的 Linux x86-64 开发机核验。**现在无需手动安装任何软件。** 游戏工程、依赖锁文件和构建脚本已放在项目内。

| 工具 | 实测版本 | 用途 |
| --- | --- | --- |
| Go | 1.27.5 | 服务端、规则测试、嵌入网页、交叉编译 Windows 程序 |
| Node.js | 26.15.1 | 开发及构建网页 |
| pnpm | 12.29.0 | 管理项目内的前端工具和依赖 |
| Git | 2.98.0 | 版本管理 |
| Chromium | 159.0.8154.112 | 本机浏览器调试 |

这套技术路线不要求安装 Unity、Godot、Visual Studio C++ 工具链、Python、Java、Docker、Nginx、MySQL、Redis 或 SQLite 命令行。开发时可以用现有编辑器。Playwright 及其测试浏览器在需要端到端测试的开发机上按项目安装。

## 2. 换一台电脑开发时

1. 安装 [Go 1.27.x](https://go.dev/dl/) 和 [Node.js 26.x](https://nodejs.org/zh-cn/download)。按目标电脑的操作系统和处理器选择安装包。
2. 安装 [Git](https://git-scm.com/downloads) 以及 Chrome、Edge 或 Chromium 中的一种。
3. 如果缺少 pnpm，使用 [pnpm 安装指南](https://pnpm.io/installation)中的 npm 方式，执行 `npm install --global pnpm@12.29.0`。已有对应版本时跳过。
4. 打开新终端逐项核对。下列命令只查询版本。

```sh
go version
node --version
pnpm --version
git --version
```

Vue 3、TypeScript、Vite、Vue 的 Vite 插件、`vue-tsc`、Phaser 4、WebSocket 库和 SQLite 驱动作为项目依赖管理。开发机无需全局安装 Vue CLI，玩家无需安装游戏引擎或任何浏览器插件。仓库包含 `go.mod`、`go.sum`、`web/package.json` 和 `web/pnpm-lock.yaml`。首次拉取依赖需要访问包源或具备相应缓存，发布后游玩无需外网。

## 3. 当前构建与测试

在 Linux 项目根目录运行 `./scripts/build.sh`。脚本按锁文件安装前端依赖，执行类型检查及 Vite 生产构建，随后测试并检查 Go 代码，再生成两份单文件和校验值。前端资源由 Go 内嵌，SQLite 使用无 CGO 驱动。

```sh
./scripts/build.sh
(cd release && sha256sum -c SHA256SUMS)
go test -race -count=1 ./...
```

开发调试时先运行本地服务器，再启动 Vite 热更新。

```sh
go run . -addr 127.0.0.1:17840 -db data/dev.db
# 另开终端
pnpm --dir web run dev
```

首次运行 Go 主机前应先构建网页。修改前端后重新运行构建脚本即可刷新发行程序。前端不请求外部贴图、音频或字体。

### 浏览器回归

[浏览器脚本](../tests/demo.mjs)使用临时数据库和随机回环端口。Playwright 已加入前端开发依赖。执行 `node tests/demo.mjs` 检查玩法，执行 `node tests/connection.mjs` 检查回执与重连。若没有可用的浏览器，可从开发机执行 `pnpm --dir web exec playwright install chromium --only-shell`。如果现有安装位于其他路径，可设置 `PLAYWRIGHT_MODULE` 为 Playwright 模块绝对路径，`CHROMIUM_BIN` 为 Chromium 可执行文件路径。可选参数为测试的主机程序路径，默认使用 Linux 发行文件。环境变量 `DEMO_SHOTS` 可指定已有截图目录。

- Go 测试覆盖四个出生区通行、建造回滚、排队、战损与蓝图、追赶与保护、席位隔离、数据库重启和存档失败回滚。
- 时间测试比较了分段推进与一次性补算 8 个世界日的结果，并把托管世界推进到第 56 天，检查等级上限和库存。
- 浏览器测试使用四个独立会话，验证小窗建矿、连建围墙、搬迁炮塔、训练、速览、遗迹、出征、刷新和在线人数变化。两席还实测了侦察、占领中立哨塔、向持有者发出预警、争夺易主与战败保护。另开浏览器输入原席位码后，角色和探索进度均能恢复。
- 已在 Linux x64 本机运行发行程序。Windows x64 构建产物已交叉编译并核对 PE32+ 格式。Windows 真机、不同实体电脑间的网络互通和长期平衡仍需实际试玩验证。

## 4. 运行与迁移

主机在一个可写目录中运行 `wgjx.exe` 或 `wgjx-linux-amd64`，无需安装 Go、Node.js 或数据库。浏览器直接打开控制台显示的地址。回环连接默认优先恢复自己的席位，首次访问自动分配空席。局域网玩家输入控制台显示的私有席位码。换设备时可复用原码，四席都有人后新访客需凭码登录。建议各人保管自己的码。

| 参数 | 默认 | 含义 |
| --- | --- | --- |
| `-addr` | `:17840` | 监听主机网络接口。设为 `127.0.0.1:17840` 时只允许本机连接 |
| `-db` | 程序目录下的 `data/world.db` | 另设相对路径时以启动目录为基准 |
| `-speed` | `30` | 整数 1 至 120。正式游玩建议使用 1 |
| `-require-code` | 关闭 | 开启后本机首次进入也需输入席位码 |
| `-renew-seat` | 0 | 停机后加上 `-renew-seat 2` 启动，仅重发第 2 席的代码并撤销其旧会话。下次启动请去掉此参数 |

主机可与开发机分开。同事访问的地址形如 `http://192.168.1.23:17840/`，应使用主机真实的局域网地址。Demo 使用明文 HTTP 和 WebSocket，仅用于可信内网。若无法连接，请检查主机进程、所选网卡、网络互访和主机端口访问规则。

按 Ctrl+C 退出后再复制完整的 `data` 目录。请勿让两个进程同时使用同一份存档。存档包含席位信息，应随世界一起妥善保管。备份包含原有席位码，请与主存档一起妥善保管。

网页关闭后生产、托管和已开始的战斗继续。主机关闭期间无法登录，重启补算生产、升级、科研、补兵和维修，保留停服时剩余的战争响应时间。第一位玩家进入前世界计时保持静止。


## 5. 存档检查与恢复

首次启动后，在首位玩家进入时生成当天的备份。此后主机按当地日期在新一天首次运行时备份，最近 7 份每日备份按存档名分别保存。升级前还会额外留存原版本，升级前的副本不参与日常轮换。目录位于数据库同级的 `backups/<数据库文件名>/`。迁移前备份无法校验时，程序退出并保留原文件。

在 Windows 主机的游戏目录中可以用下面的命令检查已停服的存档，或直接检查独立备份。将示例日期换成实际备份日期。Linux 上将程序名换为 `./wgjx-linux-amd64`，路径使用正斜杠。

```powershell
.\wgjx.exe -check -db ".\data\world.db"
.\wgjx.exe -check -db ".\data\backups\world.db\daily-2026-12-27.db"
```

需要恢复时先退出旧主机，保留完整数据目录。指定一个未使用的目标文件名和先前的时间倍率。确认新世界正常后，以后启动只保留 `-db` 和 `-speed` 参数。

```powershell
.\wgjx.exe -restore-from ".\data\backups\world.db\daily-2026-12-27.db" -db ".\data\recovered.db" -speed 1
.\wgjx.exe -db ".\data\recovered.db" -speed 1
```

恢复会保留备份时的进度及席位码，旧浏览器会话失效，各人需重新输入自己的席位码。备份之后发生的人工操作无法恢复。

存档写入失败时，主机退回最近一次成功保存的状态，暂停新命令并定期重试。恢复时只补算发展。若只是每日备份失败，世界照常运行，主机会在 15 分钟后重试。可从浏览器访问 `/api/health` 检查主机是否就绪以及备份警告。
