# MoveBreak 1.1.0

本版面向 Windows 10 / 11 x64。构建使用 Go 1.25.5，第三方依赖和授权文件包含在 vendor 中。程序调用 Windows 自带的窗口、绘图、托盘和系统声音接口。

在装有 Go 的 Windows x64 电脑上，可从此目录打开 PowerShell，执行以下命令。日常运行不需要这些步骤。

```powershell
$env:CGO_ENABLED="0"
go run -buildvcs=false ./tools/resources
go test -buildvcs=false -mod=vendor ./...
go vet -buildvcs=false -mod=vendor ./...
go build -mod=vendor -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o MoveBreak.exe .
```

在 Linux 上进行交叉编译时，可运行以下命令。

```sh
go run -buildvcs=false ./tools/resources
go test -buildvcs=false -mod=vendor ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet -buildvcs=false ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -mod=vendor -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o MoveBreak.exe .
```

计时逻辑在 timer.go 和 model.go 中。art.go 和 ui.go 负责绘制界面，native_windows.go 和 events_windows.go 负责 Windows 窗口、任务栏、系统事件和提醒。tools/resources 用于重新生成应用图标、版本和清单。单元测试覆盖核心逻辑与界面点击区域，系统交互需在 Windows 中验证。

## 1.1 版

智能计时由 model.go 中的 launch、observe 和 systemPause 处理。native_windows.go 通过 GetLastInputInfo 和 GetTickCount64 计算当前 Windows 会话的空闲时长，只向计时逻辑传递经过的时间。Windows 会话事件负责处理锁屏和睡眠。login_windows.go 使用系统的当前用户启动文件夹，在用户切换“登录自启”时创建或移除带有 --autostart 参数的 MoveBreak.lnk。该参数让应用在托盘启动。没有计划任务、后台服务或额外的安装步骤。

activity_test.go 包含无人操作的启动、短暂离开、午休、锁屏与睡眠重叠、键鼠空闲计数回绕、踏步完成时响应延后等场景。Windows 专用的 TestLoginLinkInDisposableDirectory 在临时目录内测试快捷方式的创建、移动、移除和同名文件保护，不会写入真实的启动文件夹。使用 Windows 版 Go 的 go test ./... 执行。

微软接口说明

- https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getlastinputinfo
- https://learn.microsoft.com/en-us/windows/win32/shell/knownfolderid
