# maa-go

本页说明 maa-go 的引入方式、最小用法与原生部署要求；公开 API 的生命周期、
事件、异步与错误契约由包注释（`doc.go` 与各导出符号）拥有，本页不复述。

`maa-go` 是 MaaCore C ABI 的 Go 绑定，包名 `maa`：运行时动态加载 MaaCore
动态库而不把它链接进 Go 二进制，生产包可用 `CGO_ENABLED=0` 构建；MaaCore、
资源与 ADB 由调用方提供。它是 `packages/maa-go` 下的独立 Go module，模块
路径为 `github.com/dongwlin/La-pluma-next/packages/maa-go`，只依赖标准库与
[purego](https://github.com/ebitengine/purego)，不依赖任何宿主应用的包。

## 快速开始

```go
core, err := maa.Open(maa.Config{
    LibraryPath:  "/opt/maa/libMaaCore.so",
    UserDir:      "/var/lib/maa",
    ResourceRoot: "/opt/maa",
})
if err != nil {
    return err
}
defer core.Close()

session, err := core.NewSession(maa.SessionOptions{})
if err != nil {
    return err
}
defer session.Close()

op, err := session.Connect(maa.ConnectConfig{
    ADBPath: "/usr/bin/adb",
    Address: "127.0.0.1:5555",
})
if err != nil {
    return err
}
result, err := op.Wait(ctx)
if err != nil || !result.OK {
    return err
}

for event := range session.Events() {
    handle(event)
}
```

- 任务参数按原文字节透传给 MaaCore，不做 per-task 类型校验；嵌套类型
  错误可能让上游 C++ 异常穿过 ABI 终止进程。
- `Session.Close` 可能被卡住的 `Destroy` 阻塞；binding 不伪造超时。外部监督者
  超时后必须停止后续重载，不能在 `Destroy` 未确认时卸载动态库。
- `Core.Unload` 只在 Session 关闭后调用；成功后可重新 `Open`，失败则保留
  Core 和动态库 handle，不得清空函数表。

## 原生依赖与部署

`CGO_ENABLED=0` 只描述 Go 构建方式，不表示 MaaCore 没有原生依赖：

- 需要可用的 MaaCore 动态库绝对路径、一个包含 `resource/` 的安装根、
  可写用户目录与 ADB 可执行文件；`TouchMode=MacPlayTools`（PlayTools）
  忽略 ADB 路径，`Session.Connect` 在该模式下接受空 `ADBPath`。
- 发行包的依赖要与主库一起按原目录布局部署，只复制主库可能加载失败；
  Linux/macOS 的依赖按库内 `$ORIGIN`、`@loader_path`/`@rpath` 解析。
- Linux 需要与发行包兼容的 glibc，不保证 musl；原生库与资源不由本仓库
  分发。
- Windows 的 control-unit 插件 `MaaWin32ControlUnit.dll`、
  `MaaAdbControlUnit.dll` 缺失时 `Open` 仍然成功，只是 `AttachWindow` 与
  `TouchMode=MaaFwAdb` 不可用。
