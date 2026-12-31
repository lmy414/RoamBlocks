package main

import "github.com/egoist/mygo/ui"

// Demo 返回当前 App 实例内唯一的本地演示状态（#60）。
// 状态本身在 demo.go 中只依赖标准库；这里通过 App.Local 把它挂到应用上，
// 并把每次修改的版本写入 DemoVersion 观察信号，使读取该信号的界面自动重绘。
// 如果当前 App 已挂载工作台存储（#130，仅普通窗口启动会挂载），每次修改还会
// 通知存储合并落盘；NewApp() 的测试和 -capture 不挂存储，仍只改内存。
func (a *App) Demo() *Demo {
	d := a.Local("demo", func() any { return newDemo() }).(*Demo)
	d.SetObserver(func(rev uint64) {
		a.DemoVersion().Set(rev)
		if st := workspaceStoreIfPresent(a); st != nil {
			_ = st.Touch()
		}
	})
	return d
}

// DemoVersion 是演示状态的可观察版本号。页面在视图里读取 Get() 即可订阅：
// Demo 的写方法递增版本后会自动唤醒读取它的界面重绘。
func (a *App) DemoVersion() *ui.Signal[uint64] {
	return a.Local("demo-version", func() any {
		return ui.NewSignal(uint64(0))
	}).(*ui.Signal[uint64])
}

// DemoChanged 递增并发布演示状态版本，供页面直接修改导出字段（或需要强制刷新）后调用。
func (a *App) DemoChanged() {
	d := a.Demo()
	d.Touch()
	a.DemoVersion().Set(d.Revision())
}
