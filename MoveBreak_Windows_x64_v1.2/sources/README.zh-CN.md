# MoveBreak 动一动

**[English](README.md) | [简体中文](README.zh-CN.md)**

动一动是一款常驻 Windows 系统托盘的离线提醒工具。用电脑时，它会按时提醒你站起来、原地踏步或坐下休息。离开电脑后，计时会自动暂停。

默认每小时循环一次，**坐着办公 40 分钟 → 站立办公 15 分钟 → 原地踏步 5 分钟**。到点自动切换。如果一段文字还没写完，点「5 分钟后再提醒」就能延长当前动作，下一项仍保留完整时长。

![MoveBreak 中文主界面预览](docs/MoveBreak-zh.png)

## 快速开始

支持 **Windows 10 / 11 x64**，可离线运行。单独提供的 `MoveBreak_Windows_x64_v1.2.zip` 包含未签名的可执行文件。你也可以[从源码构建](#离线构建与测试)。

1. 把压缩包解压到准备长期保留的文件夹。双击 `MoveBreak.exe` 即可开始计时。
2. 打开「登录自启」。以后每次登录 Windows，程序都会在托盘启动。智能计时开启时，如果登录后电脑处于空闲状态，程序会等到你开始操作再计时。
3. 在「设置」中把每项时长调到 1 至 99 分钟，点「测试提醒」预览弹窗。主界面可关闭提示音。
4. 关闭窗口后，程序会留在托盘。右键点击托盘图标，可以暂停、跳过当前动作、切换计时模式或退出。

**从 v1.1 升级时**，先在旧版中点「退出程序」，再到原文件夹替换 `MoveBreak.exe` 并重新打开。这样原来的登录自启快捷方式仍然有效。

## 切换中英文

点击主界面或设置页右上角的 **EN** 或 **中文**，也可以通过托盘菜单切换语言。程序会立即保存语言偏好，保留当前倒计时和正在编辑的时长。

首次使用 v1.2.0 时，如果 Windows 显示语言为中文，界面默认使用简体中文，其他情况下默认使用英文。从 v1.0 或 v1.1 升级且沿用原设置的用户会保留中文界面。

## 智能计时规则

- **连续 5 分钟无操作**后，倒计时暂停。前 5 分钟仍计入当前动作。离开不足 20 分钟，回来后接着计时。离开满 20 分钟，再次操作时会从坐姿开始新一轮。
- 锁屏或电脑睡眠时立即暂停。如果你手动点了「暂停」，需要手动恢复。
- 默认的 5 分钟原地踏步期间，无需碰键盘或鼠标。计满后仍会提醒你坐下。
- 阅读长文或听报告时，程序可能把你当作已离开。可以将空闲阈值改为 **3、5、10 或 15 分钟**，也可以关闭「智能计时」，改用连续计时。

## 隐私与本地文件

程序根据当前 Windows 会话距上次输入的时长判断电脑是否空闲，不记录按键内容、鼠标轨迹、屏幕画面或活动历史。弹窗根据前台窗口的位置选择显示器。程序无法识别实际姿势、统计步数或控制升降桌。

偏好设置保存在 `%APPDATA%\MoveBreak\settings.json`。开启登录自启后，程序会在当前账户的启动文件夹中创建 `MoveBreak.lnk`。Windows 设置或单位管理策略可能限制自启。移动或删除程序前，请先关闭「登录自启」。

## 离线构建与测试

请使用 **Go 1.25.5**，从仓库根目录运行命令。仓库已包含依赖和 Windows 资源文件。

### Windows x64 · PowerShell

```powershell
$env:GOTOOLCHAIN = "local"
$env:GOPROXY = "off"
$env:CGO_ENABLED = "0"
go test -mod=vendor -buildvcs=false ./...
go vet -mod=vendor -buildvcs=false ./...
go build -mod=vendor -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o MoveBreak.exe .
```

### Linux · 跨平台测试与 Windows 交叉编译

```sh
export GOTOOLCHAIN=local GOPROXY=off CGO_ENABLED=0
go test -mod=vendor -buildvcs=false ./...
GOOS=windows GOARCH=amd64 go vet -mod=vendor -buildvcs=false ./...
GOOS=windows GOARCH=amd64 go build -mod=vendor -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o MoveBreak.exe .
```

Windows 快捷方式测试使用临时目录。托盘、提示音和登录自启需要在 Windows 桌面上验证。
