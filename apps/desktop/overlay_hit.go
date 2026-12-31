package main

// #199 · 整窗浮层容器命中区域。
//
// 外壳为每个注册了整窗浮层的页面（05 浏览器全宽预览、08 命令面板样例、
// 09 终端全宽、12 Bot 右键菜单）都画一个铺满窗口的绝对定位容器，内含该页
// 注册的 overlay。浮层未展开时（例如右栏切到浏览器或终端但没点全宽打开），
// 这个空容器仍然是一个普通的 Box：MyGo 的滚轮走 deepHit（vendor/mygo/ui/
// layer.go deepHit → input.go hitAny），没有事件处理器的 Box 也参与命中，
// 于是滚轮落在空容器上，找不到聊天区的滚动容器，主聊正文无法滚动。点击走
// hitIn 的指针路由，所以点击仍能到达下面的控件，只有滚轮被吞。
//
// 修复只改桌面端：容器按各自浮层是否真的展开调用 Element.IgnoreInput
// （vendor/mygo/ui/accessprops.go），未展开时让指针、滚轮和键盘穿过到下层；
// 展开时保持原来的模态层行为，不向所属外壳透传。浮层内容本身的 ui.Overlay
// 仍由各页注册函数管理，未修改 MyGo 或 vendor/mygo。

// shellOverlayActive reports whether the overlay registered for page has
// visible content right now. Pages without a known state keep the blocking
// container (conservative default).
func shellOverlayActive(a *App, page int) bool {
	if a == nil {
		return false
	}
	switch page {
	case p05Page:
		st := p05StateFor(a)
		if st == nil {
			return false
		}
		if st.fullOpen != nil {
			return st.fullOpen.Get()
		}
		return st.full
	case 9:
		st := p09StateOf(a)
		return st != nil && st.expanded != nil && st.expanded.Get()
	case p08Page:
		// 08 是命令面板样例页：只有本实现绘制页面时 overlay 才存在。
		return p08StateFor(a).drawn
	case 12:
		st := p12StateOf(a)
		return st != nil && st.menuOpen != nil && st.menuOpen.Get()
	}
	return true
}
